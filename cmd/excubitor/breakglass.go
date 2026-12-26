// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"log/slog"
	"os"

	"github.com/sonphfs/excubitorhq/internal/app"
	"github.com/sonphfs/excubitorhq/internal/app/breakglass"
	"github.com/sonphfs/excubitorhq/internal/app/config"
	"github.com/sonphfs/excubitorhq/internal/clock"
	"github.com/sonphfs/excubitorhq/internal/notify/telegram"
	"github.com/sonphfs/excubitorhq/internal/platform/db"
	"github.com/sonphfs/excubitorhq/internal/platform/obs"
)

// watchDatabase returns the work of the break-glass channel. Each process
// does it, whatever its roles are.
func watchDatabase(c config.Config, metrics *obs.Metrics, logger *slog.Logger) app.RunFunc {
	metrics.SetBreakGlass(c.BreakGlassChatID != "")
	return func(ctx context.Context) error {
		health := &db.Health{URL: c.DatabaseURL, Options: poolOptions(mainRole, c)}
		defer health.Close()
		server, err := os.Hostname()
		if err != nil {
			server = "without a name"
		}
		watch := &breakglass.Watch{
			Check:     health.Check,
			Recipient: c.BreakGlassChatID, Server: server, Clock: clock.NewSystem(), Logger: logger.With("component", "breakglass"),
		}
		if c.BreakGlassChatID != "" {
			watch.Channel = telegram.New(c.TelegramAPI, c.BreakGlassToken, c.Outbound)
		}
		return watch.Run(ctx)
	}
}
