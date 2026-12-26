// SPDX-License-Identifier: Apache-2.0

package httpapi_test

import (
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/sonphfs/excubitorhq/internal/apiclient"
)

// roster is a team with two people, and a client that may change it.
type roster struct {
	*apiclient.ClientWithResponses
	team     uuid.UUID
	ann, bob uuid.UUID
}

func newRoster(t *testing.T, f *fixture) roster {
	t.Helper()
	c := f.client(t, "ann")
	return roster{c, create(t, c, "Core", nil).JSON201.Id, createUser(t, c, "ann@example.com").Id, createUser(t, c, "bob@example.com").Id}
}

func (r roster) daily() apiclient.Rotation {
	return apiclient.Rotation{Type: "daily", HandoverTime: "09:00", StartDate: "2027-01-04", Participants: []uuid.UUID{r.ann, r.bob}}
}

func (r roster) schedule(t *testing.T, name, zone string, rotation apiclient.Rotation, upper ...apiclient.Rotation) apiclient.Schedule {
	t.Helper()
	body := apiclient.ScheduleCreate{TeamId: r.team, Name: name, TimeZone: zone, Rotation: rotation}
	if len(upper) > 0 {
		body.UpperLayers = &upper
	}
	got := must(r.CreateScheduleWithResponse(t.Context(), nil, body))
	if got.JSON201 == nil {
		t.Fatalf("create the schedule %s: %d %s", name, got.StatusCode(), got.Body)
	}
	return *got.JSON201
}

func (r roster) override(t *testing.T, schedule, user uuid.UUID, start, end time.Time) *apiclient.CreateOverrideResponse {
	t.Helper()
	return must(r.CreateOverrideWithResponse(t.Context(), schedule, nil, apiclient.OverrideCreate{UserId: user, Start: start, End: end}))
}

func TestScheduleFromCreationToDeletion(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	r := newRoster(t, f)
	ctx := t.Context()

	s := r.schedule(t, "Primary", "Europe/Berlin", r.daily())
	same(t, "created", s, apiclient.Schedule{
		Id: s.Id, TeamId: r.team, Name: "Primary", TimeZone: "Europe/Berlin", Rotation: r.daily(), CreatedAt: at, UpdatedAt: at,
	})
	same(t, "get", must(r.GetScheduleWithResponse(ctx, s.Id)).JSON200, &s)
	same(t, "list", must(r.ListSchedulesWithResponse(ctx, nil)).JSON200.Items, []apiclient.Schedule{s})
	update := func(u apiclient.ScheduleUpdate) *apiclient.UpdateScheduleResponse {
		return must(r.UpdateScheduleWithResponse(ctx, s.Id, nil, u))
	}
	f.clock.Advance(time.Hour)
	same(t, "an empty update", update(apiclient.ScheduleUpdate{}).JSON200, &s)
	rotation := r.daily()
	same(t, "the same rotation", update(apiclient.ScheduleUpdate{Rotation: &rotation}).JSON200, &s)

	other := create(t, r.ClientWithResponses, "Edge", nil).JSON201.Id
	s.Rotation = apiclient.Rotation{
		Type: "weekly", HandoverTime: "23:59", HandoverWeekday: ptr(apiclient.Sunday), StartDate: "2028-02-27",
		Participants: []uuid.UUID{r.bob, r.ann, r.bob},
	}
	s.TeamId, s.Name, s.TimeZone, s.UpdatedAt = other, "Weekend", "Asia/Kathmandu", at.Add(time.Hour)
	same(t, "every field", update(apiclient.ScheduleUpdate{TeamId: &other, Name: &s.Name, TimeZone: &s.TimeZone, Rotation: &s.Rotation}).JSON200, &s)
	same(t, "get after the update", must(r.GetScheduleWithResponse(ctx, s.Id)).JSON200, &s)

	// The name is unique in a team only.
	r.schedule(t, "Weekend", "UTC", r.daily())
	wantCode(t, "a taken name", update(apiclient.ScheduleUpdate{TeamId: &r.team}).ApplicationproblemJSON409, "name_taken")

	wantCode(t, "delete a participant", must(r.DeleteUserWithResponse(ctx, r.bob)).ApplicationproblemJSON409, "in_use")
	wantCode(t, "delete the team", must(r.DeleteTeamWithResponse(ctx, other)).ApplicationproblemJSON409, "in_use")
	r.override(t, s.Id, r.ann, at, at.Add(24*time.Hour))
	same(t, "delete", must(r.DeleteScheduleWithResponse(ctx, s.Id)).StatusCode(), 204)
	wantCode(t, "second delete", must(r.DeleteScheduleWithResponse(ctx, s.Id)).ApplicationproblemJSON404, "not_found")
}

// Requirement B2 (multiple layers).
func TestScheduleWithLayers(t *testing.T) {
	t.Parallel()
	r := newRoster(t, newFixture(t))
	ctx := t.Context()
	office := apiclient.Rotation{
		Type: "weekly", HandoverTime: "00:00", HandoverWeekday: ptr(apiclient.Monday), StartDate: "2027-01-04", Interval: ptr(int32(2)), Participants: []uuid.UUID{r.bob},
		TimeWindows: &[]apiclient.TimeWindow{
			{Weekdays: &[]string{"monday", "friday"}, StartTime: "08:00", EndTime: "18:30"}, {StartTime: "23:00", EndTime: "01:00"},
		},
	}
	night := r.daily()
	night.TimeWindows = &[]apiclient.TimeWindow{{StartTime: "00:00", EndTime: "00:00"}}
	r.schedule(t, "Another", "UTC", r.daily(), night)
	s := r.schedule(t, "Primary", "UTC", r.daily(), office, night)
	same(t, "created", []any{s.Rotation, s.UpperLayers}, []any{r.daily(), &[]apiclient.Rotation{office, night}})
	r.schedule(t, "Third", "UTC", r.daily())
	same(t, "get", must(r.GetScheduleWithResponse(ctx, s.Id)).JSON200, &s)

	var layers []int
	params := apiclient.ListSchedulesParams{Limit: ptr(int32(1))}
	for {
		page := must(r.ListSchedulesWithResponse(ctx, &params)).JSON200
		n := 0
		if upper := page.Items[0].UpperLayers; upper != nil {
			n = len(*upper)
		}
		layers = append(layers, n)
		if params.Cursor = page.NextCursor; params.Cursor == nil {
			break
		}
	}
	slices.Sort(layers)
	same(t, "layers of a list with one schedule on each page", layers, []int{0, 1, 2})

	update := func(u apiclient.ScheduleUpdate) apiclient.Schedule {
		t.Helper()
		got := must(r.UpdateScheduleWithResponse(ctx, s.Id, nil, u))
		if got.JSON200 == nil {
			t.Fatalf("update: %d %s", got.StatusCode(), got.Body)
		}
		return *got.JSON200
	}
	same(t, "a new name keeps the layers", update(apiclient.ScheduleUpdate{Name: ptr("Main")}).UpperLayers, s.UpperLayers)
	same(t, "one layer less", update(apiclient.ScheduleUpdate{UpperLayers: &[]apiclient.Rotation{night}}).UpperLayers, &[]apiclient.Rotation{night})
	same(t, "no upper layers", update(apiclient.ScheduleUpdate{UpperLayers: &[]apiclient.Rotation{}}).UpperLayers, (*[]apiclient.Rotation)(nil))
}

func TestInvalidSchedules(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	r := newRoster(t, f)
	many := make([]uuid.UUID, 101)
	for i := range many {
		many[i] = r.ann
	}
	for _, tt := range []struct {
		name   string
		change func(*apiclient.ScheduleCreate)
		want   string
	}{
		{"no name", func(s *apiclient.ScheduleCreate) { s.Name = "" }, "/name"},
		{"a fixed offset", func(s *apiclient.ScheduleCreate) { s.TimeZone = "+07:00" }, "/time_zone"},
		{"a team that does not exist", func(s *apiclient.ScheduleCreate) { s.TeamId = uuid.New() }, "/team_id"},
		{"nothing in the rotation", func(s *apiclient.ScheduleCreate) { s.Rotation = apiclient.Rotation{} }, "/rotation/handover_time /rotation/participants /rotation/start_date /rotation/type"},
		{"seconds", func(s *apiclient.ScheduleCreate) { s.Rotation.HandoverTime = "09:00:00" }, "/rotation/handover_time"},
		{"24:00", func(s *apiclient.ScheduleCreate) { s.Rotation.HandoverTime = "24:00" }, "/rotation/handover_time"},
		{"a day that does not exist", func(s *apiclient.ScheduleCreate) { s.Rotation.StartDate = "2027-02-29" }, "/rotation/start_date"},
		{"daily with a weekday", func(s *apiclient.ScheduleCreate) {
			s.Rotation.HandoverWeekday = ptr(apiclient.Monday)
		}, "/rotation/handover_weekday"},
		{"weekly without a weekday", func(s *apiclient.ScheduleCreate) { s.Rotation.Type = "weekly" }, "/rotation/handover_weekday"},
		{"weekly from another weekday", func(s *apiclient.ScheduleCreate) {
			s.Rotation.Type, s.Rotation.HandoverWeekday = "weekly", ptr(apiclient.Tuesday)
		}, "/rotation/start_date"},
		{"101 participants", func(s *apiclient.ScheduleCreate) { s.Rotation.Participants = many }, "/rotation/participants"},
		{"a participant that does not exist", func(s *apiclient.ScheduleCreate) { s.Rotation.Participants[1] = uuid.New() }, "/rotation/participants"},
		{"the interval 0", func(s *apiclient.ScheduleCreate) { s.Rotation.Interval = ptr(int32(0)) }, "/rotation/interval"},
		{"the interval 101", func(s *apiclient.ScheduleCreate) { s.Rotation.Interval = ptr(int32(101)) }, "/rotation/interval"},
		{"an empty list of windows", func(s *apiclient.ScheduleCreate) { s.Rotation.TimeWindows = &[]apiclient.TimeWindow{} }, "/rotation/time_windows"},
		{"51 windows", func(s *apiclient.ScheduleCreate) {
			s.Rotation.TimeWindows = ptr(slices.Repeat([]apiclient.TimeWindow{{StartTime: "09:00", EndTime: "17:00"}}, 51))
		}, "/rotation/time_windows"},
		{"windows with wrong times and days", func(s *apiclient.ScheduleCreate) {
			s.Rotation.TimeWindows = &[]apiclient.TimeWindow{{StartTime: "9:00", EndTime: "24:00"}, {StartTime: "09:00", EndTime: "17:00", Weekdays: &[]string{"monday", "Tuesday", "monday"}}, {StartTime: "09:00", EndTime: "17:00", Weekdays: &[]string{}}}
		}, "/rotation/time_windows/0/end_time /rotation/time_windows/0/start_time /rotation/time_windows/1/weekdays/1 /rotation/time_windows/1/weekdays/2 /rotation/time_windows/2/weekdays"},
		{"10 upper layers", func(s *apiclient.ScheduleCreate) {
			s.UpperLayers = ptr(slices.Repeat([]apiclient.Rotation{r.daily()}, 10))
		}, "/upper_layers"},
		{"a mistake in an upper layer", func(s *apiclient.ScheduleCreate) {
			s.UpperLayers = &[]apiclient.Rotation{r.daily(), {Type: "daily", HandoverTime: "9", StartDate: "2027-01-04", Participants: []uuid.UUID{r.ann}}}
		}, "/upper_layers/1/handover_time"},
		{"a person of an upper layer who does not exist", func(s *apiclient.ScheduleCreate) {
			unknown := r.daily()
			unknown.Participants = []uuid.UUID{uuid.New()}
			s.UpperLayers = &[]apiclient.Rotation{r.daily(), unknown}
		}, "/upper_layers/1/participants"},
	} {
		body := apiclient.ScheduleCreate{TeamId: r.team, Name: "Primary", TimeZone: "UTC", Rotation: r.daily()}
		tt.change(&body)
		same(t, tt.name, pointers(must(r.CreateScheduleWithResponse(t.Context(), nil, body)).ApplicationproblemJSON422), tt.want)
	}
	same(t, "schedules after all", len(must(r.ListSchedulesWithResponse(t.Context(), nil)).JSON200.Items), 0)
}

// Requirement B3 (override).
func TestOverrides(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	r := newRoster(t, f)
	ctx := t.Context()
	s, other := r.schedule(t, "Primary", "UTC", r.daily()), r.schedule(t, "Backup", "UTC", r.daily())
	hour := func(h int) time.Time { return at.Truncate(time.Hour).Add(time.Duration(h) * time.Hour) }

	created := r.override(t, s.Id, r.bob, hour(4).In(time.FixedZone("", 7*3600)), hour(6))
	if created.JSON201 == nil {
		t.Fatalf("create: %d %s", created.StatusCode(), created.Body)
	}
	middle := *created.JSON201
	same(t, "created", middle, apiclient.Override{Id: middle.Id, UserId: r.bob, Start: hour(4), End: hour(6), CreatedAt: at})
	for _, overlap := range [][2]int{{4, 6}, {3, 5}, {5, 7}, {3, 7}} {
		got := r.override(t, s.Id, r.ann, hour(overlap[0]), hour(overlap[1]))
		wantCode(t, "an override that overlaps", got.ApplicationproblemJSON409, "override_overlaps")
	}
	before, after := *r.override(t, s.Id, r.ann, hour(-1), hour(4)).JSON201, *r.override(t, s.Id, r.ann, hour(6), hour(7)).JSON201
	r.override(t, other.Id, r.ann, hour(4), hour(6)) // another schedule

	list := func() (got []apiclient.Override) {
		params := apiclient.ListOverridesParams{Limit: ptr(int32(1))}
		for {
			page := must(r.ListOverridesWithResponse(ctx, s.Id, &params)).JSON200
			got = append(got, page.Items...)
			if params.Cursor = page.NextCursor; params.Cursor == nil {
				return got
			}
		}
	}
	same(t, "list", list(), []apiclient.Override{before, middle, after})
	f.clock.Advance(4 * time.Hour)
	same(t, "list without the one that is over", list(), []apiclient.Override{middle, after})
	same(t, "delete", must(r.DeleteOverrideWithResponse(ctx, s.Id, middle.Id)).StatusCode(), 204)
	wantCode(t, "second delete", must(r.DeleteOverrideWithResponse(ctx, s.Id, middle.Id)).ApplicationproblemJSON404, "not_found")
	wantCode(t, "delete with another schedule", must(r.DeleteOverrideWithResponse(ctx, other.Id, after.Id)).ApplicationproblemJSON404, "not_found")

	same(t, "the end is over", pointers(r.override(t, s.Id, r.ann, hour(1), hour(4)).ApplicationproblemJSON422), "/end")
	same(t, "the end is the start", pointers(r.override(t, s.Id, r.ann, hour(9), hour(9)).ApplicationproblemJSON422), "/end")
	same(t, "nobody", pointers(r.override(t, s.Id, uuid.New(), hour(8), hour(9)).ApplicationproblemJSON422), "/user_id")
	wantCode(t, "no schedule", r.override(t, uuid.New(), r.ann, hour(8), hour(9)).ApplicationproblemJSON404, "not_found")
	wantCode(t, "a cursor of another list", must(r.ListOverridesWithResponse(ctx, s.Id, &apiclient.ListOverridesParams{
		Cursor: ptr("eyJhZnRlciI6ImEifQ"),
	})).ApplicationproblemJSON400, "malformed_request")
}

// Two people who take the same night at the same moment do not both get it.
func TestOverridesAtTheSameTime(t *testing.T) {
	t.Parallel()
	r := newRoster(t, newFixture(t))
	s := r.schedule(t, "Primary", "UTC", r.daily())
	status := make([]int, 8)
	var all sync.WaitGroup
	for i := range status {
		all.Go(func() { status[i] = r.override(t, s.Id, r.ann, at, at.Add(time.Hour)).StatusCode() })
	}
	all.Wait()
	count := map[int]int{}
	for _, code := range status {
		count[code]++
	}
	same(t, "answers", count, map[int]int{201: 1, 409: 7})
}

func TestSchedulesStayInTheirOrganization(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	r := newRoster(t, f)
	eve := f.client(t, "eve")
	ctx := t.Context()
	s := r.schedule(t, "Primary", "UTC", r.daily())
	o := r.override(t, s.Id, r.ann, at, at.Add(time.Hour)).JSON201
	evesTeam := create(t, eve, "Core", nil).JSON201.Id
	evesUser := createUser(t, eve, "eve@example.com").Id

	wantCode(t, "get", must(eve.GetScheduleWithResponse(ctx, s.Id)).ApplicationproblemJSON404, "not_found")
	wantCode(t, "update", must(eve.UpdateScheduleWithResponse(ctx, s.Id, nil, apiclient.ScheduleUpdate{Name: ptr("x")})).ApplicationproblemJSON404, "not_found")
	wantCode(t, "delete", must(eve.DeleteScheduleWithResponse(ctx, s.Id)).ApplicationproblemJSON404, "not_found")
	wantCode(t, "list overrides", must(eve.ListOverridesWithResponse(ctx, s.Id, nil)).ApplicationproblemJSON404, "not_found")
	wantCode(t, "delete an override", must(eve.DeleteOverrideWithResponse(ctx, s.Id, o.Id)).ApplicationproblemJSON404, "not_found")
	same(t, "list", len(must(eve.ListSchedulesWithResponse(ctx, nil)).JSON200.Items), 0)
	foreign := r.daily()
	stolen := must(eve.CreateScheduleWithResponse(ctx, nil, apiclient.ScheduleCreate{TeamId: evesTeam, Name: "x", TimeZone: "UTC", Rotation: foreign}))
	same(t, "a schedule with people of another organization", pointers(stolen.ApplicationproblemJSON422), "/rotation/participants")
	same(t, "an override for a person of another organization", pointers(r.override(t, s.Id, evesUser, at.Add(2*time.Hour), at.Add(3*time.Hour)).ApplicationproblemJSON422), "/user_id")
}
