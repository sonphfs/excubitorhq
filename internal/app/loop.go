// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"errors"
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

// Share passes each hint on to count loops. It returns count nil channels if
// hints is nil.
func Share(ctx context.Context, hints <-chan struct{}, count int) []<-chan struct{} {
	shared := make([]<-chan struct{}, count)
	if hints == nil {
		return shared
	}
	all := make([]chan struct{}, count)
	for i := range all {
		all[i] = make(chan struct{}, 1)
		shared[i] = all[i]
	}
	go func() {
		for {
			select {
			case <-hints:
			case <-ctx.Done():
				return
			}
			for _, one := range all {
				select {
				case one <- struct{}{}:
				default: // it has not seen the last one yet
				}
			}
		}
	}()
	return shared
}

// Together runs several loops of one role until the first of them returns,
// ends the others, and returns what the first one did, together with what
// goes wrong in the others at the end. A panic in one is an
// error, which the Supervisor handles like a panic of the role.
func Together(ctx context.Context, runs ...RunFunc) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	results := make(chan error, len(runs))
	for _, run := range runs {
		go func() { results <- runOnce(ctx, run) }()
	}
	err := <-results
	cancel()
	for range len(runs) - 1 {
		if other := <-results; !errors.Is(other, context.Canceled) {
			err = errors.Join(err, other)
		}
	}
	return err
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
