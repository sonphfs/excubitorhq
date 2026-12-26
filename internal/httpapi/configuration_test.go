// SPDX-License-Identifier: Apache-2.0

package httpapi_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"go.yaml.in/yaml/v3"

	"github.com/sonphfs/excubitorhq/internal/apiclient"
	"github.com/sonphfs/excubitorhq/internal/store"
)

const configuration = `
version: 1
users:
  - {email: ann@example.com, name: Ann, role: admin, time_zone: UTC}
  - {email: Bob@example.com, name: Bob, role: user, time_zone: Europe/Berlin}
  - {email: cid@example.com, name: Cid, role: user, time_zone: UTC}
chat_channels:
  - {provider: telegram, chat_id: "-100", title: Core alerts}
teams:
  - name: Core
    shared_chat_channel: Core alerts
    members: [{user: ann@example.com, role: manager}, {user: bob@example.com, role: member}]
schedules:
  - name: Primary
    team: Core
    time_zone: Europe/Berlin
    rotation:
      {type: weekly, handover_time: "09:00", handover_weekday: monday, start_date: "2027-01-04", participants: [bob@example.com, ann@example.com]}
escalation_policies:
  - name: Default
    team: Core
    repeat_count: 2
    steps:
      - {wait_minutes: 5, target: {schedule: Primary}}
      - {wait_minutes: 10, target: {user: cid@example.com}}
      - {wait_minutes: 15, target: {team: Core}}
      - {wait_minutes: 20, target: {chat_channel: Core alerts}}
services:
  - {name: Checkout, team: Core, tier: tier-1, runbook_url: https://example.com/checkout}
integrations:
  - {name: Prometheus, service: Checkout, escalation_policy: Default, source_type: alertmanager}
  - {name: Script, service: Checkout, escalation_policy: Default, source_type: generic, mapping_expression: 'Alert{title: payload.name}'}
`

// changed returns the configuration with some texts replaced: old, new, and
// so on.
func changed(t *testing.T, pairs ...string) string {
	t.Helper()
	text := configuration
	for i := 0; i < len(pairs); i += 2 {
		if !strings.Contains(text, pairs[i]) {
			t.Fatalf("the configuration has no %q", pairs[i])
		}
		text = strings.Replace(text, pairs[i], pairs[i+1], 1)
	}
	return text
}

func send(t *testing.T, c *apiclient.ClientWithResponses, text string, preview bool) *apiclient.ApplyConfigurationResponse {
	t.Helper()
	var body any
	if err := yaml.Unmarshal([]byte(text), &body); err != nil {
		t.Fatal(err)
	}
	request := must(json.Marshal(map[string]any{"configuration": body, "preview": preview}))
	return must(c.ApplyConfigurationWithBodyWithResponse(t.Context(), "application/json", bytes.NewReader(request)))
}

// apply sends a configuration that must be accepted.
func apply(t *testing.T, c *apiclient.ClientWithResponses, text string, preview bool) apiclient.ConfigurationResult {
	t.Helper()
	answer := send(t, c, text, preview)
	if answer.JSON200 == nil {
		t.Fatalf("status %d: %s", answer.StatusCode(), answer.Body)
	}
	return *answer.JSON200
}

// actions puts what was done into words. It leaves out what was not changed.
func actions(r apiclient.ConfigurationResult) []string {
	words := []string{}
	for _, o := range r.Objects {
		if o.Action == "unchanged" {
			continue
		}
		words = append(words, fmt.Sprintf("%s %s %s", o.Action, o.Type, o.Name))
		for _, c := range o.Changes {
			words = append(words, fmt.Sprintf("  %s: %s -> %s", c.Field, c.Before, c.After))
		}
	}
	return words
}

func TestApplyAConfigurationTwice(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ann, eve := f.client(t, "ann"), f.client(t, "eve")
	everything := []string{
		"created user ann@example.com", "created user bob@example.com", "created user cid@example.com", "created chat_channel Core alerts", "created team Core",
		"created schedule Primary (Core)", "created escalation_policy Default", "created service Checkout", "created integration Prometheus", "created integration Script",
	}
	empty := f.dump()
	preview := apply(t, ann, configuration, true)
	same(t, "a preview", actions(preview), everything)
	same(t, "tokens of a preview", preview.Tokens, []apiclient.ConfigurationToken{})
	same(t, "the database after a preview", f.dump(), empty)

	first := apply(t, ann, configuration, false)
	same(t, "the first time", actions(first), everything)
	same(t, "the warnings of a preview", preview.Warnings, first.Warnings)
	ctx := t.Context()
	policy := must(ann.ListEscalationPoliciesWithResponse(ctx, nil)).JSON200.Items[0]
	same(t, "the policy", []any{policy.RepeatCount, policy.AckTimeoutMinutes, len(policy.Steps)}, []any{int32(2), int32(30), 4})
	sources := must(ann.ListIntegrationsWithResponse(ctx, nil)).JSON200.Items
	same(t, "integrations", len(sources), 3)
	same(t, "tokens", len(first.Tokens), 2)
	for i, token := range first.Tokens {
		same(t, "the integration of a token", []string{token.Integration, token.SourceType}, []string{sources[i+1].Name, sources[i+1].SourceType})
		if got, err := f.store.IntegrationOfToken(ctx, token.Token, at); err != nil || got.ID != token.IntegrationId.String() {
			t.Errorf("the token of %s belongs to %v, %v", token.Integration, got, err)
		}
	}

	f.clock.Advance(time.Hour)
	before := f.dump()
	second := apply(t, ann, configuration, false)
	same(t, "the second time", actions(second), []string{})
	same(t, "objects of the second time", len(second.Objects), 10)
	same(t, "tokens of the second time", len(second.Tokens), 0)
	same(t, "the database after the second time", f.dump(), before)

	same(t, "another organization", len(actions(apply(t, eve, configuration, false))), 10)
}

func TestApplyAChangedConfiguration(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ann := f.client(t, "ann")
	apply(t, ann, configuration, false)
	for _, change := range []struct {
		name  string
		pairs []string
		want  []string
	}{
		{"one value", []string{"wait_minutes: 10", "wait_minutes: 12"}, []string{
			"updated escalation_policy Default",
			"  steps: schedule Primary (Core), wait 5 min; user cid@example.com, wait 10 min; team Core, wait 15 min; chat channel Core alerts, wait 20 min -> " +
				"schedule Primary (Core), wait 5 min; user cid@example.com, wait 12 min; team Core, wait 15 min; chat channel Core alerts, wait 20 min",
		}},
		{"optional values left out", []string{", tier: tier-1, runbook_url: https://example.com/checkout", "", "    repeat_count: 2\n", "", "    shared_chat_channel: Core alerts\n", "", ", mapping_expression: 'Alert{title: payload.name}'", ""}, []string{
			"updated team Core", "  shared_chat_channel: Core alerts -> ",
			"updated escalation_policy Default", "  repeat_count: 2 -> 0",
			"updated service Checkout", "  tier: tier-1 -> ", "  runbook_url: https://example.com/checkout -> ",
			"updated integration Script", "  mapping_expression: Alert{title: payload.name} -> ",
		}},
		{"members", []string{"{user: bob@example.com, role: member}", "{user: CID@example.com, role: member}", "ann@example.com, role: manager", "ann@example.com, role: member"}, []string{
			"updated team Core", "  members: ann@example.com (manager), bob@example.com (member) -> ann@example.com (member), cid@example.com (member)",
		}},
		{"routes", []string{"{name: Prometheus, service: Checkout, escalation_policy: Default, source_type: alertmanager}", `name: Prometheus
    service: Checkout
    escalation_policy: Default
    source_type: alertmanager
    routes:
      - {condition: 'severity == "info"', escalation_policy: Default}
      - {condition: "working_hours", escalation_policy: Default}`}, []string{
			"updated integration Prometheus", `  routes:  -> severity == "info" to Default; working_hours to Default`,
		}},
		{"working hours", []string{"    shared_chat_channel: Core alerts\n", `    shared_chat_channel: Core alerts
    working_hours: {time_zone: Europe/Berlin, time_windows: [{weekdays: [monday, friday], start_time: "09:00", end_time: "17:00"}]}
`}, []string{
			"updated team Core", "  working_hours:  -> monday friday 09:00-17:00 Europe/Berlin",
		}},
		{"a rotation", []string{`type: weekly, handover_time: "09:00", handover_weekday: monday`, `type: daily, handover_time: "10:30"`, "[bob@example.com, ann@example.com]", "[cid@example.com]"}, []string{
			"updated schedule Primary (Core)", "  rotation.type: weekly -> daily", "  rotation.handover_time: 09:00 -> 10:30", "  rotation.handover_weekday: monday -> ",
			"  rotation.participants: bob@example.com, ann@example.com -> cid@example.com",
		}},
		{"layers and windows", []string{"[bob@example.com, ann@example.com]}", `[bob@example.com, ann@example.com], interval: 2, time_windows: [{weekdays: [saturday, sunday], start_time: "09:00", end_time: "17:00"}, {start_time: "20:00", end_time: "08:00"}]}
    upper_layers:
      - {type: daily, handover_time: "10:30", start_date: "2027-01-05", participants: [cid@example.com]}
      - {type: weekly, handover_time: "00:00", handover_weekday: monday, start_date: "2027-01-04", participants: [ann@example.com, CID@example.com], time_windows: [{start_time: "12:00", end_time: "13:00"}]}`}, []string{
			"updated schedule Primary (Core)", "  rotation.interval: 1 -> 2", "  rotation.time_windows:  -> saturday sunday 09:00-17:00, 20:00-08:00",
			"  upper_layers:  -> type daily; interval 1; handover_time 10:30; start_date 2027-01-05; participants cid@example.com | " +
				"type weekly; interval 1; handover_time 00:00; handover_weekday monday; start_date 2027-01-04; time_windows 12:00-13:00; participants ann@example.com, cid@example.com",
		}},
		{"a title, which others use", []string{"title: Core alerts", "title: Alerts", "shared_chat_channel: Core alerts", "shared_chat_channel: Alerts", "chat_channel: Core alerts}", "chat_channel: Alerts}"}, []string{
			"updated chat_channel Alerts", "  title: Core alerts -> Alerts",
		}},
		{"a person", []string{"name: Bob, role: user, time_zone: Europe/Berlin", "name: Rob, role: admin, time_zone: UTC"}, []string{
			"updated user bob@example.com", "  name: Bob -> Rob", "  role: user -> admin", "  time_zone: Europe/Berlin -> UTC",
		}},
		{"a new name", []string{"name: Checkout", "name: Shop", "service: Checkout", "service: Shop"}, []string{
			"created service Shop", "updated integration Prometheus", "  service: Checkout -> Shop", "kept service Checkout",
		}},
	} {
		t.Run(change.name, func(t *testing.T) {
			text, before := changed(t, change.pairs...), f.dump()
			same(t, "a preview", actions(apply(t, ann, text, true)), change.want)
			same(t, "the database after a preview", f.dump(), before)
			same(t, "the change", actions(apply(t, ann, text, false)), change.want)
			same(t, "the second time", slices.DeleteFunc(actions(apply(t, ann, text, false)), func(s string) bool { return strings.HasPrefix(s, "kept ") }), []string{})
			apply(t, ann, configuration, false)
		})
	}
}

// What was made through other operations is taken over, or left alone.
func TestApplyNextToOtherObjects(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ann := f.client(t, "ann")
	ctx := t.Context()
	core, other := create(t, ann, "Core", nil).JSON201, create(t, ann, "Other", nil).JSON201
	createPolicy(t, ann, other.Id, "Night")
	dan := must(ann.CreateUserWithResponse(ctx, nil, apiclient.UserCreate{Email: "dan@example.com", Name: "Dan", Role: "admin", TimeZone: "UTC"})).JSON201
	must(ann.PutTeamMemberWithResponse(ctx, core.Id, dan.Id, apiclient.TeamMemberPut{Role: "member"}))

	got := actions(apply(t, ann, configuration, false))
	same(t, "the team", got[4:7], []string{
		"updated team Core", "  shared_chat_channel:  -> Core alerts", "  members: dan@example.com (member) -> ann@example.com (manager), bob@example.com (member)",
	})
	same(t, "the others", got[len(got)-3:], []string{"kept user dan@example.com", "kept team Other", "kept escalation_policy Night"})

	small := func(rest string) string { return "version: 1\n" + rest }
	same(t, "an empty configuration", len(actions(apply(t, ann, small(""), false))), 13)
	apply(t, ann, small(`services: [{name: Search, team: Other}]
integrations: [{name: Default, service: Search, escalation_policy: Night, source_type: generic}]`), false)
	source := must(ann.GetIntegrationWithResponse(ctx, must(ann.ListIntegrationsWithResponse(ctx, nil)).JSON200.Items[0].Id)).JSON200
	if source.Name != "Default" || source.EscalationPolicyId == nil {
		t.Errorf("the default integration is %+v", source)
	}

	// A second schedule with the name: that of the own team is meant.
	schedule := func(team string) string {
		return `schedules: [{name: Primary, team: ` + team + `, time_zone: UTC, rotation: {type: daily, handover_time: "09:00", start_date: "2027-01-04", participants: [dan@example.com]}}]`
	}
	policy := func(name, team string) string {
		return "\nescalation_policies: [{name: " + name + ", team: " + team + ", steps: [{wait_minutes: 1, target: {schedule: Primary}}]}]"
	}
	apply(t, ann, small(schedule("Other")+policy("Day", "Other")), false)
	moved := apply(t, ann, small(policy("Day", "Core")), true)
	same(t, "a policy that changes its team", actions(moved)[:3], []string{
		"updated escalation_policy Day", "  team: Other -> Core", "  steps: schedule Primary (Other), wait 1 min -> schedule Primary (Core), wait 1 min",
	})
	answer := send(t, ann, small("teams: [{name: Third, members: []}]"+policy("Third", "Third")), false)
	same(t, "a schedule that two other teams have", pointers(answer.ApplicationproblemJSON422), "/configuration/escalation_policies/0/steps/0/target/schedule")
	answer = send(t, ann, small(`chat_channels: [{provider: telegram, chat_id: "7", title: Core alerts}]
teams: [{name: Third, members: [], shared_chat_channel: Core alerts}]`), false)
	same(t, "a title that two chats have", pointers(answer.ApplicationproblemJSON422), "/configuration/teams/0/shared_chat_channel")
	answer = send(t, ann, small(`users: [{email: dan@example.com, name: Dan, role: user, time_zone: UTC}, {email: ann@example.com, name: Ann, role: user, time_zone: UTC}]`), false)
	same(t, "nobody is an admin", pointers(answer.ApplicationproblemJSON422), "/configuration/users")
}

func TestAConfigurationWithMistakes(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ann := f.client(t, "ann")
	apply(t, ann, `{version: 1, teams: [{name: Core, members: []}], services: [{name: Checkout, team: Core}], escalation_policies: [{name: Default, team: Core, steps: [{wait_minutes: 1, target: {team: Core}}]}],
		integrations: [{name: Prometheus, service: Checkout, escalation_policy: Default, source_type: alertmanager}]}`, false)
	before := f.dump()
	for _, mistake := range []struct{ old, new, pointers string }{
		{"version: 1", "version: 2", "version"},
		{"email: ann@example.com", "email: ann", "users/0/email teams/0/members/0/user schedules/0/rotation/participants/1"},
		{"name: Ann", "name: ' '", "users/0/name"},
		{"role: admin", "role: root", "users/0/role"},
		{"time_zone: UTC", "time_zone: Mars", "users/0/time_zone"},
		{"email: cid@example.com", "email: BOB@example.com", "users/2/email escalation_policies/0/steps/1/target/user"},
		{"provider: telegram", "provider: fax", "chat_channels/0/provider"},
		{"provider: telegram", "provider: slack", "chat_channels/0/chat_id"},
		{`"-100"`, "core", "chat_channels/0/chat_id"},
		{"title: Core alerts", "title: ''", "chat_channels/0/title teams/0/shared_chat_channel escalation_policies/0/steps/3/target/chat_channel"},
		{"    members: [{user: ann@example.com, role: manager}, {user: bob@example.com, role: member}]\n", "", "teams/0/members"},
		{"    shared_chat_channel: Core alerts\n", "    working_hours: {time_zone: Mars, time_windows: []}\n", "teams/0/working_hours/time_zone teams/0/working_hours/time_windows"},
		{"role: manager", "role: boss", "teams/0/members/0/role"},
		{"{user: bob@example.com, role: member}", "{user: Ann@example.com, role: member}", "teams/0/members/1/user"},
		{"weekly", "daily", "schedules/0/rotation/handover_weekday"},
		{`"09:00"`, "9am", "schedules/0/rotation/handover_time"},
		{"2027-01-04", "2027-01-05", "schedules/0/rotation/start_date"},
		{"[bob@example.com, ann@example.com]", "[]", "schedules/0/rotation/participants"},
		{"[bob@example.com, ann@example.com]", "[bob@example.com, dan@example.com]", "schedules/0/rotation/participants/1"},
		{"team: Core\n    time_zone", "team: Care\n    time_zone", "schedules/0/team"},
		{"repeat_count: 2", "repeat_count: 6", "escalation_policies/0/repeat_count"},
		{"repeat_count: 2", "ack_timeout_minutes: 1", "escalation_policies/0/ack_timeout_minutes"},
		{"wait_minutes: 5", "wait_minutes: 90", "escalation_policies/0/steps/0/wait_minutes"},
		{"{schedule: Primary}", "{}", "escalation_policies/0/steps/0/target"},
		{"{schedule: Primary}", "{schedule: Primary, team: Core}", "escalation_policies/0/steps/0/target"},
		{"{schedule: Primary}", "{schedule: Secondary}", "escalation_policies/0/steps/0/target/schedule"},
		{"{schedule: Primary}", "{chat_channel: Primary}", "escalation_policies/0/steps/0/target/chat_channel"},
		{"tier: tier-1", "tier: " + strings.Repeat("x", 21), "services/0/tier"},
		{"https://", "http://", "services/0/runbook_url"},
		{"name: Checkout, team: Core", "name: Checkout, team: Care", "services/0/team"},
		{"service: Checkout", "service: Search", "integrations/0/service"},
		{"escalation_policy: Default", "escalation_policy: Night", "integrations/0/escalation_policy"},
		{"source_type: generic", "source_type: nagios", "integrations/1/source_type"},
		{"source_type: alertmanager", "source_type: grafana", "integrations/0/source_type"},
		{"payload.name", "name", "integrations/1/mapping_expression"},
		{"source_type: alertmanager", "source_type: alertmanager, routes: [{condition: severity, escalation_policy: Default}, {condition: 'true', escalation_policy: Night}]", "integrations/0/routes/0/condition integrations/0/routes/1/escalation_policy"},
		{"name: Script", "name: Prometheus", "integrations/1/source_type integrations/1/name"},
	} {
		names := strings.Fields(mistake.pointers)
		slices.Sort(names)
		want := "/configuration/" + strings.Join(names, " /configuration/")
		answer := send(t, ann, changed(t, mistake.old, mistake.new), false)
		if answer.ApplicationproblemJSON422 == nil {
			t.Errorf("%s: status %d: %s", mistake.new, answer.StatusCode(), answer.Body)
			continue
		}
		same(t, mistake.new, pointers(answer.ApplicationproblemJSON422), want)
	}
	same(t, "the database after all of them", f.dump(), before)
}

// The database fails at the last thing to write. Everything before it has to
// go as well.
func TestAConfigurationThatFailsHalfway(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ann := f.client(t, "ann")
	before := f.dump()
	for _, failure := range []struct {
		class  string
		status int
	}{{"disk_full", 503}, {"unique_violation", 409}, {"foreign_key_violation", 409}} {
		if err := f.exec(`CREATE OR REPLACE FUNCTION fail() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN
			IF (SELECT count(*) FROM integration WHERE organization_id = NEW.organization_id) = 3 THEN RAISE EXCEPTION USING ERRCODE = '` + failure.class + `'; END IF;
			RETURN NEW; END $$`); err != nil {
			t.Fatal(err)
		}
		if err := f.exec("CREATE OR REPLACE TRIGGER fail BEFORE INSERT ON integration_token FOR EACH ROW EXECUTE FUNCTION fail()"); err != nil {
			t.Fatal(err)
		}
		same(t, failure.class, send(t, ann, configuration, false).StatusCode(), failure.status)
		same(t, "the database after "+failure.class, f.dump(), before)
	}
	if err := f.exec("DROP TRIGGER fail ON integration_token"); err != nil {
		t.Fatal(err)
	}
	same(t, "the next time", len(actions(apply(t, ann, configuration, false))), 10)
}

func TestTheSameConfigurationAtTheSameTime(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ann := f.client(t, "ann")
	counts := make([]int, 4)
	var running sync.WaitGroup
	for i := range counts {
		running.Go(func() {
			if answer := send(t, ann, configuration, false); answer.JSON200 != nil {
				counts[i] = 1 + len(actions(*answer.JSON200))
			}
		})
	}
	running.Wait()
	slices.Sort(counts)
	same(t, "one of them does everything", counts, []int{1, 1, 1, 11})
}

func TestAConfigurationWarnsAboutPeopleWithoutAPagingChannel(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ann := f.client(t, "ann")
	warnings := func(text string) []string {
		t.Helper()
		words := []string{}
		for _, w := range apply(t, ann, text, false).Warnings {
			name, rest, _ := strings.Cut(w.Detail, " ")
			if w.Code != "no_paging_channel" || !strings.Contains(rest, "has no verified paging channel. Email does not count.") {
				t.Errorf("warning %+v", w)
			}
			words = append(words, name+" "+strings.TrimPrefix(w.Pointer, "/configuration/"))
		}
		return words
	}
	same(t, "everybody, each once", warnings(configuration), []string{
		"Bob schedules/0/rotation/participants/0", "Ann schedules/0/rotation/participants/1", "Cid escalation_policies/0/steps/1/target/user",
	})
	users := must(ann.ListUsersWithResponse(t.Context(), nil)).JSON200.Items
	must(ann.CreateContactMethodWithResponse(t.Context(), users[0].Id, nil, apiclient.ContactMethodCreate{Type: "email", Address: "ann@example.com"}))
	for _, user := range users[1:] {
		if err := f.exec(`WITH i AS (
				INSERT INTO chat_identity (organization_id, id, user_id, provider, external_user_id, linked_at)
				VALUES ($1, gen_random_uuid(), $2, 'telegram', $3, $4) RETURNING *)
			INSERT INTO contact_method (organization_id, id, user_id, type, chat_identity_id, verified_at, created_at)
			SELECT organization_id, id, user_id, provider, id, linked_at, linked_at FROM i`, store.Default.OrganizationID, user.Id, user.Email, at); err != nil {
			t.Fatal(err)
		}
	}
	same(t, "email does not count", warnings(configuration), []string{"Ann schedules/0/rotation/participants/1"})
	same(t, "a member of a team that is paged", warnings(changed(t, "[bob@example.com, ann@example.com]", "[bob@example.com]")), []string{
		"Ann escalation_policies/0/steps/2/target/team",
	})
}
