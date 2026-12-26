// SPDX-License-Identifier: Apache-2.0

package importer_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/sonphfs/excubitorhq/internal/importer"
)

func same(t *testing.T, name string, got, want any) {
	t.Helper()
	if g, w := text(got), text(want); g != w {
		t.Errorf("%s:\n%s\nwant\n%s", name, g, w)
	}
}

func text(v any) string {
	if s, ok := v.(string); ok {
		return strings.TrimSpace(s)
	}
	b, err := json.MarshalIndent(v, "", " ")
	if err != nil {
		return err.Error()
	}
	return string(b)
}

// lines puts a report into words.
func lines(r importer.Report) string {
	var words []string
	for _, l := range r.Changed {
		words = append(words, "~ "+l.String())
	}
	for _, l := range r.Skipped {
		words = append(words, "- "+l.String())
	}
	return strings.Join(words, "\n")
}

// always is a layer that has begun.
func always(id string, users ...string) importer.Layer {
	return importer.Layer{ID: id, Interval: 1, Start: now.Add(-24 * time.Hour), Turns: alone(users...)}
}

func step(wait int, targets ...importer.Target) importer.Step {
	return importer.Step{Wait: wait, Targets: targets}
}

func to(kind importer.TargetKind, id string) importer.Target {
	return importer.Target{Kind: kind, ID: id}
}

func TestConvert(t *testing.T) {
	t.Parallel()
	result := importer.Convert(importer.Model{
		System: "Test", CapturedAt: now,
		Users: people("a", "b"),
		Teams: []importer.Team{{ID: "t1", Name: "Core", Members: []importer.Member{{UserID: "a", Manager: true}, {UserID: "b"}, {UserID: "b"}}}},
		Schedules: []importer.Schedule{{ID: "s1", Name: "Primary", TeamID: "t1", TimeZone: "Europe/Berlin", Layers: []importer.Layer{
			{ID: "l1", Weekly: true, Interval: 2, Start: time.Date(2027, 1, 4, 8, 0, 0, 0, time.UTC), Turns: alone("a", "b"), Windows: []importer.Window{{Weekdays: []time.Weekday{time.Monday}, Start: 480, End: 1080}}},
		}, Overrides: []importer.Override{{ID: "o1", UserID: "b", LayerIDs: []string{"l1"}, Start: now, End: now.Add(time.Hour)}}}},
		Policies: []importer.Policy{{ID: "p1", Name: "Default", Repeat: 2, Steps: []importer.Step{
			step(5, to(importer.ToSchedule, "s1")), step(10, to(importer.ToUser, "a")), step(15, to(importer.ToTeam, "t1")),
		}}},
		Integrations: []importer.Integration{{ID: "i1", Name: "Prometheus", TeamID: "t1", SourceType: "alertmanager", PolicyID: "p1", OldURL: "https://old.example.com/1"}},
	}, "Imported", now)
	same(t, "the report", lines(result.Report), "")
	same(t, "the URLs", result.Report.URLs, []importer.URL{{Integration: "Prometheus", SourceType: "alertmanager", Old: "https://old.example.com/1"}})
	same(t, "the request", result.Change, importer.Change{
		Configuration: importer.Configuration{
			Version: 1,
			Users:   []importer.NewUser{{Email: "a@example.com", Name: "A", Role: "user", TimeZone: "UTC"}, {Email: "b@example.com", Name: "B", Role: "user", TimeZone: "UTC"}},
			Teams: []importer.NewTeam{
				{Name: "Core", Members: []importer.NewMember{{User: "a@example.com", Role: "manager"}, {User: "b@example.com", Role: "member"}}},
				{Name: "Imported", Members: []importer.NewMember{}},
			},
			Schedules: []importer.NewSchedule{{Name: "Primary", Team: "Core", TimeZone: "Europe/Berlin", UpperLayers: []importer.Rotation{}, Rotation: importer.Rotation{
				Type: "weekly", Interval: 2, HandoverTime: "09:00", HandoverWeekday: "monday", StartDate: "2027-01-04", Participants: []string{"a@example.com", "b@example.com"},
				TimeWindows: []importer.TimeWindow{{Weekdays: []string{"monday"}, StartTime: "08:00", EndTime: "18:00"}},
			}}},
			Policies: []importer.NewPolicy{{Name: "Default", Team: "Imported", RepeatCount: 2, Steps: []importer.NewStep{
				{WaitMinutes: 5, Target: map[importer.TargetKind]string{"schedule": "Primary"}},
				{WaitMinutes: 10, Target: map[importer.TargetKind]string{"user": "a@example.com"}},
				{WaitMinutes: 15, Target: map[importer.TargetKind]string{"team": "Core"}},
			}}},
			Services:     []importer.NewService{{Name: "Prometheus", Team: "Core"}},
			Integrations: []importer.NewIntegration{{Name: "Prometheus", Service: "Prometheus", EscalationPolicy: "Default", SourceType: "alertmanager"}},
		},
		Overrides: []importer.NewOverride{{Team: "Core", Schedule: "Primary", User: "b@example.com", Start: now, End: now.Add(time.Hour)}},
	})
}

// Each case is a model and all that the report has to say about it.
func TestConvertReportsEveryDifference(t *testing.T) {
	t.Parallel()
	plain := []importer.Step{step(5, to(importer.ToUser, "a"))}
	hour := func(h int) time.Time { return now.Add(time.Duration(h) * time.Hour) }
	over := always("l9", "a")
	over.End = now
	ending := always("l2", "b")
	ending.End = hour(48)
	broken := always("l2", "b")
	broken.Problem = "turns of months cannot be imported"
	stranger := always("l2", "x")
	nobody := always("l2")
	nobody.Turns = [][]string{{"a"}, {}}
	upper := broken
	upper.Level = 1
	long := always("l2", "a")
	long.Interval = 101
	var crowd []importer.Layer
	for i := range 11 {
		crowd = append(crowd, always(fmt.Sprintf("l%d", i), "a"))
	}
	schedule := func(s importer.Schedule) importer.Model {
		s.ID, s.Name, s.TimeZone = "s1", "Primary", "UTC"
		return importer.Model{Schedules: []importer.Schedule{s}}
	}
	policy := func(steps ...importer.Step) importer.Model {
		return importer.Model{Policies: []importer.Policy{{ID: "p1", Name: "Default", Steps: steps}}}
	}
	for name, c := range map[string]struct {
		model importer.Model
		want  string
	}{
		"users": {
			importer.Model{Users: []importer.User{{ID: "u1", Name: "No address", TimeZone: "UTC"}, {ID: "u2", Name: "Two", Email: " A@example.com", TimeZone: "UTC"}, {ID: "u3", Name: "Three", Email: "f@example.com"}, {ID: "u4", Name: "Four", Email: "g@example.com", TimeZone: "Mars/Olympus"}}},
			`~ user "Two" (u2): another user has the same email address, so they are one person here
~ user "Three" (u3): it has no time zone and gets UTC
~ user "Four" (u4): the time zone "Mars/Olympus" is unknown, so it gets UTC
- user "No address" (u1): it has no valid email address`,
		},
		"names": {
			importer.Model{Teams: []importer.Team{{ID: "t1", Name: "Core"}, {ID: "t2", Name: "Core"}, {ID: "t3", Name: strings.Repeat("x", 101)}, {ID: "t4", Name: strings.Repeat("x", 100)}, {ID: "t5", Name: "a\tb"}, {ID: "t6"}}},
			`~ team "Core" (t2): it is now called "Core (2)"
~ team "` + strings.Repeat("x", 101) + `" (t3): it is now called "` + strings.Repeat("x", 100) + `"
~ team "` + strings.Repeat("x", 100) + `" (t4): it is now called "` + strings.Repeat("x", 96) + ` (2)"
~ team "a\tb" (t5): it is now called "a b"
~ team (t6): it is now called "t6"`,
		},
		"members": {
			importer.Model{Teams: []importer.Team{{ID: "t1", Name: "Core", Members: []importer.Member{{UserID: "x"}}}}},
			`- team_member (x in t1): this user is not imported`,
		},
		"a team that is not there": {
			importer.Model{Policies: []importer.Policy{{ID: "p1", Name: "Default", TeamID: "t9", Steps: plain}}},
			`~ escalation_policy "Default" (p1): its team t9 is not imported, so it belongs to "Imported"`,
		},
		"several people at once": {
			schedule(importer.Schedule{Additive: true, Layers: []importer.Layer{always("l1", "a"), always("l2", "b")}}),
			`~ schedule "Primary" (s1): 2 people can be on call at once, so it became "Primary" and "Primary (2)"`,
		},
		"a layer that is over": {
			schedule(importer.Schedule{Layers: []importer.Layer{always("l1", "a"), over}}),
			`- schedule_layer (in s1): rotations that are over: 1`,
		},
		"a layer that ends": {
			schedule(importer.Schedule{Layers: []importer.Layer{ending}}),
			`- schedule "Primary" (s1): the rotation l2 ends at 2027-01-03T12:00:00Z and no other takes over, and a layer has no end here`,
		},
		"a layer that only adds": {
			schedule(importer.Schedule{Additive: true, Layers: []importer.Layer{always("l1", "a"), broken}}),
			`- schedule_layer (l2 in s1): turns of months cannot be imported`,
		},
		"a layer that others depend on": {
			schedule(importer.Schedule{Layers: []importer.Layer{always("l1", "a"), upper}}),
			`- schedule_layer (l2 in s1): turns of months cannot be imported
- schedule "Primary" (s1): the rotation l2 cannot be imported, and without it the wrong people would be on call`,
		},
		"a stranger, nobody and a long turn": {
			schedule(importer.Schedule{Additive: true, Layers: []importer.Layer{stranger, nobody, long, {ID: "l3"}}}),
			`- schedule_layer (l2 in s1): the user x in it is not imported
- schedule_layer (l2 in s1): a turn of nobody cannot be imported
- schedule_layer (l2 in s1): the length of its turns must be from 1 to 100
- schedule_layer (l3 in s1): it has no participants
- schedule "Primary" (s1): it has no rotation that can be imported`,
		},
		"too many layers": {
			schedule(importer.Schedule{Layers: crowd}),
			`- schedule "Primary" (s1): it needs 11 layers, and a schedule can have 10`,
		},
		"overrides": {
			schedule(importer.Schedule{Layers: []importer.Layer{always("l1", "a")}, Overrides: []importer.Override{
				{ID: "o1", UserID: "a", Start: hour(-2), End: hour(0)},
				{ID: "o2", UserID: "x", Start: hour(1), End: hour(2)},
				{ID: "o3", UserID: "a", Start: hour(3), End: hour(2)},
				{ID: "o4", UserID: "a", LayerIDs: []string{"l9"}, Start: hour(1), End: hour(2)},
				{ID: "o5", UserID: "a", Start: hour(1), End: hour(3)},
				{ID: "o6", UserID: "b", Start: hour(2), End: hour(4)},
				{ID: "o7", Problem: "it puts a team on call", Start: hour(5), End: hour(6)},
			}}),
			`- schedule_override (o2 in s1): the user x is not imported
- schedule_override (o3 in s1): it ends before it begins
- schedule_override (o4 in s1): it applies to some rotations only, and an override applies to the whole schedule here
- schedule_override (o6 in s1): it overlaps another override
- schedule_override (o7 in s1): it puts a team on call
- schedule_override (in s1): overrides that are over: 1`,
		},
		"steps": {
			policy(step(90, to(importer.ToUser, "a")), step(0, to(importer.ToUser, "b")), step(5, to(importer.ToUser, "a"), to(importer.ToUser, "b"))),
			`~ escalation_policy "Default" (p1): step 1 waited 90 minutes and now waits 60
~ escalation_policy "Default" (p1): step 2 waited 0 minutes and now waits 1
~ escalation_policy "Default" (p1): step 3 pages 2 targets at once, which are now steps with a minute between them`,
		},
		"steps that are left out": {
			policy(plain[0], importer.Step{Name: "rule 7", Problem: "it calls a webhook", Wait: 5}, step(5, to(importer.ToSchedule, "s9"))),
			`- escalation_step "rule 7" (in p1): it calls a webhook
- escalation_step "step 3" (in p1): the schedule s9 is not imported`,
		},
		"a policy without steps": {
			importer.Model{Policies: []importer.Policy{{ID: "p1", Name: "Default"}}, Integrations: []importer.Integration{{ID: "i1", Name: "Prometheus", PolicyID: "p1"}}},
			`- escalation_policy "Default" (p1): it has no step that can be imported
- integration "Prometheus" (i1): its escalation policy is not imported, and an alert needs one`,
		},
		"a policy with too many steps": {
			policy(slicesRepeat(plain[0], 21)...),
			`- escalation_policy "Default" (p1): it needs 21 steps, and a policy can have 20`,
		},
		"a policy that repeats often": {
			importer.Model{Policies: []importer.Policy{{ID: "p1", Name: "Default", Steps: plain, Repeat: 9}}},
			`~ escalation_policy "Default" (p1): it was repeated 9 times and is now repeated 5 times`,
		},
	} {
		c.model.Users = append(people("a", "b"), c.model.Users...)
		same(t, name, lines(importer.Convert(c.model, "Imported", now).Report), c.want)
	}
}

func slicesRepeat(s importer.Step, n int) (steps []importer.Step) {
	for range n {
		steps = append(steps, s)
	}
	return steps
}

// The wait of a step that is left out goes to the one before it, so that the
// steps after it are not early by more than the limit demands.
func TestAStepThatIsLeftOutKeepsItsTime(t *testing.T) {
	t.Parallel()
	steps := importer.Convert(importer.Model{Users: people("a"), Policies: []importer.Policy{{ID: "p1", Name: "Default", Steps: []importer.Step{
		step(5, to(importer.ToUser, "a")), {Problem: "it calls a webhook", Wait: 7}, step(1, to(importer.ToUser, "a")),
	}}}}, "Imported", now).Change.Configuration.Policies[0].Steps
	same(t, "the waits", fmt.Sprint(len(steps), steps[0].WaitMinutes, steps[1].WaitMinutes), "2 12 1")
}

// The time of the run decides only what is over. Otherwise a second import
// would find something to change.
func TestTheTimeOfTheRunChangesNothing(t *testing.T) {
	t.Parallel()
	model := importer.Model{Users: people("a", "b"), Schedules: []importer.Schedule{{
		ID: "s1", Name: "Primary", TimeZone: "UTC", Additive: true, Layers: []importer.Layer{always("l1", "a", "b"), always("l2", "b")},
	}}}
	first, later := importer.Convert(model, "Imported", now), importer.Convert(model, "Imported", now.Add(1000*time.Hour))
	same(t, "the request of a later run", later.Change, first.Change)
}
