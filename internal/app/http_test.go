// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"testing"
	"time"
)

func TestServeHTTPFinishesTheOpenRequest(t *testing.T) {
	listener, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		stop()
		// The listener closes first, so a refused connection shows that the
		// shutdown has begun while this request is open.
		for {
			conn, err := (&net.Dialer{}).DialContext(r.Context(), "tcp", listener.Addr().String())
			if err != nil {
				break
			}
			_ = conn.Close()
		}
		w.WriteHeader(http.StatusAccepted)
	})
	done := make(chan error, 1)
	go func() { done <- ServeHTTP(ctx, listener, handler) }()

	request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://"+listener.Addr().String(), nil)
	if err != nil {
		t.Fatal(err)
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatalf("the open request was dropped: %v", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusAccepted {
		t.Errorf("status %d", response.StatusCode)
	}
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Errorf("ServeHTTP returned %v", err)
	}
}

// Each client sends the first part of a request and then nothing.
func TestServeHTTPEndsSlowRequests(t *testing.T) {
	listener, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	readError := make(chan error, 1)
	handler := http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		_, err := io.ReadAll(r.Body)
		readError <- err
	})
	ctx, stop := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() {
		done <- serveHTTP(ctx, listener, handler, readLimits{headers: 100 * time.Millisecond, request: 300 * time.Millisecond})
	}()
	defer func() {
		stop()
		if err := <-done; !errors.Is(err, context.Canceled) {
			t.Errorf("serveHTTP returned %v", err)
		}
	}()

	for name, request := range map[string]string{
		"headers": "POST / HTTP/1.1\r\nHost: x\r\n",
		"body":    "POST / HTTP/1.1\r\nHost: x\r\nContent-Length: 10\r\n\r\nabc",
	} {
		connection, err := (&net.Dialer{}).DialContext(t.Context(), "tcp", listener.Addr().String())
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(connection, request); err != nil {
			t.Fatal(err)
		}
		// Ends only when the server closes the connection.
		if _, err := io.ReadAll(connection); err != nil {
			t.Errorf("%s: %v", name, err)
		}
		_ = connection.Close()
		if name == "body" {
			if err, ok := errors.AsType[net.Error](<-readError); !ok || !err.Timeout() {
				t.Errorf("the handler got the error %v, want a timeout", err)
			}
		}
	}
	if len(readError) != 0 {
		t.Error("the handler ran without all headers")
	}
}
