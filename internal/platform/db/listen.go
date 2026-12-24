// SPDX-License-Identifier: Apache-2.0

package db

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/sonphfs/excubitorhq/internal/clock"
)

// The channels on which the queries of the store announce new rows.
const (
	InboxChannel  = "excubitor_inbox"
	OutboxChannel = "excubitor_outbox"
)

const listenRetryWait = 5 * time.Second

// Hints returns a channel that receives a value soon after another process
// announces new rows with NOTIFY. Several announcements can become one, and
// any of them can get lost, so a reader must poll as well (ADR-0003). It
// uses one connection of its own until ctx ends, and connects again after a
// failure. It does not work on a pool with PollOnly.
func Hints(ctx context.Context, pool *pgxpool.Pool, c clock.Clock, logger *slog.Logger, channel string) <-chan struct{} {
	hints := make(chan struct{}, 1)
	hint := func() {
		select {
		case hints <- struct{}{}:
		default: // the reader has not seen the last one yet
		}
	}
	go func() {
		failing := false
		for {
			err := listen(ctx, pool, channel, func() {
				if failing {
					logger.Info("listening for new rows again", "channel", channel)
				}
				failing = false
				hint() // for what was announced while nobody listened
			}, hint)
			if ctx.Err() != nil {
				return
			}
			if !failing {
				logger.Warn("not listening for new rows, polling only", "channel", channel, "error", err.Error())
			}
			failing = true
			if c.Sleep(ctx, listenRetryWait) != nil {
				return
			}
		}
	}()
	return hints
}

// listen calls started once and then hint for every notification. It returns
// when the connection breaks or ctx ends.
func listen(ctx context.Context, pool *pgxpool.Pool, channel string, started, hint func()) error {
	pooled, err := pool.Acquire(ctx)
	if err != nil {
		return err
	}
	conn := pooled.Hijack() // LISTEN would stay on for the next user of the connection
	defer func() {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Second)
		defer cancel()
		_ = conn.Close(ctx)
	}()
	if _, err := conn.Exec(ctx, "LISTEN "+pgx.Identifier{channel}.Sanitize()); err != nil {
		return fmt.Errorf("listen: %w", err)
	}
	started()
	for {
		if _, err := conn.WaitForNotification(ctx); err != nil {
			return err
		}
		hint()
	}
}
