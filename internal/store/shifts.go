// SPDX-License-Identifier: Apache-2.0

package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/sonphfs/excubitorhq/internal/schedule"
	"github.com/sonphfs/excubitorhq/internal/store/gen"
)

const (
	// instant is the shortest time that the database can tell apart.
	instant = time.Microsecond
	// recordAhead is how far the engine looks for the end of a shift before
	// it goes away. A shift of a rotation is over by then.
	recordAhead = 8 * 24 * time.Hour
)

// Shift is a period in which one user is on call.
type Shift struct {
	UserID     string
	OverrideID string // empty for a shift of the rotation
	Start      time.Time
	End        time.Time
}

// shifts computes the shifts of a schedule from its rules.
func shifts(ctx context.Context, q *gen.Queries, organizationID string, v Schedule, from, to time.Time) ([]Shift, error) {
	rows, err := q.ListOverridesBetween(ctx, gen.ListOverridesBetweenParams{
		OrganizationID: organizationID, ScheduleID: v.ID, StartsAt: from, EndsAt: to,
	})
	if err != nil {
		return nil, translate(err)
	}
	rules := schedule.Schedule{TimeZone: v.TimeZone, Layers: []schedule.Layer{v.Rotation}}
	for _, row := range rows {
		rules.Overrides = append(rules.Overrides, schedule.Override{Participant: row.UserID, Start: row.StartsAt, End: row.EndsAt})
	}
	computed, err := schedule.Shifts(rules, from, to)
	if err != nil {
		return nil, err
	}
	result := make([]Shift, len(computed))
	for i, shift := range computed {
		result[i] = Shift{UserID: shift.Participant, Start: shift.Start, End: shift.End}
		if shift.Override >= 0 {
			result[i].OverrideID = rows[shift.Override].ID
		}
	}
	return result, nil
}

// ShiftsAhead returns who is on call from one instant to another, by the
// rules of now. The first and the last shift are cut off at the two ends.
func (s *Store) ShiftsAhead(ctx context.Context, organizationID string, v Schedule, from, to time.Time) ([]Shift, error) {
	return shifts(ctx, s.queries, organizationID, v, from, to)
}

// OnCallAt returns the user who is or was on call at an instant, and the
// override that says so. Both are empty if it is nobody. The answer for the
// past comes from the log, so no later change of the rules touches it.
func (s *Store) OnCallAt(ctx context.Context, organizationID string, v Schedule, at time.Time) (userID, overrideID string, err error) {
	if at.Before(v.recordedUntil) {
		row, err := s.queries.GetShiftAt(ctx, gen.GetShiftAtParams{OrganizationID: organizationID, ScheduleID: v.ID, At: at})
		if errors.Is(err, pgx.ErrNoRows) {
			return "", "", nil
		}
		if err != nil {
			return "", "", translate(err)
		}
		return row.UserID, orEmpty(row.OverrideID), nil
	}
	at = at.Truncate(instant)
	found, err := s.ShiftsAhead(ctx, organizationID, v, at, at.Add(instant))
	if err != nil || len(found) == 0 {
		return "", "", err
	}
	return found[0].UserID, found[0].OverrideID, nil
}

// RecordShifts takes one schedule in which a shift has ended and moves what
// has taken place into the log. It returns false if there is none.
func (s *Store) RecordShifts(ctx context.Context, organizationID string, now time.Time) (bool, error) {
	now = now.Truncate(instant)
	found := false
	err := s.inTx(ctx, func(q *gen.Queries) error {
		row, err := q.LockScheduleToRecord(ctx, gen.LockScheduleToRecordParams{OrganizationID: organizationID, Present: now})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return translate(err)
		}
		found = true
		v, err := toSchedule(q.GetSchedule(ctx, gen.GetScheduleParams{OrganizationID: organizationID, ID: row.ID}))
		if err != nil {
			return err
		}
		ahead, err := shifts(ctx, q, organizationID, v, v.recordedUntil, now.Add(recordAhead))
		if err != nil {
			return err
		}
		// The present shift goes on. The log ends where it began.
		until, next := now, now.Add(recordAhead)
		for _, shift := range ahead {
			if shift.End.After(now) {
				until, next = earlier(shift.Start, now), shift.Start
				if !shift.Start.After(now) {
					next = shift.End
				}
				break
			}
		}
		if until.Before(v.recordedUntil) { // another replica has a faster clock
			until = v.recordedUntil
		}
		return record(ctx, q, organizationID, v, ahead, until, next, now)
	})
	return found, err
}

// closeShifts records everything up to now, also the first part of the
// present shift. It comes before every change of the rules, which then count
// from now on. The caller holds the lock of the schedule.
func closeShifts(ctx context.Context, q *gen.Queries, organizationID string, v Schedule, now time.Time) error {
	now = now.Truncate(instant)
	if !now.After(v.recordedUntil) {
		return record(ctx, q, organizationID, v, nil, v.recordedUntil, now, now)
	}
	past, err := shifts(ctx, q, organizationID, v, v.recordedUntil, now)
	if err != nil {
		return err
	}
	return record(ctx, q, organizationID, v, past, now, now, now)
}

func lockAndCloseShifts(ctx context.Context, q *gen.Queries, organizationID, id string, now time.Time) error {
	v, err := lockSchedule(ctx, q, organizationID, id)
	if err != nil {
		return err
	}
	return closeShifts(ctx, q, organizationID, v, now)
}

// record stores the shifts that end by until, removes the overrides that
// are over, and says when to look again.
func record(ctx context.Context, q *gen.Queries, organizationID string, v Schedule, all []Shift, until, next, now time.Time) error {
	for _, shift := range all {
		if shift.End.After(until) {
			break
		}
		err := q.InsertShift(ctx, gen.InsertShiftParams{
			OrganizationID: organizationID, ScheduleID: v.ID, StartsAt: shift.Start, EndsAt: shift.End,
			UserID: shift.UserID, OverrideID: orNull(shift.OverrideID), RecordedAt: now,
		})
		if err != nil {
			return translate(err)
		}
	}
	err := q.DeleteRecordedOverrides(ctx, gen.DeleteRecordedOverridesParams{OrganizationID: organizationID, ScheduleID: v.ID, RecordedUntil: until})
	if err == nil {
		err = q.MarkScheduleRecorded(ctx, gen.MarkScheduleRecordedParams{OrganizationID: organizationID, ID: v.ID, RecordedUntil: until, RecordAt: next})
	}
	if err != nil {
		return translate(err)
	}
	return nil
}

func earlier(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}
	return b
}
