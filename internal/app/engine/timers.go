// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"runtime/debug"
	"slices"
	"time"

	"github.com/sonphfs/excubitorhq/internal/app"
	"github.com/sonphfs/excubitorhq/internal/platform/obs"
	"github.com/sonphfs/excubitorhq/internal/store"
)

const (
	timerInterval = time.Second // ADR-0005
	timersPerPage = 100
)

// Timers is the part of the store that runs timers.
type Timers interface {
	DueTimers(ctx context.Context, organizationID string, now time.Time, kinds []string, after store.Timer, limit int32) ([]store.Timer, error)
	ExecuteTimer(ctx context.Context, organizationID string, t store.Timer, now time.Time, do func(tx *store.Store) error) (bool, error)
}

// TimerHandler does what a timer is for, and only through tx: its changes
// are stored together with the mark that the timer was executed. It runs
// again if that fails, so it must not call a service.
type TimerHandler func(ctx context.Context, tx *store.Store, t store.Timer, now time.Time) error

// runTimers executes due timers until ctx ends. Every replica does this, and
// none of them leads.
func (e *Engine) runTimers(ctx context.Context, status *app.Status) error {
	kinds := slices.Sorted(maps.Keys(e.TimerHandlers))
	logger := e.Logger.With("component", "timer")
	failing := map[string]time.Time{} // by ID, when the failure was logged last
	return app.Loop(ctx, e.Clock, timerInterval, nil, logger, status, func(ctx context.Context, now time.Time) error {
		defer func() { e.Metrics.TimersScanned(e.Clock.Now().Sub(now)) }()
		before := failing
		failing = map[string]time.Time{}
		var last store.Timer
		for {
			due, err := e.Timers.DueTimers(ctx, e.OrganizationID, now, kinds, last, timersPerPage)
			if err != nil {
				return err
			}
			for _, t := range due {
				executed, problem, err := e.execute(ctx, t, now)
				if err != nil {
					return err
				}
				line := logger.With("organization_id", e.OrganizationID, "alert_group_id", t.AlertGroupID, "timer_kind", t.Kind)
				if problem != nil {
					// The next ones do not wait for it. It is tried again in
					// each tick, but not logged each time.
					failing[t.ID] = before[t.ID]
					if now.Sub(before[t.ID]) >= retryPause {
						failing[t.ID] = now
						line.Error("timer failed, retrying", "error", problem.Error(), "due_at", t.DueAt)
					}
				} else if executed {
					e.Metrics.TimerExecuted(obs.TimerKind(t.Kind), now.Sub(t.DueAt))
					line.Info("timer executed", "late_seconds", now.Sub(t.DueAt).Seconds())
				}
			}
			if len(due) < timersPerPage {
				return nil
			}
			last = due[len(due)-1]
		}
	})
}

// execute returns a problem if the handler fails, and an error if the
// database does.
func (e *Engine) execute(ctx context.Context, t store.Timer, now time.Time) (executed bool, problem, err error) {
	executed, err = e.Timers.ExecuteTimer(ctx, e.OrganizationID, t, now, func(tx *store.Store) error {
		problem = handle(ctx, e.TimerHandlers[t.Kind], tx, t, now)
		return problem
	})
	if problem != nil {
		return false, problem, ctx.Err()
	}
	return executed, nil, err
}

// handle turns a panic into an error: one bad timer must not stop the rest.
func handle(ctx context.Context, handler TimerHandler, tx *store.Store, t store.Timer, now time.Time) (err error) {
	defer func() {
		if value := recover(); value != nil {
			err = errors.New(fmt.Sprint("panic: ", value, "\n", string(debug.Stack())))
		}
	}()
	return handler(ctx, tx, t, now)
}
