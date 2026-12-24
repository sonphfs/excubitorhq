// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"errors"
	"net"
	"net/http"
	"testing"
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
