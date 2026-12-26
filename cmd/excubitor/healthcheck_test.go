// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/sonphfs/excubitorhq/internal/app/config"
)

func TestHealthcheck(t *testing.T) {
	// Alive, but not ready: its database is away.
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/healthz" {
			http.Error(w, "engine: not ready", http.StatusServiceUnavailable)
			return
		}
		_, _ = w.Write([]byte("ok\n"))
	}))
	address := server.Listener.Addr().String()
	check := func(args ...string) (code int, stdout, stderr string) {
		var out, errOut bytes.Buffer
		code = run(t.Context(), append([]string{"healthcheck"}, args...), func(name string) string {
			return map[string]string{config.InternalAddress: address}[name]
		}, &out, &errOut)
		return code, out.String(), errOut.String()
	}

	if code, stdout, stderr := check("-live"); code != exitOK || stdout != "ok\n" {
		t.Errorf("-live: exit code = %d, stdout = %q, stderr = %q", code, stdout, stderr)
	}
	if code, _, stderr := check(); code != exitFailure || !strings.Contains(stderr, "503: engine: not ready") {
		t.Errorf("not ready: exit code = %d, stderr = %q", code, stderr)
	}
	server.Close()
	if code, _, stderr := check("-live"); code != exitFailure || !strings.Contains(stderr, address) {
		t.Errorf("no server: exit code = %d, stderr = %q", code, stderr)
	}
}

func TestLocalAddress(t *testing.T) {
	for listen, want := range map[string]string{
		"":               "127.0.0.1:9464",
		":9464":          "127.0.0.1:9464",
		"0.0.0.0:9464":   "127.0.0.1:9464",
		"[::]:9464":      "[::1]:9464",
		"10.0.0.7:9464":  "10.0.0.7:9464",
		"localhost:9464": "localhost:9464",
	} {
		if got, err := localAddress(listen); err != nil || got != want {
			t.Errorf("localAddress(%q) = %q, %v, want %q", listen, got, err, want)
		}
	}
	if got, err := localAddress("9464"); err == nil {
		t.Errorf("localAddress of a bare port = %q, want an error", got)
	}
}
