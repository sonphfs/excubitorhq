// SPDX-License-Identifier: Apache-2.0

package grafanaoncall_test

import (
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/sonphfs/excubitorhq/internal/importer"
	"github.com/sonphfs/excubitorhq/internal/importer/grafanaoncall"
)

func read(t *testing.T, path string) string {
	t.Helper()
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(content)
}

func same(t *testing.T, name, got, want string) {
	t.Helper()
	if got, want = strings.TrimSpace(got), strings.TrimSpace(want); got != want {
		t.Errorf("%s:\n%s\nwant\n%s", name, got, want)
	}
}

func report(r importer.Report) string {
	var words []string
	for _, l := range r.Changed {
		words = append(words, "~ "+l.String())
	}
	for _, l := range r.Skipped {
		words = append(words, "- "+l.String())
	}
	return strings.Join(words, "\n")
}

// document returns a file with two people, a team, a chain, an integration
// and a schedule with a daily rotation. Change can replace parts of it.
func document(t *testing.T, change func(d map[string]any)) string {
	t.Helper()
	var d map[string]any
	if err := json.Unmarshal([]byte(`{
		"format": "excubitor-grafana-oncall/1", "captured_at": "2027-01-04T12:00:00Z",
		"users": [
			{"id": "U1", "email": "one@example.com", "username": "one", "timezone": "UTC", "teams": ["T1"]},
			{"id": "U2", "email": "two@example.com", "username": "two", "timezone": "UTC", "teams": ["T1"]}],
		"teams": [{"id": "T1", "name": "Core"}],
		"schedules": [{"id": "S1", "name": "Primary", "type": "web", "team_id": "T1", "time_zone": "UTC", "shifts": ["O1"]}],
		"on_call_shifts": [{"id": "O1", "type": "rolling_users", "level": 1, "start": "2027-01-01T09:00:00", "rotation_start": "2027-01-01T09:00:00",
			"duration": 86400, "frequency": "daily", "interval": 1, "rolling_users": [["U1"], ["U2"]], "start_rotation_from_user_index": 0}],
		"escalation_chains": [{"id": "C1", "name": "Default", "team_id": "T1"}, {"id": "C2", "name": "Night", "team_id": "T1"}],
		"escalation_policies": [
			{"id": "E1", "escalation_chain_id": "C1", "position": 0, "type": "notify_on_call_from_schedule", "notify_on_call_from_schedule": "S1"},
			{"id": "E2", "escalation_chain_id": "C2", "position": 0, "type": "notify_persons", "persons_to_notify": ["U1"]}],
		"integrations": [{"id": "I1", "name": "Alerts", "type": "alertmanager", "team_id": "T1", "link": "https://oncall.example.com/x/",
			"default_route": {"escalation_chain_id": "C1"}, "templates": {}}],
		"routes": [], "webhooks": [], "personal_notification_rules": [], "shift_swaps": [], "user_groups": [], "final_shifts": {}, "failed": []
	}`), &d); err != nil {
		t.Fatal(err)
	}
	if change != nil {
		change(d)
	}
	content, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	return string(content)
}

func imports(t *testing.T, content string) importer.Result {
	t.Helper()
	model, mistakes := grafanaoncall.Model([]byte(content))
	if len(mistakes) > 0 {
		t.Fatalf("mistakes: %v", mistakes)
	}
	return importer.Convert(model, "Imported", model.CapturedAt)
}

func object(d map[string]any, list string, n int) map[string]any {
	return d[list].([]any)[n].(map[string]any)
}

func TestADocumentWithoutSurprises(t *testing.T) {
	t.Parallel()
	r := imports(t, document(t, nil))
	same(t, "the report", report(r.Report), "")
	v := r.Change.Configuration
	same(t, "the objects", fmt.Sprintf("users %d, teams %d, schedules %d, policies %d, integrations %d", len(v.Users), len(v.Teams), len(v.Schedules), len(v.Policies), len(v.Integrations)),
		"users 2, teams 1, schedules 1, policies 2, integrations 1")
}

func TestSteps(t *testing.T) {
	t.Parallel()
	step := func(kind string, more map[string]any) map[string]any {
		s := map[string]any{"id": "", "escalation_chain_id": "C1", "position": 0, "type": kind}
		for key, value := range more {
			s[key] = value
		}
		return s
	}
	page := step("notify_persons", map[string]any{"persons_to_notify": []string{"U1"}})
	wait := func(seconds int) map[string]any { return step("wait", map[string]any{"duration": seconds}) }
	for name, c := range map[string]struct {
		steps        []map[string]any
		want, report string
	}{
		"waits are added and rounded up": {
			[]map[string]any{page, wait(60), wait(90), step("notify_team_members", map[string]any{"team_to_notify": "T1"})},
			"x0: user one@example.com 3, team Core 5,", "",
		},
		"a wait at the start, and a repeat": {
			[]map[string]any{wait(300), page, wait(600), step("repeat_escalation", nil)},
			"x5: user one@example.com 10,", `~ escalation_policy "Default" (C1): the first step waited 5 minutes and now pages at once`,
		},
		"steps that are not possible": {
			[]map[string]any{page, step("notify_if_time_from_to", nil), step("trigger_webhook", nil), step("notify_persons", map[string]any{"persons_to_notify": []string{}})},
			"x0: user one@example.com 6,",
			`~ escalation_policy "Default" (C1): step 1 waited 0 minutes and now waits 1
- escalation_step "step 2" (in C1): there are no conditions between steps here (notify_if_time_from_to), so the steps after it always run
- escalation_step "step 3" (in C1): a step here cannot do trigger_webhook
- escalation_step "step 4" (in C1): it pages nobody in the source`,
		},
		"an important step": {
			[]map[string]any{step("notify_persons", map[string]any{"persons_to_notify": []string{"U2"}, "important": true})},
			"x0: user two@example.com 5,", `~ escalation_policy "Default" (C1): it has steps that notify as important. People have one way of being paged here`,
		},
	} {
		r := imports(t, document(t, func(d map[string]any) {
			steps := []any{object(d, "escalation_policies", 1)}
			for i, s := range c.steps {
				own := map[string]any{}
				for key, value := range s {
					own[key] = value
				}
				own["id"], own["position"] = fmt.Sprintf("X%d", i), i
				steps = append(steps, own)
			}
			slices.Reverse(steps) // the position decides
			d["escalation_policies"] = steps
		}))
		p := r.Change.Configuration.Policies[0]
		words := []string{fmt.Sprintf("x%d:", p.RepeatCount)}
		for _, s := range p.Steps {
			for kind, name := range s.Target {
				words = append(words, fmt.Sprintf("%s %s %d,", kind, name, s.WaitMinutes))
			}
		}
		same(t, name, strings.Join(words, " "), c.want)
		same(t, "the report of "+name, report(r.Report), c.report)
	}
}

func TestRoutes(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct{ kind, condition, want string }{
		"one label":         {"jinja2", `{{ payload.commonLabels.team == "data" }}`, `labels["team"] == "data"`},
		"two labels":        {"jinja2", `{{ payload.commonLabels["app.kubernetes.io/name"] == 'db' and payload.commonLabels.env == "prod" }}`, `labels["app.kubernetes.io/name"] == "db" && labels["env"] == "prod"`},
		"an and in a text":  {"jinja2", `{{ payload.commonLabels.team == "you and me" }}`, ""},
		"an or":             {"jinja2", `{{ payload.commonLabels.a == "1" or payload.commonLabels.b == "2" }}`, ""},
		"a filter":          {"jinja2", `{{ payload.commonLabels.team | lower == "data" }}`, ""},
		"not equal":         {"jinja2", `{{ payload.commonLabels.team != "data" }}`, ""},
		"labels of a group": {"jinja2", `{{ payload.groupLabels.team == "data" }}`, ""},
		"another field":     {"jinja2", `{{ payload.status == "firing" }}`, ""},
		"an escape":         {"jinja2", `{{ payload.commonLabels.team == "da\"ta" }}`, ""},
		"a regex":           {"regex", `{{ payload.commonLabels.team == "data" }}`, ""},
	} {
		r := imports(t, document(t, func(d map[string]any) {
			d["routes"] = []any{
				map[string]any{"id": "R2", "integration_id": "I1", "position": 1, "is_the_last_route": true, "escalation_chain_id": "C1"},
				map[string]any{"id": "R1", "integration_id": "I1", "position": 0, "is_the_last_route": false, "escalation_chain_id": "C2", "routing_type": c.kind, "routing_regex": c.condition},
			}
		}))
		got, want := "", ""
		for _, route := range r.Change.Configuration.Integrations[0].Routes {
			got += route.Condition + " to " + route.EscalationPolicy
		}
		if c.want != "" {
			want = c.want + " to Night"
		}
		same(t, name, got, want)
		skipped := report(r.Report)
		if c.want != "" {
			same(t, "the report of "+name, skipped, "")
			continue
		}
		for _, part := range []string{"route (R1 in I1)", fmt.Sprintf("%q", c.condition), `"Night"`} {
			if !strings.Contains(skipped, part) {
				t.Errorf("the report of %s does not have %s:\n%s", name, part, skipped)
			}
		}
	}
	// A type without a preset has no labels that a condition could compare.
	r := imports(t, document(t, func(d map[string]any) {
		object(d, "integrations", 0)["type"] = "webhook"
		d["routes"] = []any{map[string]any{"id": "R1", "integration_id": "I1", "position": 0, "is_the_last_route": false, "escalation_chain_id": "C2", "routing_type": "jinja2", "routing_regex": `{{ payload.commonLabels.team == "data" }}`}}
	}))
	if got := report(r.Report); len(r.Change.Configuration.Integrations[0].Routes) > 0 || strings.Count(got, "\n") != 1 {
		t.Errorf("a route of an unknown type:\n%s", got)
	}
}

func TestSwapsAndSingleEvents(t *testing.T) {
	t.Parallel()
	swap := func(change func(map[string]any)) func(map[string]any) {
		return func(d map[string]any) {
			w := map[string]any{
				"id": "W1", "schedule": "S1", "status": "taken", "swap_start": "2027-01-05T10:00:00Z", "swap_end": "2027-01-08T00:00:00Z", "beneficiary": "U1", "benefactor": "U2",
				"shifts": []any{map[string]any{"start": "2027-01-05T09:00:00Z", "end": "2027-01-06T09:00:00Z", "priority_level": 1}},
			}
			change(w)
			d["shift_swaps"] = []any{w}
		}
	}
	event := func(kind string, level int, users ...string) func(map[string]any) {
		return func(d map[string]any) {
			d["on_call_shifts"] = append(d["on_call_shifts"].([]any), map[string]any{"id": "O2", "type": kind, "level": level, "start": "2027-01-06T10:00:00", "duration": 7200, "users": users})
			object(d, "schedules", 0)["shifts"] = []string{"O1", "O2"}
		}
	}
	const at = "2027-01-06T10:00:00Z two@example.com 2027-01-06T12:00:00Z"
	for name, c := range map[string]struct {
		change       func(map[string]any)
		want, report string
	}{
		"a swap that is taken":    {swap(func(map[string]any) {}), "2027-01-05T10:00:00Z two@example.com 2027-01-06T09:00:00Z", ""},
		"a swap that nobody took": {swap(func(w map[string]any) { w["benefactor"] = nil }), "", "- shift_swap (W1 in S1): nobody has taken it"},
		"an override":             {event("override", 0, "U2"), at, ""},
		"a higher event":          {event("single_event", 2, "U2"), at, ""},
		"an event with others":    {event("single_event", 1, "U2"), "", "it is a single event at the level of a rotation or below it, and an override replaces everybody. It is from 2027-01-06T10:00:00Z to 2027-01-06T12:00:00Z"},
		"two people":              {event("override", 0, "U1", "U2"), "", "it puts 2 people on call at once, and an override has one. It is from 2027-01-06T10:00:00Z to 2027-01-06T12:00:00Z"},
	} {
		r := imports(t, document(t, c.change))
		got := ""
		for _, o := range r.Change.Overrides {
			got += o.Start.UTC().Format("2006-01-02T15:04:05Z") + " " + o.User + " " + o.End.UTC().Format("2006-01-02T15:04:05Z")
		}
		same(t, name, got, c.want)
		if text := report(r.Report); (text == "") != (c.report == "") || !strings.Contains(text, c.report) {
			t.Errorf("the report of %s:\n%s\nwant\n%s", name, text, c.report)
		}
	}
}

// EXC-345: a damaged file gives an error that names the place.
func TestDocumentsThatAreRefused(t *testing.T) {
	t.Parallel()
	good := document(t, nil)
	for name, c := range map[string]struct {
		change func(d map[string]any)
		want   string
	}{
		"another format":      {func(d map[string]any) { d["format"] = "excubitor-grafana-oncall/2" }, "/format: must be excubitor-grafana-oncall/1"},
		"no time":             {func(d map[string]any) { d["captured_at"] = "yesterday" }, "/captured_at: must be a time like 2027-03-14T09:30:00Z"},
		"a wrong type":        {func(d map[string]any) { object(d, "on_call_shifts", 0)["duration"] = "1 day" }, "/on_call_shifts/0/duration: must be a whole number"},
		"a wrong start":       {func(d map[string]any) { object(d, "on_call_shifts", 0)["start"] = "2027-02-31T09:00:00" }, "/on_call_shifts/0/start: must be a time like 2027-03-14T09:30:00"},
		"a kind of shift":     {func(d map[string]any) { object(d, "on_call_shifts", 0)["type"] = "x" }, "/on_call_shifts/0/type: must be one of: single_event, recurrent_event, rolling_users, override"},
		"a kind of schedule":  {func(d map[string]any) { object(d, "schedules", 0)["type"] = "x" }, "/schedules/0/type: must be one of: web, calendar, ical"},
		"a missing shift":     {func(d map[string]any) { d["on_call_shifts"] = []any{} }, "/schedules/0/shifts: names the shift O1, which is not in the file"},
		"an identifier twice": {func(d map[string]any) { object(d, "users", 1)["id"] = "U1" }, "/users/1/id: is the identifier of another one in this list"},
	} {
		model, mistakes := grafanaoncall.Model([]byte(document(t, c.change)))
		var words []string
		for _, m := range mistakes {
			words = append(words, m.String())
		}
		if !slices.Contains(words, c.want) {
			t.Errorf("%s: %q, want %q", name, words, c.want)
		}
		if len(model.Users) > 0 {
			t.Errorf("%s: there is a model", name)
		}
	}
	for name, content := range map[string]string{"nothing": "", "half of it": good[:len(good)/2], "a list": "[]", "two documents": good + good} {
		if _, mistakes := grafanaoncall.Model([]byte(content)); len(mistakes) != 1 {
			t.Errorf("%s: %v", name, mistakes)
		}
	}
}

func TestWhatTheFileDoesNotHave(t *testing.T) {
	t.Parallel()
	got := report(imports(t, document(t, func(d map[string]any) {
		d["failed"] = []any{map[string]any{"list": "webhooks", "reason": "the API answered 500 Internal Server Error"}}
		object(d, "users", 0)["shoe_size"] = 42
	})).Report)
	for _, want := range []string{`- list "webhooks": the capture could not read it: the API answered 500 Internal Server Error`, `- field "/users/*/shoe_size": this version does not know it`} {
		if !strings.Contains(got, want) {
			t.Errorf("the report is\n%s\nwithout\n%s", got, want)
		}
	}
}

// EXC-345: each object of a file is imported, or named or counted in the
// report. TestThirtyDays shows the same for the shifts of schedules.
func TestNothingIsSkippedSilently(t *testing.T) {
	t.Parallel()
	for _, path := range fixtures(t) {
		content := read(t, path)
		var d map[string]any
		if err := json.Unmarshal([]byte(content), &d); err != nil {
			t.Fatal(err)
		}
		r := imports(t, content)
		v := r.Change.Configuration
		named := map[string]bool{} // identifiers in the report
		skipped := 0               // steps
		for _, l := range slices.Concat(r.Report.Skipped, r.Report.Changed) {
			named[l.ID] = true
			if l.Kind == "escalation_step" {
				skipped++
			}
		}
		has := func(names []string, name string) bool {
			return slices.ContainsFunc(names, func(n string) bool { return n == name || strings.HasPrefix(n, name+" (") })
		}
		var users, teams, schedules, policies, integrations []string
		for _, u := range v.Users {
			users = append(users, u.Email)
		}
		for _, x := range v.Teams {
			teams = append(teams, x.Name)
		}
		for _, x := range v.Schedules {
			schedules = append(schedules, x.Name)
		}
		for _, x := range v.Policies {
			policies = append(policies, x.Name)
		}
		for _, x := range v.Integrations {
			integrations = append(integrations, x.Name)
		}
		for kind, imported := range map[string][]string{"users": users, "teams": teams, "schedules": schedules, "escalation_chains": policies, "integrations": integrations} {
			key := "name"
			if kind == "users" {
				key = "email"
			}
			for _, o := range d[kind].([]any) {
				o := o.(map[string]any)
				if name, _ := o[key].(string); !has(imported, name) && !named[o["id"].(string)] {
					t.Errorf("%s: %s %v is neither imported nor in the report", path, kind, o[key])
				}
			}
		}
		steps, routes := 0, 0
		for _, p := range v.Policies {
			steps += len(p.Steps)
		}
		for _, x := range v.Integrations {
			routes += len(x.Routes)
		}
		for _, o := range d["routes"].([]any) {
			if o := o.(map[string]any); o["is_the_last_route"] != true && !named[o["id"].(string)] {
				routes--
			}
		}
		for _, o := range d["escalation_policies"].([]any) {
			s := o.(map[string]any)
			people, _ := s["persons_to_notify"].([]any)
			parts := 0 // of a schedule in which several people are on call at once
			for _, o := range d["schedules"].([]any) {
				if o := o.(map[string]any); o["id"] == s["notify_on_call_from_schedule"] {
					for _, name := range schedules {
						if has([]string{name}, o["name"].(string)) {
							parts++
						}
					}
				}
			}
			if s["type"] != "wait" && s["type"] != "repeat_escalation" {
				steps -= max(1, len(people), parts)
			}
		}
		if steps+skipped != 0 {
			t.Errorf("%s: the steps that are imported and those in the report are %d more than all", path, steps+skipped)
		}
		if routes != 0 {
			t.Errorf("%s: %d routes more are imported than are missing in the report", path, routes)
		}
		if n := len(d["webhooks"].([]any)); n > 0 && !strings.Contains(report(r.Report), "- webhook") {
			t.Errorf("%s: %d webhooks are not in the report", path, n)
		}
		for _, o := range d["shift_swaps"].([]any) {
			w := o.(map[string]any)
			taken := slices.ContainsFunc(r.Change.Overrides, func(o importer.NewOverride) bool {
				return w["benefactor"] != nil && o.Start.Format("2006-01-02T15:04:05Z") >= w["swap_start"].(string)
			})
			if !taken && !named[w["id"].(string)] {
				t.Errorf("%s: the swap %v is neither imported nor in the report", path, w["id"])
			}
		}
	}
}
