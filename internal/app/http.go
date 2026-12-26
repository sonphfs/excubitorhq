// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"errors"
	"net"
	"net/http"
	"time"
)

// shutdownTimeout is how long open requests may take after a stop signal. It
// leaves a part of DrainLimit for what they need until they are answered.
const shutdownTimeout = 20 * time.Second

// readLimits is how long a client may take to send the headers of a request,
// and all of it. A slow client holds a connection no longer than that.
type readLimits struct{ headers, request time.Duration }

// ServeHTTP answers requests until ctx ends. Then it accepts no new ones and
// waits for those that have begun.
func ServeHTTP(ctx context.Context, listener net.Listener, handler http.Handler) error {
	return serveHTTP(ctx, listener, handler, readLimits{headers: 5 * time.Second, request: 30 * time.Second})
}

func serveHTTP(ctx context.Context, listener net.Listener, handler http.Handler, limits readLimits) error {
	server := &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: limits.headers,
		ReadTimeout:       limits.request,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       2 * time.Minute,
		MaxHeaderBytes:    64 << 10,
	}
	failed := make(chan error, 1)
	go func() { failed <- server.Serve(listener) }()
	select {
	case err := <-failed:
		return err
	case <-ctx.Done():
	}
	stopping, cancel := context.WithTimeout(context.WithoutCancel(ctx), shutdownTimeout)
	defer cancel()
	if err := server.Shutdown(stopping); err != nil {
		return errors.Join(errors.New("requests were still open when the server stopped"), err, server.Close())
	}
	return ctx.Err()
}
