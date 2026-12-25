// SPDX-License-Identifier: Apache-2.0

package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/sonphfs/excubitorhq/internal/escalation"
	"github.com/sonphfs/excubitorhq/internal/store/gen"
)

// Timer is something that has to happen to an alert group at a later time
// (ADR-0005).
type Timer struct {
	ID           string
	AlertGroupID string
	Kind         string
	DueAt        time.Time
	// Of the kind EscalationStep: the run, and the step that falls due.
	RunID string
	At    escalation.Position
}

// ScheduleTimer adds a timer to a group. The store chooses its ID.
func (s *Store) ScheduleTimer(ctx context.Context, organizationID string, t Timer, now time.Time) error {
	p := gen.InsertTimerParams{OrganizationID: organizationID, ID: newID(), AlertGroupID: t.AlertGroupID, Kind: t.Kind, DueAt: t.DueAt, CreatedAt: now}
	if t.RunID != "" {
		p.EscalationRunID, p.LoopNumber, p.StepPosition = &t.RunID, number(t.At.Loop), number(t.At.Step)
	}
	if err := s.queries.InsertTimer(ctx, p); err != nil {
		return fmt.Errorf("schedule a timer: %w", translate(err))
	}
	return nil
}

// CancelTimers deletes the timers of a group that are not executed yet. Call
// it in the transaction that changes the group, after the change: then no
// timer of the group is being executed.
func (s *Store) CancelTimers(ctx context.Context, organizationID, groupID string) error {
	_, err := s.queries.DeletePendingTimers(ctx, gen.DeletePendingTimersParams{OrganizationID: organizationID, AlertGroupID: groupID})
	if err != nil {
		return fmt.Errorf("cancel timers: %w", translate(err))
	}
	return nil
}

// DueTimers returns up to limit timers of the given kinds that are due, the
// earliest first. It starts after the timer after, or with the first one if
// that is empty. Another replica may execute them in the meantime.
func (s *Store) DueTimers(ctx context.Context, organizationID string, now time.Time, kinds []string, after Timer, limit int32) ([]Timer, error) {
	if after.ID == "" {
		after.ID = "00000000-0000-0000-0000-000000000000"
	}
	rows, err := s.queries.ListDueTimers(ctx, gen.ListDueTimersParams{
		OrganizationID: organizationID, Now: now, Kinds: kinds, AfterDueAt: after.DueAt, AfterID: after.ID, MaxRows: limit,
	})
	if err != nil {
		return nil, fmt.Errorf("list the due timers: %w", err)
	}
	timers := make([]Timer, len(rows))
	for i, row := range rows {
		timers[i] = Timer{
			ID: row.ID, AlertGroupID: row.AlertGroupID, Kind: row.Kind, DueAt: row.DueAt.UTC(), RunID: orEmpty(row.EscalationRunID),
			At: escalation.Position{Loop: int(row.LoopNumber), Step: int(row.StepPosition)},
		}
	}
	return timers, nil
}

// errNoTimer ends the transaction of a timer that is not there to execute.
var errNoTimer = errors.New("the timer is not pending")

// ExecuteTimer runs do in the transaction that marks the timer as executed,
// so both happen or neither. Tx is the store inside of that transaction; the
// group is locked until its end. ExecuteTimer returns false without a call
// of do if the timer is gone, executed, or in use by somebody else.
func (s *Store) ExecuteTimer(ctx context.Context, organizationID string, t Timer, now time.Time, do func(tx *Store) error) (bool, error) {
	err := s.within(ctx, func(tx *Store) error {
		_, err := tx.queries.LockTimer(ctx, gen.LockTimerParams{OrganizationID: organizationID, ID: t.ID})
		if errors.Is(err, pgx.ErrNoRows) {
			return errNoTimer
		}
		if err != nil {
			return err
		}
		if err := do(tx); err != nil {
			return err
		}
		return tx.queries.MarkTimerExecuted(ctx, gen.MarkTimerExecutedParams{OrganizationID: organizationID, ID: t.ID, ExecutedAt: &now})
	})
	if errors.Is(err, errNoTimer) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("execute a timer: %w", err)
	}
	return true, nil
}
