// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"log/slog"
	"time"

	"github.com/sonphfs/excubitorhq/internal/clock"
)

// Loop reads the time once per interval and calls tick with it, until ctx
// ends. A value on hints starts the next tick at once; hints may be nil. The
// role counts as ready while its ticks succeed. A failing tick is repeated at
// the next interval, not before. Only the first failure of a row is logged,
// and the recovery, so that an outage of the database does not fill the log.
func Loop(ctx context.Context, c clock.Clock, every time.Duration, hints <-chan struct{}, logger *slog.Logger, status *Status, tick func(ctx context.Context, now time.Time) error) error {
	defer status.Set(false)
	failing := false
	for {
		now, err := c.Sync(ctx)
		if err == nil {
			err = tick(ctx, now)
		}
		switch {
		case ctx.Err() != nil:
			return ctx.Err()
		case err != nil && !failing:
			logger.Error("tick failed, retrying", "error", err.Error(), "retry_in_seconds", every.Seconds())
		case err == nil && failing:
			logger.Info("tick works again")
		}
		failing = err != nil
		status.Set(!failing)
		wake := hints
		if failing {
			wake = nil
		}
		if err := sleep(ctx, c, every, wake); err != nil {
			return err
		}
	}
}

// sleep waits for d, for a hint, or for the end of ctx, which is an error.
func sleep(ctx context.Context, c clock.Clock, d time.Duration, hints <-chan struct{}) error {
	if hints == nil {
		return c.Sleep(ctx, d)
	}
	sleeping, wake := context.WithCancel(ctx)
	watching := make(chan struct{})
	go func() {
		defer close(watching)
		select {
		case <-hints:
			wake()
		case <-sleeping.Done():
		}
	}()
	_ = c.Sleep(sleeping, d)
	wake()
	<-watching // or it would take the hint for the next sleep
	return ctx.Err()
}
