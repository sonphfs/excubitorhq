// SPDX-License-Identifier: Apache-2.0

package load_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/sonphfs/excubitorhq/internal/importer"
	"github.com/sonphfs/excubitorhq/internal/importer/opsgenie/convert"
)

func ptr[T any](v T) *T { return &v }

func who(kind, id string) convert.Participant { return convert.Participant{Type: kind, ID: &id} }

// document returns an account with two people, a team and an escalation
// policy of that team.
func document() convert.Document {
	return convert.Document{
		SchemaVersion: "1.0", ExportedAt: "2027-01-01T00:00:00Z", Source: convert.Source{System: "opsgenie", CapturedAt: "2027-01-01T00:00:00Z"},
		Users: []convert.User{
			{ID: "u1", LoginEmail: "one@example.com", DisplayName: "One", TimeZone: "UTC", Contacts: []convert.Contact{}},
			{ID: "u2", LoginEmail: "two@example.com", DisplayName: "Two", TimeZone: "UTC", Contacts: []convert.Contact{}},
		},
		Teams:              []convert.Team{{ID: "t1", Name: "Core", Members: []convert.TeamMember{{UserID: "u1", Role: "admin"}, {UserID: "u2", Role: "other"}}}},
		Schedules:          []convert.Schedule{},
		EscalationPolicies: []convert.EscalationPolicy{{ID: "e1", Name: "Default", OwnerTeamID: ptr("t1"), Steps: []convert.Step{page(0, 0, who("user", "u1"), "team_all")}}},
		Integrations:       []convert.Integration{},
		Skipped:            []convert.Skipped{},
	}
}

func page(position, delay int, target convert.Participant, selection string) convert.Step {
	return convert.Step{Position: position, DelayMinutes: delay, Condition: "if_not_acknowledged", Target: target, TargetSelection: selection}
}

func imported(t *testing.T, d convert.Document) importer.Result {
	t.Helper()
	content, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	return imports(t, content)
}

func steps(p importer.NewPolicy) string {
	words := []string{fmt.Sprintf("%s x%d:", p.Name, p.RepeatCount)}
	for _, s := range p.Steps {
		for kind, name := range s.Target {
			words = append(words, fmt.Sprintf("%s %s %d,", kind, name, s.WaitMinutes))
		}
	}
	return strings.Join(words, " ")
}

func TestPeople(t *testing.T) {
	t.Parallel()
	d := document()
	d.Users[0].LoginEmail, d.Users[0].Verified = "One@Example.com", ptr(false)
	d.Users[1].Blocked = ptr(true)
	r := imported(t, d)
	same(t, "users", fmt.Sprint(r.Change.Configuration.Users), `[{one@example.com One user UTC}]`)
	same(t, "members", fmt.Sprint(r.Change.Configuration.Teams), `[{Core [{one@example.com manager}]}]`)
	same(t, "the report", report(r.Report), `
~ user "One" (u1): never confirmed the email address there. The account here needs no confirmation
- user "Two" (u2): the account is blocked
- team_member (u2 in t1): this user is not imported`)
}

func TestPolicies(t *testing.T) {
	t.Parallel()
	one, two, team := who("user", "u1"), who("user", "u2"), who("team", "t1")
	for name, c := range map[string]struct {
		steps        []convert.Step
		repeat       *convert.Repeat
		want, report string
	}{
		"delays from the start of the policy, in any order": {
			[]convert.Step{page(2, 30, one, "team_all"), page(0, 0, one, "team_all"), page(1, 10, two, "team_all")},
			nil,
			"Default x0: user one@example.com 10, user two@example.com 20, user one@example.com 5,", "",
		},
		"two steps at the same time": {
			[]convert.Step{page(1, 5, two, "team_all"), page(0, 5, one, "team_all")},
			nil,
			"Default x0: user one@example.com 1, user two@example.com 5,",
			`~ escalation_policy "Default" (e1): the first step waited 5 minutes and now pages at once
~ escalation_policy "Default" (e1): step 1 waited 0 minutes and now waits 1`,
		},
		"a repeat": {
			[]convert.Step{page(0, 0, team, "team_members")},
			&convert.Repeat{WaitMinutes: 15, Count: 3},
			"Default x3: team Core 15,", "",
		},
		"no wait means no repeat": {
			[]convert.Step{page(0, 0, team, "team_all")},
			&convert.Repeat{Count: 3, CloseAlertAfterAll: ptr(true)},
			"Default x0: team Core 5,",
			`~ escalation_policy "Default" (e1): the alert was closed after the last repeat. Here it stays open`,
		},
		"other people of the target": {
			[]convert.Step{page(0, 0, team, "on_call"), page(1, 5, who("schedule", "s1"), "next_on_call"), page(2, 10, who("escalation_policy", "e1"), "on_call")},
			nil,
			"Default x0: team Core 15,",
			`~ escalation_policy "Default" (e1): step 1 paged whom the routing rules of a team said, which are not in the export, and now pages all members
- escalation_step "step 2" (in e1): a step cannot page the next on call person
- escalation_step "step 3" (in e1): a step cannot page the type escalation_policy`,
		},
	} {
		d := document()
		d.EscalationPolicies[0].Steps, d.EscalationPolicies[0].Repeat = c.steps, c.repeat
		r := imported(t, d)
		same(t, name, steps(r.Change.Configuration.Policies[0]), c.want)
		same(t, "the report of "+name, report(r.Report), c.report)
	}
}

func TestIntegrations(t *testing.T) {
	t.Parallel()
	const start = `~ integration "Alerts" (i1): `
	for name, c := range map[string]struct {
		change       func(*convert.Document, *convert.Integration)
		want, report string // of the policy, and all lines
	}{
		"its policy": {
			func(_ *convert.Document, v *convert.Integration) {
				v.Responders = []convert.Participant{who("escalation_policy", "e1")}
			},
			"Default grafana", "",
		},
		"people": {
			func(_ *convert.Document, v *convert.Integration) {
				v.Responders = []convert.Participant{who("user", "u1"), who("team", "t1")}
			},
			"Alerts grafana Alerts x0: user one@example.com 5, team Core 5,", start + "it has responders and no escalation policy, so it gets one with a step for each of them",
		},
		"the only policy of the team": {
			func(*convert.Document, *convert.Integration) {},
			"Default grafana", start + "it pages by the only escalation policy of its team, because the routing rules of the team are not in the export",
		},
		"a team with two policies": {
			func(d *convert.Document, v *convert.Integration) {
				second := d.EscalationPolicies[0]
				second.ID, second.Name = "e2", "Second"
				d.EscalationPolicies = append(d.EscalationPolicies, second)
				v.Responders = []convert.Participant{who("team", "t1")}
			},
			"Alerts grafana Alerts x0: team Core 5,", start + "it pages all members of its team, because the routing rules of the team are not in the export",
		},
		"nobody": {
			func(_ *convert.Document, v *convert.Integration) { v.OwnerTeamID = nil },
			"", `- integration "Alerts" (i1): it has no responder and no team, so nobody would be paged`,
		},
		"a policy and a person": {
			func(_ *convert.Document, v *convert.Integration) {
				v.Responders = []convert.Participant{who("escalation_policy", "e1"), who("user", "u1")}
			},
			"", `- integration "Alerts" (i1): it has an escalation policy and other responders, and an alert has one policy here`,
		},
		"turned off": {
			func(_ *convert.Document, v *convert.Integration) { v.Enabled = false },
			"", `- integration "Alerts" (i1): it is turned off in the source`,
		},
		"pages nobody": {
			func(_ *convert.Document, v *convert.Integration) { v.SuppressNotifications = ptr(true) },
			"", `- integration "Alerts" (i1): it pages nobody in the source`,
		},
		"another type with rules": {
			func(_ *convert.Document, v *convert.Integration) {
				v.Type, v.HasUnconvertedRules, v.Responders = "Datadog", true, []convert.Participant{who("escalation_policy", "e1")}
			},
			"Default generic", start + "this project does not know the type Datadog. It is now generic and needs a mapping for the format of its alerts\n" +
				start + "its filters and rules are not in the export, so every alert is accepted",
		},
	} {
		d := document()
		v := convert.Integration{ID: "i1", Name: "Alerts", Type: "Grafana", Enabled: true, OwnerTeamID: ptr("t1")}
		c.change(&d, &v)
		d.Integrations = []convert.Integration{v}
		r := imported(t, d)
		got := ""
		for _, n := range r.Change.Configuration.Integrations {
			got = n.EscalationPolicy + " " + n.SourceType
			for _, p := range r.Change.Configuration.Policies {
				if p.Name == n.EscalationPolicy && p.Name != "Default" {
					got += " " + steps(p)
				}
			}
		}
		same(t, name, got, c.want)
		same(t, "the report of "+name, report(r.Report), c.report)
	}
}

func TestSchedules(t *testing.T) {
	t.Parallel()
	layer := func(id string, position int, unit string, length int, people ...string) convert.Layer {
		l := convert.Layer{ID: id, Position: position, StartsAt: "2026-06-01T07:00:00Z", Rotation: convert.Rotation{Unit: unit, Length: length}, Restrictions: []convert.Restriction{}}
		for _, id := range people {
			l.Participants = append(l.Participants, who("user", id))
		}
		return l
	}
	late := layer("l1", 0, "daily", 1, "u1")
	late.StartsAt = "2026-06-01T07:00:30.5Z"
	windowed := layer("l1", 0, "weekly", 1, "u1")
	windowed.Restrictions = []convert.Restriction{{StartWeekday: "friday", StartTime: "18:00", EndWeekday: "sunday", EndTime: "08:00"}, {StartTime: "22:00", EndTime: "23:30"}}
	for name, c := range map[string]struct {
		combination  string
		layers       []convert.Layer
		want, report string // the layers from the lowest one
	}{
		"local time": {"union", []convert.Layer{layer("l1", 0, "weekly", 2, "u1", "u2")}, "weekly 2 09:00 monday 2026-06-01 one,two", ""},
		"the higher position wins": {
			"priority",
			[]convert.Layer{layer("l2", 1, "daily", 1, "u2"), layer("l1", 0, "daily", 1, "u1")},
			"daily 1 09:00 2026-06-01 one | daily 1 09:00 2026-06-01 two", "",
		},
		"windows": {"union", []convert.Layer{windowed}, "weekly 1 09:00 monday 2026-06-01 one [friday] 18:00-00:00 [saturday] 00:00-00:00 [sunday] 00:00-08:00 [] 22:00-23:30", ""},
		"seconds": {
			"union",
			[]convert.Layer{late},
			"daily 1 09:00 2026-06-01 one",
			`~ schedule_layer (l1): its turns changed some seconds after the minute and now change at the minute`,
		},
		"hours": {
			"union",
			[]convert.Layer{layer("l1", 0, "hourly", 12, "u1", "u2")},
			"daily 1 09:00 2026-06-01 one [] 09:00-21:00 | daily 1 21:00 2026-06-01 two [] 21:00-09:00",
			`~ schedule_layer (l1): its turns of hours change at the same local times all year`,
		},
		"hours that do not divide a day": {
			"union",
			[]convert.Layer{layer("l1", 0, "hourly", 5, "u1")},
			"",
			`- schedule_layer (l1 in s1): turns of 5 hours do not divide a day
- schedule "Primary" (s1): it has no rotation that can be imported`,
		},
	} {
		d := document()
		d.Schedules = []convert.Schedule{{ID: "s1", Name: "Primary", TimeZone: "Europe/Berlin", Enabled: true, LayerCombination: c.combination, Layers: c.layers, Overrides: []convert.Override{}}}
		r := imported(t, d)
		var words []string
		for _, s := range r.Change.Configuration.Schedules {
			for _, l := range append([]importer.Rotation{s.Rotation}, s.UpperLayers...) {
				word := fmt.Sprintf("%s %d %s %s %s %s", l.Type, l.Interval, l.HandoverTime, l.HandoverWeekday, l.StartDate, strings.ReplaceAll(strings.Join(l.Participants, ","), "@example.com", ""))
				for _, w := range l.TimeWindows {
					word += fmt.Sprintf(" %v %s-%s", w.Weekdays, w.StartTime, w.EndTime)
				}
				words = append(words, strings.ReplaceAll(word, "  ", " "))
			}
		}
		same(t, name, strings.Join(words, " | "), c.want)
		same(t, "the report of "+name, report(r.Report), c.report)
	}

	d := document()
	d.Schedules = []convert.Schedule{{ID: "s1", Name: "Primary", TimeZone: "UTC", LayerCombination: "union", Layers: []convert.Layer{layer("l1", 0, "daily", 1, "u1")}, Overrides: []convert.Override{}}}
	same(t, "a schedule that is turned off", report(imported(t, d).Report), `- schedule "Primary" (s1): it is turned off in the source`)
}
