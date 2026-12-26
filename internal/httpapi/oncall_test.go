// SPDX-License-Identifier: Apache-2.0

package httpapi_test

import (
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/sonphfs/excubitorhq/internal/apiclient"
	"github.com/sonphfs/excubitorhq/internal/clock"
	"github.com/sonphfs/excubitorhq/internal/schedule"
	"github.com/sonphfs/excubitorhq/internal/schedule/scheduletest"
	"github.com/sonphfs/excubitorhq/internal/store"
)

func onCall(t *testing.T, c *apiclient.ClientWithResponses, schedule uuid.UUID, when *time.Time) apiclient.OnCall {
	t.Helper()
	got := must(c.GetOnCallWithResponse(t.Context(), schedule, &apiclient.GetOnCallParams{At: when}))
	if got.JSON200 == nil {
		t.Fatalf("on call at %v: %d %s", when, got.StatusCode(), got.Body)
	}
	return *got.JSON200
}

func TestOnCall(t *testing.T) {
	t.Parallel()
	f := newFixture(t) // it is Monday 09:00:00.123456 UTC
	r := newRoster(t, f)
	ctx := t.Context()
	s := r.schedule(t, "Primary", "UTC", r.daily())
	hours := func(h int) *time.Time { return ptr(at.Add(time.Duration(h) * time.Hour)) }
	who := func(when *time.Time) *uuid.UUID { return onCall(t, r.ClientWithResponses, s.Id, when).UserId }

	now := onCall(t, r.ClientWithResponses, s.Id, nil)
	same(t, "now", []any{now.At, now.UserId, now.OverrideId}, []any{at, &r.ann, (*uuid.UUID)(nil)})
	same(t, "tomorrow", who(hours(24)), &r.bob)
	same(t, "with an offset", who(ptr(hours(24).In(time.FixedZone("", 7*3600)))), &r.bob)
	same(t, "in 90 days", who(hours(90*24)), &r.ann)

	// An override counts from the next request on, up to its end.
	o := r.override(t, s.Id, r.bob, at.Add(-time.Hour), at.Add(time.Hour)).JSON201
	now = onCall(t, r.ClientWithResponses, s.Id, nil)
	same(t, "with an override", []any{now.UserId, now.OverrideId}, []any{&r.bob, &o.Id})
	same(t, "just before its end", who(ptr(at.Add(time.Hour-time.Microsecond))), &r.bob)
	same(t, "at its end", who(hours(1)), &r.ann)
	must(r.DeleteOverrideWithResponse(ctx, s.Id, o.Id))
	same(t, "without it", who(nil), &r.ann)

	// So does a new rotation. It does not change the past.
	f.clock.Advance(time.Hour)
	later := r.daily()
	later.StartDate = "2027-01-06"
	must(r.UpdateScheduleWithResponse(ctx, s.Id, nil, apiclient.ScheduleUpdate{Rotation: &later}))
	same(t, "before the first handover", who(nil), (*uuid.UUID)(nil))

	same(t, "a minute ago, before the change", who(ptr(at.Add(59*time.Minute))), &r.ann)

	for name, when := range map[string]*time.Time{"before the schedule existed": ptr(at.Add(-time.Second)), "after 90 days": ptr(at.Add(90*24*time.Hour + time.Hour + time.Second))} {
		got := must(r.GetOnCallWithResponse(ctx, s.Id, &apiclient.GetOnCallParams{At: when}))
		wantCode(t, name, got.ApplicationproblemJSON400, "malformed_request")
	}
	wantCode(t, "no schedule", must(r.GetOnCallWithResponse(ctx, uuid.New(), nil)).ApplicationproblemJSON404, "not_found")
	wantCode(t, "another organization", must(f.client(t, "eve").GetOnCallWithResponse(ctx, s.Id, nil)).ApplicationproblemJSON404, "not_found")
}

func TestWarningsAboutPeopleWhoCannotBePaged(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	r := newRoster(t, f)
	s := r.schedule(t, "Primary", "UTC", r.daily())
	exec := func(sql string, args ...any) {
		t.Helper()
		if err := f.exec(sql, append([]any{store.Default.OrganizationID}, args...)...); err != nil {
			t.Fatal(err)
		}
	}
	warned := func() (got []uuid.UUID) {
		for _, w := range onCall(t, r.ClientWithResponses, s.Id, nil).Warnings {
			got = append(got, w.UserId)
		}
		return got
	}

	first := onCall(t, r.ClientWithResponses, s.Id, nil).Warnings
	if len(first) != 2 {
		t.Fatalf("warnings %+v, want one for each person", first)
	}
	same(t, "the first warning", first[0], apiclient.OnCallWarning{
		Code: "no_paging_channel", UserId: r.ann, Start: at,
		Detail: "Ann has a shift in the next 24 hours, but no verified paging channel. Email does not count.",
	})
	same(t, "the start of the next shift", first[1].Start, time.Date(2027, 1, 5, 9, 0, 0, 0, time.UTC))

	exec(`INSERT INTO contact_method (organization_id, id, user_id, type, address, verified_at, created_at)
		VALUES ($1, gen_random_uuid(), $2, 'email', 'ann@example.com', $3, $3)`, r.ann, at)
	same(t, "a verified email address does not help", warned(), []uuid.UUID{r.ann, r.bob})
	account := uuid.New()
	exec(`INSERT INTO chat_identity (organization_id, id, user_id, provider, external_user_id, linked_at)
		VALUES ($1, $2, $3, 'telegram', '1', $4)`, account, r.ann, at)
	exec(`INSERT INTO contact_method (organization_id, id, user_id, type, chat_identity_id, created_at)
		VALUES ($1, gen_random_uuid(), $2, 'telegram', $3, $4)`, r.ann, account, at)
	same(t, "nor does an unverified Telegram account", warned(), []uuid.UUID{r.ann, r.bob})
	exec(`UPDATE contact_method SET verified_at = $3 WHERE organization_id = $1 AND chat_identity_id = $2`, account, at)
	same(t, "a verified Telegram account does", warned(), []uuid.UUID{r.bob})
	exec(`UPDATE chat_identity SET unlinked_at = $3 WHERE organization_id = $1 AND id = $2`, account, at)
	same(t, "until it is unlinked", warned(), []uuid.UUID{r.ann, r.bob})

	r.override(t, s.Id, r.ann, at, at.Add(48*time.Hour))
	same(t, "only people with a shift count, each once", warned(), []uuid.UUID{r.ann})
}

var weekdays = []string{"sunday", "monday", "tuesday", "wednesday", "thursday", "friday", "saturday"}

// The worked examples of the documents, asked through the API (EXC-179): it
// must name the right person at the first and the last instant of every shift.
func TestOnCallAgreesWithTheTables(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	r := newRoster(t, f)
	asked := 0
	const samples = 8 // several of them with layers and time windows (EXC-303)
	scheduletest.CheckTables(t, func(s schedule.Schedule, from, to time.Time) []schedule.Shift {
		shifts, err := schedule.Shifts(s, from, to)
		if err != nil {
			t.Fatal(err)
		}
		if slices.ContainsFunc(s.Layers, func(l schedule.Layer) bool { return len(l.ByDay) > 0 }) {
			return shifts // the API has no handovers on several weekdays
		}
		asked++

		users := map[string]uuid.UUID{}
		user := func(name string) uuid.UUID {
			if _, found := users[name]; !found {
				users[name] = createUser(t, r.ClientWithResponses, uuid.NewString()+"@example.com").Id
			}
			return users[name]
		}
		// A server whose present is the beginning of the window.
		past := *f
		past.url = f.serve(clock.NewFake(from))
		api := roster{ClientWithResponses: past.client(t, "ann"), team: r.team}
		var layers []apiclient.Rotation
		for _, l := range s.Layers {
			rotation := apiclient.Rotation{
				Type: apiclient.RotationType(l.Frequency), HandoverTime: l.HandoverTime.String(), StartDate: l.StartsOn.String(), Interval: ptr(int32(l.Interval)), //nolint:gosec // small
			}
			if l.Frequency == schedule.Weekly {
				rotation.HandoverWeekday = ptr(apiclient.RotationHandoverWeekday(weekdays[l.StartsOn.Weekday()]))
			}
			for _, name := range l.Participants {
				rotation.Participants = append(rotation.Participants, user(name))
			}
			var windows []apiclient.TimeWindow
			for _, w := range l.Windows {
				window := apiclient.TimeWindow{StartTime: w.Start.String(), EndTime: w.End.String()}
				var days []string
				for _, day := range w.ByDay {
					days = append(days, weekdays[day])
				}
				if len(days) > 0 {
					window.Weekdays = &days
				}
				windows = append(windows, window)
			}
			if len(windows) > 0 {
				rotation.TimeWindows = &windows
			}
			layers = append(layers, rotation)
		}
		id := api.schedule(t, uuid.NewString(), s.TimeZone, layers[0], layers[1:]...).Id
		for _, o := range s.Overrides {
			if got := api.override(t, id, user(o.Participant), o.Start, o.End); got.JSON201 == nil {
				t.Fatalf("create an override: %d %s", got.StatusCode(), got.Body)
			}
		}
		for _, shift := range shifts {
			want := user(shift.Participant)
			for _, when := range []time.Time{shift.Start, shift.End.Add(-time.Microsecond)} {
				same(t, s.TimeZone+" at "+when.String(), onCall(t, api.ClientWithResponses, id, &when).UserId, &want)
			}
			if i := slices.IndexFunc(shifts, func(other schedule.Shift) bool { return other.End.Equal(shift.Start) }); i < 0 && shift.Start.After(from) {
				before := shift.Start.Add(-time.Microsecond)
				same(t, "nobody at "+before.String(), onCall(t, api.ClientWithResponses, id, &before).UserId, (*uuid.UUID)(nil))
			}
		}
		return shifts
	})
	// Rows 1 to 20 but 19, D01 to D47 but D34 and D35, and the samples.
	if asked != 19+45+samples {
		t.Errorf("the API answered for %d examples, want %d", asked, 19+45+samples)
	}
}
