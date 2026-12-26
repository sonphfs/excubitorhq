// SPDX-License-Identifier: Apache-2.0

// Package engine turns stored events into alert groups and notifications.
// A new group starts the escalation policy of its route. Without one
// every change of a group is one message to one chat.
package engine

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"

	"github.com/sonphfs/excubitorhq/internal/app"
	"github.com/sonphfs/excubitorhq/internal/clock"
	"github.com/sonphfs/excubitorhq/internal/expr"
	"github.com/sonphfs/excubitorhq/internal/notify"
	"github.com/sonphfs/excubitorhq/internal/platform/obs"
	"github.com/sonphfs/excubitorhq/internal/routing"
	"github.com/sonphfs/excubitorhq/internal/store"
)

const (
	pollInterval      = time.Second // ADR-0003
	batchSize         = 100
	partitionInterval = time.Hour // ADR-0010
	// Alerts go first: a tick records few schedules, and what fails waits a
	// while.
	schedulesPerTick = 20
	// gapInterval is the time between two looks for schedules to check for
	// gaps. The store decides which of them are due.
	gapInterval = time.Minute
	retryPause  = time.Minute
	timeFormat  = "2006-01-02 15:04:05 UTC"
)

// Inbox is the part of the store that the engine uses.
type Inbox interface {
	ProcessInbox(ctx context.Context, organizationID string, now time.Time, limit int32, decide func(store.Event) store.Decision) (int, error)
}

// Engine is the work of the engine role.
type Engine struct {
	Inbox          Inbox
	Timers         Timers
	Clock          clock.Clock
	Logger         *slog.Logger
	Status         *app.Status
	Metrics        *obs.EngineMetrics // may be nil
	Hints          <-chan struct{}    // announces new events; nil to poll only
	OrganizationID string
	ChatID         string // the Telegram chat for alerts without a policy, and for notices of a team without a shared channel
	EmailCopies    bool   // a page of a person also goes to their verified email addresses

	// MaintainPartitions creates the partitions for the coming days and drops
	// the old ones.
	MaintainPartitions func(ctx context.Context, now time.Time) error
	// RecordShifts stores the shifts of one schedule that have ended. It
	// returns false if there was nothing to do.
	RecordShifts func(ctx context.Context, organizationID string, now time.Time) (bool, error)
	// WarnOfGaps checks one schedule for times when nobody is on call. It
	// returns false if there was none to check.
	WarnOfGaps func(ctx context.Context, organizationID string, now time.Time, v store.Voice) (bool, error)

	// TimerHandlers does the work of each kind of timer. A timer of another
	// kind stays pending: it belongs to a newer version of the server. Nil
	// means all that the server has.
	TimerHandlers map[string]TimerHandler

	mappings   expr.Cache
	conditions expr.Conditions
}

// Run works until ctx ends.
func (e *Engine) Run(ctx context.Context) error {
	if e.TimerHandlers == nil {
		e.TimerHandlers = map[string]TimerHandler{store.EscalationStep: e.fire, store.SnoozeExpiry: e.fire, store.AcknowledgementExpiry: e.fire, store.HoldEnd: e.fire}
	}
	// Two loops, so that a long inbox does not make an escalation late.
	statuses := e.Status.Split(2)
	return app.Together(ctx,
		func(ctx context.Context) error { return e.runInbox(ctx, statuses[0]) },
		func(ctx context.Context) error { return e.runTimers(ctx, statuses[1]) },
	)
}

func (e *Engine) runInbox(ctx context.Context, status *app.Status) error {
	var nextPartitions, nextShifts, nextGaps time.Time
	return app.Loop(ctx, e.Clock, pollInterval, e.Hints, e.Logger, status, func(ctx context.Context, now time.Time) error {
		for {
			var decided []processed // counts only if the transaction succeeds
			count, err := e.Inbox.ProcessInbox(ctx, e.OrganizationID, now, batchSize, func(event store.Event) store.Decision {
				d := e.decide(ctx, event)
				decided = append(decided, processed{event.ReceivedAt, d.MappingError == ""})
				return d
			})
			if err != nil {
				return err
			}
			e.count(decided)
			if count > 0 {
				e.Logger.Info("events processed", "organization_id", e.OrganizationID, "count", count)
			}
			// The rest is no reason to hold up alerts. It is tried again later.
			if !now.Before(nextPartitions) {
				nextPartitions = now.Add(partitionInterval)
				if err := e.MaintainPartitions(ctx, now); err != nil {
					e.Logger.Error("partitions not maintained", "error", err.Error())
					nextPartitions = now.Add(retryPause)
				}
			}
			if !now.Before(nextShifts) {
				nextShifts = now.Add(pollInterval)
				if err := e.recordShifts(ctx, now); err != nil {
					// The rules do not change without the log, so it can catch up.
					e.Logger.Error("shifts not recorded", "organization_id", e.OrganizationID, "error", err.Error())
					nextShifts = now.Add(retryPause)
				}
			}
			if !now.Before(nextGaps) {
				nextGaps = now.Add(gapInterval)
				if err := e.warnOfGaps(ctx, now); err != nil {
					e.Logger.Error("gaps in schedules not checked", "organization_id", e.OrganizationID, "error", err.Error())
				}
			}
			if count == 0 {
				return nil
			}
			// In a storm the inbox may not be empty for a long time. The role
			// works all the same, and a step of an escalation counts from the
			// time of its own batch.
			status.Set(true)
			if now, err = e.Clock.Sync(ctx); err != nil {
				return err
			}
		}
	})
}

// processed is an event that the engine has decided about.
type processed struct {
	receivedAt time.Time
	readable   bool
}

func (e *Engine) count(events []processed) {
	now := e.Clock.Now()
	for _, event := range events {
		result := obs.EventApplied
		if !event.readable {
			result = obs.EventUnmappable
		}
		e.Metrics.EventProcessed(result, now.Sub(event.receivedAt))
	}
}

func (e *Engine) recordShifts(ctx context.Context, now time.Time) error {
	for range schedulesPerTick {
		if found, err := e.RecordShifts(ctx, e.OrganizationID, now); err != nil || !found {
			return err
		}
	}
	return nil
}

func (e *Engine) warnOfGaps(ctx context.Context, now time.Time) error {
	for range schedulesPerTick {
		if found, err := e.WarnOfGaps(ctx, e.OrganizationID, now, e.voice()); err != nil || !found {
			return err
		}
	}
	return nil
}

func (e *Engine) decide(ctx context.Context, event store.Event) store.Decision {
	d := store.Decision{Voice: e.voice()}
	alert, err := e.read(ctx, event)
	if err == nil {
		d.Alert = new(store.Alert(alert))
		d.Route = func(rules []routing.Rule, atWork bool) routing.Choice {
			return e.route(ctx, event, alert, rules, atWork)
		}
	} else {
		// Someone meant to raise an alarm. A page without a title is better
		// than no page. It has no group, because nothing would close it, and
		// an open group keeps later pages back.
		d.MappingError = err.Error()
		alert = expr.Alert{Status: expr.Firing, Severity: expr.Critical, Title: "An alert arrived that could not be read: " + d.MappingError}
	}
	d.Message = message(alert, event.ReceivedAt)
	return d
}

func (e *Engine) read(ctx context.Context, event store.Event) (expr.Alert, error) {
	expression := event.MappingExpression
	if expression == "" {
		var found bool
		if expression, found = expr.Preset(event.SourceType); !found {
			return expr.Alert{}, errors.New("this version of the server has no preset for the source type " + event.SourceType)
		}
	}
	mapping, err := e.mappings.Compile(expression)
	if err != nil {
		return expr.Alert{}, err
	}
	return mapping.Read(ctx, event.Payload)
}

// maxRouting is the time for all rules of an alert together.
const maxRouting = time.Second

// route finds the first rule that an alert meets.
func (e *Engine) route(ctx context.Context, event store.Event, a expr.Alert, rules []routing.Rule, atWork bool) routing.Choice {
	ctx, cancel := context.WithTimeout(ctx, maxRouting)
	defer cancel()
	choice := routing.Choose(rules, func(text string) (bool, error) {
		condition, err := e.conditions.Compile(text)
		if err != nil {
			return false, err
		}
		return condition.Met(ctx, expr.Facts{Title: a.Title, Severity: a.Severity, Labels: a.Labels, WorkingHours: atWork})
	})
	for _, failure := range choice.Failures {
		if !errors.Is(failure.Err, expr.ErrNoLabel) {
			// Without the reason, which can quote the alert.
			e.Logger.Warn("routing rule not evaluated", "organization_id", e.OrganizationID, "integration_id", event.IntegrationID, "rule", failure.Rule+1)
		}
	}
	return choice
}

// message words the messages that belong to no escalation.
func message(a expr.Alert, receivedAt time.Time) string {
	return notify.Content{
		Head: strings.ToUpper(a.Status) + " " + a.Severity, Title: a.Title, Labels: notify.Labels(a.Labels),
		More: []notify.Field{{Name: "Received", Value: receivedAt.UTC().Format(timeFormat)}},
	}.Encode()
}
