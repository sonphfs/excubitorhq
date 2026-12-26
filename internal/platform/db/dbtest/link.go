// SPDX-License-Identifier: Apache-2.0

package dbtest

import (
	"context"
	"net"
	"net/url"
	"sync"
	"testing"
)

// Link is a network between a replica and PostgreSQL that a test can cut.
type Link struct {
	target string

	mu    sync.Mutex
	open  chan struct{} // closed while data passes
	conns []net.Conn
}

// NewLink returns a link that works, and the URL of the database through it.
func NewLink(t testing.TB, databaseURL string) (link *Link, throughLink string) {
	t.Helper()
	u, err := url.Parse(databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	listener, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	link = &Link{target: u.Host, open: make(chan struct{})}
	if u.Port() == "" {
		link.target = net.JoinHostPort(u.Hostname(), "5432")
	}
	close(link.open)
	ctx, cancel := context.WithCancel(context.WithoutCancel(t.Context()))
	var accepting sync.WaitGroup
	accepting.Go(func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go link.serve(ctx, conn)
		}
	})
	t.Cleanup(func() {
		cancel()
		_ = listener.Close()
		accepting.Wait()
		link.drop()
	})
	u.Host = listener.Addr().String()
	return link, u.String()
}

// Cut stops all data in both directions. No side is told: connections stay
// open, and new ones hang.
func (l *Link) Cut() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.open = make(chan struct{})
}

// Restore ends the connections from before the cut, whose data is lost, and
// lets new ones pass.
func (l *Link) Restore() {
	l.drop()
	l.mu.Lock()
	defer l.mu.Unlock()
	close(l.open)
}

func (l *Link) drop() {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, conn := range l.conns {
		_ = conn.Close()
	}
	l.conns = nil
}

func (l *Link) keep(conn net.Conn) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.conns = append(l.conns, conn)
}

// wait returns when data may pass, or false when ctx ends.
func (l *Link) wait(ctx context.Context) bool {
	l.mu.Lock()
	open := l.open
	l.mu.Unlock()
	select {
	case <-open:
		return true
	case <-ctx.Done():
		return false
	}
}

func (l *Link) serve(ctx context.Context, client net.Conn) {
	l.keep(client)
	if !l.wait(ctx) {
		return
	}
	server, err := (&net.Dialer{}).DialContext(ctx, "tcp", l.target)
	if err != nil {
		_ = client.Close()
		return
	}
	l.keep(server)
	pass := func(from, to net.Conn) {
		defer func() { _, _ = from.Close(), to.Close() }()
		buffer := make([]byte, 32<<10)
		for {
			n, err := from.Read(buffer)
			if err != nil || !l.wait(ctx) {
				return
			}
			if _, err := to.Write(buffer[:n]); err != nil {
				return
			}
		}
	}
	go pass(client, server)
	go pass(server, client)
}
