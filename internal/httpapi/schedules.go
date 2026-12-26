// SPDX-License-Identifier: Apache-2.0

package httpapi

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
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
	maxInterval     = 100
	maxWindows      = 50
	maxUpperLayers  = 9
)

func weekday(d schedule.Date) gen.RotationHandoverWeekday {
	return gen.RotationHandoverWeekday(dayName(d.Weekday()))
}

func dayName(day time.Weekday) string { return strings.ToLower(day.String()) }

// rotation checks a rotation and returns it in the form of the calculator.
func (f *fields) rotation(pointer string, r gen.Rotation) schedule.Layer {
	l := schedule.Layer{Frequency: schedule.Frequency(r.Type), Interval: 1}
	if !r.Type.Valid() {
		f.add(pointer+"/type", "must be daily or weekly")
	}
	if r.Interval != nil {
		if l.Interval = int(*r.Interval); l.Interval < 1 || l.Interval > maxInterval {
			f.add(pointer+"/interval", "must be from 1 to 100")
		}
	}
	f.timeOfDay(pointer+"/handover_time", r.HandoverTime, &l.HandoverTime)
	dateErr := l.StartsOn.UnmarshalText([]byte(r.StartDate))
	if dateErr != nil {
		f.add(pointer+"/start_date", "must be a date like 2027-03-14")
	}
	switch {
	case l.Frequency == schedule.Daily && r.HandoverWeekday != nil:
		f.add(pointer+"/handover_weekday", "is not allowed for a daily rotation")
	case l.Frequency == schedule.Weekly && (r.HandoverWeekday == nil || !r.HandoverWeekday.Valid()):
		f.add(pointer+"/handover_weekday", "must be a day from monday to sunday")
	case l.Frequency == schedule.Weekly && dateErr == nil && *r.HandoverWeekday != weekday(l.StartsOn):
		f.add(pointer+"/start_date", "is a "+string(weekday(l.StartsOn))+", but must fall on handover_weekday")
	}
	if n := len(r.Participants); n < 1 || n > maxParticipants {
		f.add(pointer+"/participants", "must have 1 to 100 users")
	}
	for _, id := range r.Participants {
		l.Participants = append(l.Participants, id.String())
	}
	if r.TimeWindows != nil {
		l.Windows = f.windows(pointer+"/time_windows", *r.TimeWindows)
	}
	return l
}

func (f *fields) timeOfDay(pointer, text string, into *schedule.TimeOfDay) {
	if err := into.UnmarshalText([]byte(text)); err != nil {
		f.add(pointer, "must be a time like 09:30")
	}
}

func (f *fields) windows(pointer string, list []gen.TimeWindow) []schedule.Window {
	if len(list) < 1 || len(list) > maxWindows {
		f.add(pointer, "must have 1 to 50 windows. Leave it out for all the time")
	}
	var windows []schedule.Window
	for i, v := range list {
		at := fmt.Sprintf("%s/%d", pointer, i)
		var w schedule.Window
		f.timeOfDay(at+"/start_time", v.StartTime, &w.Start)
		f.timeOfDay(at+"/end_time", v.EndTime, &w.End)
		w.ByDay = f.weekdays(at+"/weekdays", v.Weekdays)
		windows = append(windows, w)
	}
	return windows
}

// weekdays reads names of days, each of which may come only once.
func (f *fields) weekdays(pointer string, names *[]string) []time.Weekday {
	if names == nil {
		return nil
	}
	if len(*names) == 0 {
		f.add(pointer, "must have a day. Leave it out for every day")
	}
	var days []time.Weekday
	for i, name := range *names {
		day := time.Sunday
		for day <= time.Saturday && dayName(day) != name {
			day++
		}
		if day > time.Saturday || slices.Contains(days, day) {
			f.add(fmt.Sprintf("%s/%d", pointer, i), "must be a day from monday to sunday, each at most once")
			continue
		}
		days = append(days, day)
	}
	return days
}

// upperLayers checks the rotations above the first one.
func (f *fields) upperLayers(list *[]gen.Rotation) []schedule.Layer {
	if list == nil {
		return nil
	}
	if len(*list) > maxUpperLayers {
		f.add("/upper_layers", "must have at most 9 rotations")
	}
	var layers []schedule.Layer
	for i, r := range *list {
		layers = append(layers, f.rotation(fmt.Sprintf("/upper_layers/%d", i), r))
	}
	return layers
}

func toSchedule(s store.Schedule) gen.Schedule {
	v := gen.Schedule{
		Id: uuid.MustParse(s.ID), TeamId: uuid.MustParse(s.TeamID), Name: s.Name, TimeZone: s.TimeZone, Rotation: toRotation(s.Rotation),
		CreatedAt: s.CreatedAt, UpdatedAt: s.UpdatedAt,
	}
	if len(s.UpperLayers) > 0 {
		layers := make([]gen.Rotation, len(s.UpperLayers))
		for i, l := range s.UpperLayers {
			layers[i] = toRotation(l)
		}
		v.UpperLayers = &layers
	}
	return v
}

func toRotation(l schedule.Layer) gen.Rotation {
	r := gen.Rotation{Type: gen.RotationType(l.Frequency), HandoverTime: l.HandoverTime.String(), StartDate: l.StartsOn.String()}
	if l.Frequency == schedule.Weekly {
		day := weekday(l.StartsOn)
		r.HandoverWeekday = &day
	}
	if l.Interval > 1 {
		interval := int32(l.Interval) //nolint:gosec // at most maxInterval
		r.Interval = &interval
	}
	for _, id := range l.Participants {
		r.Participants = append(r.Participants, uuid.MustParse(id))
	}
	if len(l.Windows) > 0 {
		r.TimeWindows = new(toWindows(l.Windows))
	}
	return r
}

func toWindows(list []schedule.Window) []gen.TimeWindow {
	windows := make([]gen.TimeWindow, len(list))
	for i, w := range list {
		windows[i] = gen.TimeWindow{StartTime: w.Start.String(), EndTime: w.End.String()}
		if len(w.ByDay) > 0 {
			days := make([]string, len(w.ByDay))
			for j, day := range w.ByDay {
				days[j] = dayName(day)
			}
			windows[i].Weekdays = &days
		}
	}
	return windows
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
		pointer := "/rotation"
		if above := (store.LayerError{}); errors.As(err, &above) && above.Layer > 0 {
			pointer = fmt.Sprintf("/upper_layers/%d", above.Layer-1)
		}
		return (&fields{{Pointer: pointer + "/participants", Detail: "names a user that is not in the organization"}}).problem(ctx)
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
	v := store.Schedule{
		TeamID: r.Body.TeamId.String(), Name: r.Body.Name, TimeZone: r.Body.TimeZone,
		Rotation: f.rotation("/rotation", r.Body.Rotation), UpperLayers: f.upperLayers(r.Body.UpperLayers),
	}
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
		l := f.rotation("/rotation", *r.Body.Rotation)
		rotation = &l
	}
	upper := f.upperLayers(r.Body.UpperLayers)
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
			if r.Body.UpperLayers != nil {
				v.UpperLayers = upper
			}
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
