// SPDX-License-Identifier: Apache-2.0

package store

import (
	"context"
	"errors"
	"reflect"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/sonphfs/excubitorhq/internal/schedule"
	"github.com/sonphfs/excubitorhq/internal/store/gen"
)

// ErrOverlap means that the schedule has another override at that time.
var ErrOverlap = errors.New("another override covers a part of this time")

// Schedule is an on-call schedule of a team.
type Schedule struct {
	ID       string
	TeamID   string
	Name     string
	TimeZone string
	// Rotation has the interval 1 and no weekdays: those of its first
	// handover count. The participants are IDs of users.
	Rotation  schedule.Layer
	CreatedAt time.Time
	UpdatedAt time.Time
	// recordedUntil divides the past, which the shift log knows, from the
	// time in which the rules count.
	recordedUntil time.Time
}

// Override puts a user on call from Start up to, but not including, End.
type Override struct {
	ID        string
	UserID    string
	Start     time.Time
	End       time.Time
	CreatedAt time.Time
}

func toSchedule(row gen.GetScheduleRow, err error) (Schedule, error) {
	if err != nil {
		return Schedule{}, translate(err)
	}
	day, minutes := row.ScheduleLayer.StartDate.Time, int(row.ScheduleLayer.HandoverTime.Microseconds/time.Minute.Microseconds())
	return Schedule{
		ID: row.Schedule.ID, TeamID: row.Schedule.TeamID, Name: row.Schedule.Name, TimeZone: row.Schedule.TimeZone,
		Rotation: schedule.Layer{
			Frequency: schedule.Frequency(row.ScheduleLayer.Frequency), Interval: 1,
			StartsOn:     schedule.Date{Year: day.Year(), Month: day.Month(), Day: day.Day()},
			HandoverTime: schedule.TimeOfDay{Hour: minutes / 60, Minute: minutes % 60},
			Participants: row.Participants,
		},
		CreatedAt: row.Schedule.CreatedAt.UTC(), UpdatedAt: row.Schedule.UpdatedAt.UTC(), recordedUntil: row.Schedule.RecordedUntil.UTC(),
	}, nil
}

func toOverride(row gen.ScheduleOverride, err error) (Override, error) {
	if err != nil {
		return Override{}, translate(err)
	}
	return Override{ID: row.ID, UserID: row.UserID, Start: row.StartsAt.UTC(), End: row.EndsAt.UTC(), CreatedAt: row.CreatedAt.UTC()}, nil
}

func insertRotation(ctx context.Context, q *gen.Queries, organizationID, scheduleID string, l schedule.Layer) error {
	at := time.Duration(l.HandoverTime.Hour)*time.Hour + time.Duration(l.HandoverTime.Minute)*time.Minute
	err := q.InsertScheduleLayer(ctx, gen.InsertScheduleLayerParams{
		OrganizationID: organizationID, ScheduleID: scheduleID, Frequency: string(l.Frequency),
		StartDate:    pgtype.Date{Time: time.Date(l.StartsOn.Year, l.StartsOn.Month, l.StartsOn.Day, 0, 0, 0, 0, time.UTC), Valid: true},
		HandoverTime: pgtype.Time{Microseconds: at.Microseconds(), Valid: true},
	})
	for i, id := range l.Participants {
		if err != nil {
			break
		}
		err = q.InsertScheduleParticipant(ctx, gen.InsertScheduleParticipantParams{
			OrganizationID: organizationID, ScheduleID: scheduleID, Position: int32(i), UserID: id,
		})
	}
	return err
}

// CreateSchedule stores a new schedule. The ID and the times of v are not
// used.
func (s *Store) CreateSchedule(ctx context.Context, organizationID string, v Schedule, now time.Time) (Schedule, error) {
	id := newID()
	err := s.inTx(ctx, func(q *gen.Queries) error {
		err := q.InsertSchedule(ctx, gen.InsertScheduleParams{
			OrganizationID: organizationID, ID: id, TeamID: v.TeamID, Name: v.Name, TimeZone: v.TimeZone, CreatedAt: now,
		})
		if err == nil {
			err = insertRotation(ctx, q, organizationID, id, v.Rotation)
		}
		if err == nil {
			v, err = toSchedule(q.GetSchedule(ctx, gen.GetScheduleParams{OrganizationID: organizationID, ID: id}))
		}
		return err
	})
	if err != nil {
		return Schedule{}, translate(err)
	}
	return v, nil
}

// Schedule returns one schedule.
func (s *Store) Schedule(ctx context.Context, organizationID, id string) (Schedule, error) {
	return toSchedule(s.queries.GetSchedule(ctx, gen.GetScheduleParams{OrganizationID: organizationID, ID: id}))
}

// Schedules returns up to limit schedules in the order of their IDs, starting
// after the given one.
func (s *Store) Schedules(ctx context.Context, organizationID, after string, limit int32) ([]Schedule, error) {
	rows, err := s.queries.ListSchedules(ctx, gen.ListSchedulesParams{OrganizationID: organizationID, AfterID: after, MaxRows: limit})
	return all(rows, err, func(row gen.ListSchedulesRow, err error) (Schedule, error) {
		return toSchedule(gen.GetScheduleRow(row), err)
	})
}

// UpdateSchedule lets change edit a schedule and stores the result.
func (s *Store) UpdateSchedule(ctx context.Context, organizationID, id string, now time.Time, change func(*Schedule)) (Schedule, error) {
	var before Schedule
	return update(ctx, s, change, func(q *gen.Queries) (Schedule, error) {
		var err error
		before, err = lockSchedule(ctx, q, organizationID, id)
		return before, err
	}, func(q *gen.Queries, v Schedule) (Schedule, error) {
		if v.TimeZone != before.TimeZone || !reflect.DeepEqual(v.Rotation, before.Rotation) {
			if err := closeShifts(ctx, q, organizationID, before, now); err != nil {
				return Schedule{}, err
			}
		}
		err := q.UpdateSchedule(ctx, gen.UpdateScheduleParams{
			OrganizationID: organizationID, ID: id, TeamID: v.TeamID, Name: v.Name, TimeZone: v.TimeZone, UpdatedAt: now,
		})
		if err == nil {
			err = q.DeleteScheduleLayers(ctx, gen.DeleteScheduleLayersParams{OrganizationID: organizationID, ScheduleID: id})
		}
		if err == nil {
			err = insertRotation(ctx, q, organizationID, id, v.Rotation)
		}
		if err != nil {
			return Schedule{}, translate(err)
		}
		return toSchedule(q.GetSchedule(ctx, gen.GetScheduleParams{OrganizationID: organizationID, ID: id}))
	})
}

// lockSchedule keeps every other change of the schedule out until the end of
// the transaction, and returns the schedule.
func lockSchedule(ctx context.Context, q *gen.Queries, organizationID, id string) (Schedule, error) {
	if _, err := q.LockSchedule(ctx, gen.LockScheduleParams{OrganizationID: organizationID, ID: id}); err != nil {
		return Schedule{}, translate(err)
	}
	return toSchedule(q.GetSchedule(ctx, gen.GetScheduleParams{OrganizationID: organizationID, ID: id}))
}

// DeleteSchedule removes a schedule with its overrides. Its shifts stay in
// the log.
func (s *Store) DeleteSchedule(ctx context.Context, organizationID, id string, now time.Time) error {
	return s.inTx(ctx, func(q *gen.Queries) error {
		if err := lockAndCloseShifts(ctx, q, organizationID, id, now); err != nil {
			return err
		}
		return deleted(q.DeleteSchedule(ctx, gen.DeleteScheduleParams{OrganizationID: organizationID, ID: id}))
	})
}

// CreateOverride stores a new override. The ID and the creation time of o are
// not used.
func (s *Store) CreateOverride(ctx context.Context, organizationID, scheduleID string, o Override, now time.Time) (Override, error) {
	err := s.inTx(ctx, func(q *gen.Queries) error {
		// The lock keeps a second override out until this one is visible.
		if err := lockAndCloseShifts(ctx, q, organizationID, scheduleID, now); err != nil {
			return err
		}
		overlaps, err := q.CountOverlappingOverrides(ctx, gen.CountOverlappingOverridesParams{
			OrganizationID: organizationID, ScheduleID: scheduleID, StartsAt: o.Start, EndsAt: o.End,
		})
		if err != nil {
			return translate(err)
		}
		if overlaps > 0 {
			return ErrOverlap
		}
		o, err = toOverride(q.InsertOverride(ctx, gen.InsertOverrideParams{
			OrganizationID: organizationID, ID: newID(), ScheduleID: scheduleID, UserID: o.UserID, StartsAt: o.Start, EndsAt: o.End, CreatedAt: now,
		}))
		return err
	})
	if err != nil {
		return Override{}, err
	}
	return o, nil
}

// Overrides returns up to limit overrides of a schedule that end after an
// instant, in order.
func (s *Store) Overrides(ctx context.Context, organizationID, scheduleID string, after time.Time, limit int32) ([]Override, error) {
	rows, err := s.queries.ListOverrides(ctx, gen.ListOverridesParams{
		OrganizationID: organizationID, ScheduleID: scheduleID, AfterEnd: after, MaxRows: limit,
	})
	return all(rows, err, toOverride)
}

// DeleteOverride removes an override of a schedule. The part of it that has
// taken place stays in the log.
func (s *Store) DeleteOverride(ctx context.Context, organizationID, scheduleID, id string, now time.Time) error {
	return s.inTx(ctx, func(q *gen.Queries) error {
		if err := lockAndCloseShifts(ctx, q, organizationID, scheduleID, now); err != nil {
			return err
		}
		return deleted(q.DeleteOverride(ctx, gen.DeleteOverrideParams{OrganizationID: organizationID, ScheduleID: scheduleID, ID: id}))
	})
}

// CanBePaged returns those of the users who have a verified paging channel.
func (s *Store) CanBePaged(ctx context.Context, organizationID string, userIDs []string) ([]string, error) {
	ids, err := s.queries.ListUsersThatCanBePaged(ctx, gen.ListUsersThatCanBePagedParams{OrganizationID: organizationID, UserIds: userIDs})
	if err != nil {
		return nil, translate(err)
	}
	return ids, nil
}
