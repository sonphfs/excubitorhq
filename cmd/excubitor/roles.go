// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"time"

	"github.com/sonphfs/excubitorhq/internal/app"
	"github.com/sonphfs/excubitorhq/internal/app/config"
	"github.com/sonphfs/excubitorhq/internal/app/engine"
	"github.com/sonphfs/excubitorhq/internal/app/ingest"
	"github.com/sonphfs/excubitorhq/internal/app/notifier"
	"github.com/sonphfs/excubitorhq/internal/clock"
	"github.com/sonphfs/excubitorhq/internal/notify"
	"github.com/sonphfs/excubitorhq/internal/notify/telegram"
	"github.com/sonphfs/excubitorhq/internal/platform/db"
	"github.com/sonphfs/excubitorhq/internal/store"
)

// clockInterval is how often a role without a loop of its own compares its
// clock with PostgreSQL.
const clockInterval = 10 * time.Second

// role returns the work of one role. It opens its own connections each time
// it starts, so a database that is down at first only delays it.
func role(name app.Role, c config.Config, logger *slog.Logger) app.RunFunc {
	if name == app.API {
		return idle
	}
	return func(ctx context.Context) error {
		pool, err := db.Open(ctx, c.DatabaseURL, db.Options{Name: string(name), MaxConns: 10, StatementTimeout: 10 * time.Second})
		if err != nil {
			return err
		}
		defer pool.Close()
		dbClock, err := clock.New(ctx, db.TimeSource(pool))
		if err != nil {
			return fmt.Errorf("read the time of the database: %w", err)
		}
		s := store.New(pool)
		ensurePartitions := func(ctx context.Context, now time.Time) error {
			return db.EnsurePartitions(ctx, pool, now)
		}

		switch name {
		case app.Ingest:
			// An event of a day without a partition cannot be stored.
			if err := ensurePartitions(ctx, dbClock.Now()); err != nil {
				return err
			}
			if err := s.EnsureDefault(ctx, dbClock.Now()); err != nil {
				return err
			}
			return serveIngest(ctx, c, s, dbClock, logger)
		case app.Engine:
			return (&engine.Engine{
				Inbox: s, Clock: dbClock, Logger: logger, OrganizationID: store.Default.OrganizationID,
				ChatID: c.TelegramChatID, EnsurePartitions: ensurePartitions,
			}).Run(ctx)
		case app.Notifier:
			return (&notifier.Notifier{
				Outbox: s, Clock: dbClock, Logger: logger, OrganizationID: store.Default.OrganizationID,
				Channels: map[string]notify.Channel{"telegram": telegram.New(c.TelegramAPI, c.TelegramBotToken)},
			}).Run(ctx)
		default:
			return fmt.Errorf("the role %s has no work", name)
		}
	}
}

func serveIngest(ctx context.Context, c config.Config, s *store.Store, dbClock clock.Clock, logger *slog.Logger) error {
	listener, err := (&net.ListenConfig{}).Listen(ctx, "tcp", c.ListenAddress)
	if err != nil {
		return err
	}
	mux := http.NewServeMux()
	mux.Handle(ingest.Path, ingest.NewHandler(s, dbClock, logger, store.Default, c.IngestToken))
	logger.Info("listening", "address", listener.Addr().String())

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	clockStopped := make(chan struct{})
	go func() {
		defer close(clockStopped)
		_ = app.Loop(ctx, dbClock, clockInterval, logger, func(context.Context, time.Time) error { return nil })
	}()
	err = app.ServeHTTP(ctx, listener, mux)
	cancel()
	<-clockStopped
	return err
}

// idle stands in for the api role, which has no work yet (EXC-115).
func idle(ctx context.Context) error {
	<-ctx.Done()
	return ctx.Err()
}
