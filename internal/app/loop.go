// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"log/slog"
	"time"

	"github.com/sonphfs/excubitorhq/internal/clock"
)

// Loop reads the time once per interval and calls tick with it, until ctx
// ends. The role counts as ready while its ticks succeed. A failing tick is repeated at the next interval. Only the first
// failure of a row is logged, and the recovery, so that an outage of the
// database does not fill the log.
func Loop(ctx context.Context, c clock.Clock, every time.Duration, logger *slog.Logger, status *Status, tick func(ctx context.Context, now time.Time) error) error {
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
		if err := c.Sleep(ctx, every); err != nil {
			return err
		}
	}
}
