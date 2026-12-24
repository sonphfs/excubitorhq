// SPDX-License-Identifier: Apache-2.0

// Command fake-telegram serves the fake Telegram Bot API for tests and for
// development. It is not part of a release.
package main

import (
	"flag"
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/sonphfs/excubitorhq/internal/clock"
	"github.com/sonphfs/excubitorhq/internal/notify/telegram/faketelegram"
)

func main() {
	address := flag.String("listen", "127.0.0.1:8081", "`address` to listen on")
	flag.Parse()

	server := &http.Server{
		Addr:              *address,
		Handler:           faketelegram.New(clock.NewSystem()),
		ReadHeaderTimeout: 5 * time.Second,
	}
	slog.Info("fake telegram listening", "address", *address)
	if err := server.ListenAndServe(); err != nil {
		slog.Error("fake telegram stopped", "error", err.Error())
		os.Exit(1)
	}
}
