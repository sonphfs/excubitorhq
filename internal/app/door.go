// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"net"
	"net/http"
	"sync"
)

// Door is the listener of a role. It stays open while the role starts, fails
// and starts again, so that a client gets an answer also without a database.
type Door struct {
	Address string
	Closed  http.Handler // answers while the role does not
	// Opened hears the address each time the door listens on it. It may be nil.
	Opened func(address string)

	listening context.Context //nolint:containedctx // tells Wait why its own has ended
	done      chan struct{}   // closed after the last request
	err       error           // read it after done is closed

	mu      sync.RWMutex // held for reading by each request
	handler http.Handler
}

// Open listens on the address until ctx ends, unless it does so already.
func (d *Door) Open(ctx context.Context) error {
	if d.done != nil {
		select {
		case <-d.done:
		default:
			return nil
		}
	}
	listener, err := (&net.ListenConfig{}).Listen(ctx, "tcp", d.Address)
	if err != nil {
		return err
	}
	d.listening, d.done = ctx, make(chan struct{})
	go func(done chan struct{}) {
		defer close(done)
		d.err = ServeHTTP(ctx, listener, d)
	}(d.done)
	if d.Opened != nil {
		d.Opened(listener.Addr().String())
	}
	return nil
}

// Answer has the handler of the role answer from now on.
func (d *Door) Answer(handler http.Handler) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.handler = handler
}

// Wait returns when ctx has ended and the handler of the role has answered its
// last request. The door must be open.
func (d *Door) Wait(ctx context.Context) error {
	defer d.Answer(nil)
	select {
	case <-ctx.Done():
	case <-d.done:
	}
	if d.listening.Err() != nil {
		<-d.done // requests that have come are still answered
	}
	select {
	case <-d.done:
		return d.err
	default:
		return ctx.Err()
	}
}

func (d *Door) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	d.mu.RLock()
	defer d.mu.RUnlock()
	if d.handler == nil {
		d.Closed.ServeHTTP(w, r)
		return
	}
	d.handler.ServeHTTP(w, r)
}
