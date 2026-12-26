// SPDX-License-Identifier: Apache-2.0

package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/sonphfs/excubitorhq/internal/store/gen"
)

// DefaultAckTimeout is how long an acknowledgement holds if the policy says
// nothing else, or if there is none.
const DefaultAckTimeout = 30 * time.Minute

// GroupState is where an alert group stands. It explains why an action was
// refused.
type GroupState struct {
	Status         string // firing, acknowledged, snoozed or resolved
	AcknowledgedBy string // a user, if Status is acknowledged
	SnoozedUntil   *time.Time
	HeldUntil      *time.Time // the working hours for which an alert of low severity waits
	UnclaimedAt    *time.Time // an escalation has ended, and nobody has taken the group since
}

// GroupState returns the state of a group.
func (s *Store) GroupState(ctx context.Context, organizationID, groupID string) (GroupState, error) {
	row, err := s.queries.GetGroupState(ctx, gen.GetGroupStateParams{OrganizationID: organizationID, ID: groupID})
	if err != nil {
		return GroupState{}, translate(err)
	}
	state := GroupState{Status: row.Status, SnoozedUntil: utc(row.SnoozedUntil), HeldUntil: utc(row.HeldUntil), UnclaimedAt: utc(row.UnclaimedAt)}
	if row.Status == acknowledged {
		state.AcknowledgedBy = orEmpty(row.AcknowledgedByUserID)
	}
	return state, nil
}

func utc(at *time.Time) *time.Time {
	if at == nil {
		return nil
	}
	return new(at.UTC())
}

// Acknowledge records that a user takes care of a group, and stops its
// escalation. The group fires again after the time limit of the policy. Only
// a firing group can be acknowledged.
//
// Acknowledge, Snooze and Resolve return false, and change nothing, if the
// state of the group does not allow the action. The caller checks whether
// the user may do it.
func (s *Store) Acknowledge(ctx context.Context, organizationID, groupID, userID string, now time.Time) (bool, error) {
	return s.respond(ctx, organizationID, groupID, userID, acknowledged, now, func(tx *Store) (string, error) {
		_, err := tx.queries.AcknowledgeGroup(ctx, gen.AcknowledgeGroupParams{OrganizationID: organizationID, ID: groupID, AcknowledgedByUserID: &userID, AcknowledgedAt: &now})
		return firing, err
	}, func(tx *Store) error {
		seconds, err := tx.queries.GetAckTimeout(ctx, gen.GetAckTimeoutParams{OrganizationID: organizationID, ID: groupID})
		if err != nil {
			return err
		}
		limit := time.Duration(seconds) * time.Second
		if limit == 0 {
			limit = DefaultAckTimeout
		}
		return tx.ScheduleTimer(ctx, organizationID, Timer{AlertGroupID: groupID, Kind: AcknowledgementExpiry, DueAt: now.Add(limit)}, now)
	})
}

// Snooze stops the escalation of a firing group until a time. Then it fires
// again.
func (s *Store) Snooze(ctx context.Context, organizationID, groupID, userID string, until, now time.Time) (bool, error) {
	return s.respond(ctx, organizationID, groupID, userID, snoozed, now, func(tx *Store) (string, error) {
		_, err := tx.queries.SnoozeGroup(ctx, gen.SnoozeGroupParams{OrganizationID: organizationID, ID: groupID, SnoozedUntil: &until, UpdatedAt: now})
		return firing, err
	}, func(tx *Store) error {
		return tx.ScheduleTimer(ctx, organizationID, Timer{AlertGroupID: groupID, Kind: SnoozeExpiry, DueAt: until}, now)
	})
}

// Resolve closes a group that is open. An alert that still fires at its
// source opens it again within five minutes, and a new group after that.
func (s *Store) Resolve(ctx context.Context, organizationID, groupID, userID string, now time.Time) (bool, error) {
	return s.respond(ctx, organizationID, groupID, userID, resolved, now, func(tx *Store) (string, error) {
		return tx.queries.ResolveGroup(ctx, gen.ResolveGroupParams{OrganizationID: organizationID, ID: groupID, ResolvedAt: &now})
	}, func(*Store) error { return nil })
}

// respond makes one action of a user: change moves the group and returns the
// state that it left, or no row if it may not. Then schedules what follows.
func (s *Store) respond(ctx context.Context, organizationID, groupID, userID, to string, now time.Time,
	change func(tx *Store) (string, error), then func(tx *Store) error,
) (bool, error) {
	err := s.InTx(ctx, func(tx *Store) error {
		from, err := change(tx)
		if err != nil {
			return err
		}
		if err := tx.endRun(ctx, organizationID, groupID, to, now); err != nil {
			return err
		}
		if err := then(tx); err != nil {
			return err
		}
		if err := markForEdit(ctx, tx.queries, organizationID, groupID, now); err != nil {
			return err
		}
		return tx.queries.LogAlertGroupEvent(ctx, gen.LogAlertGroupEventParams{
			OrganizationID: organizationID, AlertGroupID: groupID, Kind: to, FromStatus: &from, ToStatus: &to,
			ActorKind: "user", ActorUserID: &userID, OccurredAt: now,
		})
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("set a group to %s: %w", to, err)
	}
	return true, nil
}

// returnToFiring ends a state that lasts for a time, and pages again from
// the first step (E24, E25).
func (s *Store) returnToFiring(ctx context.Context, organizationID, groupID, from, kind string, now time.Time, v Voice) error {
	before, err := s.DescribeGroup(ctx, organizationID, groupID)
	if err != nil {
		return err
	}
	policyID, err := s.queries.ReturnGroupToFiring(ctx, gen.ReturnGroupToFiringParams{OrganizationID: organizationID, ID: groupID, Status: from, UpdatedAt: now})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil // E26
	}
	if err != nil {
		return err
	}
	event := systemEvent(organizationID, groupID, kind, now)
	event.FromStatus, event.ToStatus = &from, new(firing)
	if err := s.queries.LogAlertGroupEvent(ctx, event); err != nil {
		return err
	}
	// Before the new pages are there, which are right as they are.
	if err := markForEdit(ctx, s.queries, organizationID, groupID, now); err != nil {
		return err
	}
	return s.page(ctx, organizationID, groupID, policyID, now, v, nil, &Return{From: from, Person: before.Person, At: now})
}

// markForEdit has the messages of a group changed to its new state.
func markForEdit(ctx context.Context, q *gen.Queries, organizationID, groupID string, now time.Time) error {
	return q.MarkMessagesForEdit(ctx, gen.MarkMessagesForEditParams{OrganizationID: organizationID, AlertGroupID: &groupID, EditDueAt: &now})
}
