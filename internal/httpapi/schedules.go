// SPDX-License-Identifier: Apache-2.0

package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/sonphfs/excubitorhq/internal/httpapi/gen"
	"github.com/sonphfs/excubitorhq/internal/schedule"
	"github.com/sonphfs/excubitorhq/internal/store"
)

const (
	maxScheduleName = 100
	maxParticipants = 100
)

func weekday(d schedule.Date) gen.RotationHandoverWeekday {
	return gen.RotationHandoverWeekday(strings.ToLower(d.Weekday().String()))
}

// rotation checks a rotation and returns it in the form of the calculator.
func (f *fields) rotation(r gen.Rotation) schedule.Layer {
	l := schedule.Layer{Frequency: schedule.Frequency(r.Type), Interval: 1}
	if !r.Type.Valid() {
		f.add("/rotation/type", "must be daily or weekly")
	}
	if err := l.HandoverTime.UnmarshalText([]byte(r.HandoverTime)); err != nil {
		f.add("/rotation/handover_time", "must be a time like 09:30")
	}
	dateErr := l.StartsOn.UnmarshalText([]byte(r.StartDate))
	if dateErr != nil {
		f.add("/rotation/start_date", "must be a date like 2027-03-14")
	}
	switch {
	case l.Frequency == schedule.Daily && r.HandoverWeekday != nil:
		f.add("/rotation/handover_weekday", "is not allowed for a daily rotation")
	case l.Frequency == schedule.Weekly && (r.HandoverWeekday == nil || !r.HandoverWeekday.Valid()):
		f.add("/rotation/handover_weekday", "must be a day from monday to sunday")
	case l.Frequency == schedule.Weekly && dateErr == nil && *r.HandoverWeekday != weekday(l.StartsOn):
		f.add("/rotation/start_date", "is a "+string(weekday(l.StartsOn))+", but must fall on handover_weekday")
	}
	if n := len(r.Participants); n < 1 || n > maxParticipants {
		f.add("/rotation/participants", "must have 1 to 100 users")
	}
	for _, id := range r.Participants {
		l.Participants = append(l.Participants, id.String())
	}
	return l
}

func toSchedule(s store.Schedule) gen.Schedule {
	r := gen.Rotation{
		Type: gen.RotationType(s.Rotation.Frequency), HandoverTime: s.Rotation.HandoverTime.String(), StartDate: s.Rotation.StartsOn.String(),
	}
	if s.Rotation.Frequency == schedule.Weekly {
		day := weekday(s.Rotation.StartsOn)
		r.HandoverWeekday = &day
	}
	for _, id := range s.Rotation.Participants {
		r.Participants = append(r.Participants, uuid.MustParse(id))
	}
	return gen.Schedule{
		Id: uuid.MustParse(s.ID), TeamId: uuid.MustParse(s.TeamID), Name: s.Name, TimeZone: s.TimeZone, Rotation: r,
		CreatedAt: s.CreatedAt, UpdatedAt: s.UpdatedAt,
	}
}

func toOverride(o store.Override) gen.Override {
	return gen.Override{Id: uuid.MustParse(o.ID), UserId: uuid.MustParse(o.UserID), Start: o.Start, End: o.End, CreatedAt: o.CreatedAt}
}

func scheduleError(ctx context.Context, err error) error {
	switch {
	case errors.Is(err, store.ErrNotFound):
		return newProblem(ctx, http.StatusNotFound, "not_found", "This schedule does not exist.")
	case errors.Is(err, store.ErrTaken):
		return newProblem(ctx, http.StatusConflict, "name_taken", "Another schedule of the team has this name.")
	case errors.Is(err, store.ErrInUse):
		return newProblem(ctx, http.StatusConflict, "in_use", "An escalation policy still pages by this schedule.")
	case errors.Is(err, store.ErrNoUser):
		return (&fields{{Pointer: "/rotation/participants", Detail: "names a user that is not in the organization"}}).problem(ctx)
	case errors.Is(err, store.ErrNoReference):
		return (&fields{{Pointer: "/team_id", Detail: "is not a team of the organization"}}).problem(ctx)
	}
	return err
}

func overrideError(ctx context.Context, err error) error {
	switch {
	case errors.Is(err, store.ErrNotFound):
		return newProblem(ctx, http.StatusNotFound, "not_found", "This schedule or override does not exist.")
	case errors.Is(err, store.ErrOverlap):
		return newProblem(ctx, http.StatusConflict, "override_overlaps", "Another override of the schedule covers a part of this time.")
	case errors.Is(err, store.ErrNoUser):
		return (&fields{{Pointer: "/user_id", Detail: "is not a user of the organization"}}).problem(ctx)
	}
	return err
}

func (a *api) ListSchedules(ctx context.Context, r gen.ListSchedulesRequestObject) (gen.ListSchedulesResponseObject, error) {
	items, next, err := list(ctx, r.Params.Cursor, r.Params.Limit, toSchedule, func(after string, limit int32) ([]store.Schedule, error) {
		return a.Store.Schedules(ctx, callerOf(ctx).OrganizationID, after, limit)
	}, func(s store.Schedule) string { return s.ID })
	if err != nil {
		return nil, err
	}
	return gen.ListSchedules200JSONResponse{Items: items, NextCursor: next}, nil
}

func (a *api) CreateSchedule(ctx context.Context, r gen.CreateScheduleRequestObject) (gen.CreateScheduleResponseObject, error) {
	var f fields
	f.text("/name", r.Body.Name, maxScheduleName)
	f.zone("/time_zone", r.Body.TimeZone)
	v := store.Schedule{TeamID: r.Body.TeamId.String(), Name: r.Body.Name, TimeZone: r.Body.TimeZone, Rotation: f.rotation(r.Body.Rotation)}
	if err := f.problem(ctx); err != nil {
		return nil, err
	}
	created, err := once(ctx, a, r.Params.IdempotencyKey, "createSchedule", "", r.Body, func(s *store.Store) (gen.Schedule, error) {
		return result(ctx, toSchedule, scheduleError)(s.CreateSchedule(ctx, callerOf(ctx).OrganizationID, v, a.Clock.Now()))
	})
	if err != nil {
		return nil, err
	}
	location := baseURL + "/schedules/" + created.Id.String()
	return gen.CreateSchedule201JSONResponse{Body: created, Headers: gen.CreateSchedule201ResponseHeaders{Location: &location}}, nil
}

func (a *api) GetSchedule(ctx context.Context, r gen.GetScheduleRequestObject) (gen.GetScheduleResponseObject, error) {
	s, err := result(ctx, toSchedule, scheduleError)(a.Store.Schedule(ctx, callerOf(ctx).OrganizationID, r.ScheduleId.String()))
	if err != nil {
		return nil, err
	}
	return gen.GetSchedule200JSONResponse(s), nil
}

func (a *api) UpdateSchedule(ctx context.Context, r gen.UpdateScheduleRequestObject) (gen.UpdateScheduleResponseObject, error) {
	var f fields
	var rotation *schedule.Layer
	if r.Body.Name != nil {
		f.text("/name", *r.Body.Name, maxScheduleName)
	}
	if r.Body.TimeZone != nil {
		f.zone("/time_zone", *r.Body.TimeZone)
	}
	if r.Body.Rotation != nil {
		l := f.rotation(*r.Body.Rotation)
		rotation = &l
	}
	if err := f.problem(ctx); err != nil {
		return nil, err
	}
	id := r.ScheduleId.String()
	updated, err := once(ctx, a, r.Params.IdempotencyKey, "updateSchedule", id, r.Body, func(s *store.Store) (gen.Schedule, error) {
		return result(ctx, toSchedule, scheduleError)(s.UpdateSchedule(ctx, callerOf(ctx).OrganizationID, id, a.Clock.Now(), func(v *store.Schedule) {
			if r.Body.TeamId != nil {
				v.TeamID = r.Body.TeamId.String()
			}
			set(&v.Name, r.Body.Name)
			set(&v.TimeZone, r.Body.TimeZone)
			set(&v.Rotation, rotation)
		}))
	})
	if err != nil {
		return nil, err
	}
	return gen.UpdateSchedule200JSONResponse(updated), nil
}

func (a *api) DeleteSchedule(ctx context.Context, r gen.DeleteScheduleRequestObject) (gen.DeleteScheduleResponseObject, error) {
	if err := a.Store.DeleteSchedule(ctx, callerOf(ctx).OrganizationID, r.ScheduleId.String(), a.Clock.Now()); err != nil {
		return nil, scheduleError(ctx, err)
	}
	return gen.DeleteSchedule204Response{}, nil
}

func (a *api) ListOverrides(ctx context.Context, r gen.ListOverridesRequestObject) (gen.ListOverridesResponseObject, error) {
	organization, id := callerOf(ctx).OrganizationID, r.ScheduleId.String()
	if _, err := a.Store.Schedule(ctx, organization, id); err != nil {
		return nil, scheduleError(ctx, err)
	}
	items, next, err := list(ctx, r.Params.Cursor, r.Params.Limit, toOverride, func(after string, limit int32) ([]store.Override, error) {
		end := a.Clock.Now()
		if after != "" {
			var err error
			if end, err = time.Parse(time.RFC3339Nano, after); err != nil {
				return nil, badCursor(ctx)
			}
		}
		return a.Store.Overrides(ctx, organization, id, end, limit)
	}, func(o store.Override) string { return o.End.Format(time.RFC3339Nano) })
	if err != nil {
		return nil, err
	}
	return gen.ListOverrides200JSONResponse{Items: items, NextCursor: next}, nil
}

func (a *api) CreateOverride(ctx context.Context, r gen.CreateOverrideRequestObject) (gen.CreateOverrideResponseObject, error) {
	var f fields
	// The database keeps microseconds.
	o := store.Override{UserID: r.Body.UserId.String(), Start: r.Body.Start.Truncate(time.Microsecond), End: r.Body.End.Truncate(time.Microsecond)}
	switch now := a.Clock.Now(); {
	case !o.End.After(o.Start):
		f.add("/end", "must be after start")
	case !o.End.After(now):
		f.add("/end", "must be in the future")
	}
	if err := f.problem(ctx); err != nil {
		return nil, err
	}
	id := r.ScheduleId.String()
	created, err := once(ctx, a, r.Params.IdempotencyKey, "createOverride", id, r.Body, func(s *store.Store) (gen.Override, error) {
		return result(ctx, toOverride, overrideError)(s.CreateOverride(ctx, callerOf(ctx).OrganizationID, id, o, a.Clock.Now()))
	})
	if err != nil {
		return nil, err
	}
	location := baseURL + "/schedules/" + id + "/overrides/" + created.Id.String()
	return gen.CreateOverride201JSONResponse{Body: created, Headers: gen.CreateOverride201ResponseHeaders{Location: &location}}, nil
}

func (a *api) DeleteOverride(ctx context.Context, r gen.DeleteOverrideRequestObject) (gen.DeleteOverrideResponseObject, error) {
	if err := a.Store.DeleteOverride(ctx, callerOf(ctx).OrganizationID, r.ScheduleId.String(), r.OverrideId.String(), a.Clock.Now()); err != nil {
		return nil, overrideError(ctx, err)
	}
	return gen.DeleteOverride204Response{}, nil
}
