// SPDX-License-Identifier: Apache-2.0

package httpapi_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/sonphfs/excubitorhq/internal/apiclient"
)

// Monday is the first day of the clock of the fixture, at 10:00 in Berlin.
const previewed = `
version: 1
users:
  - {email: ann@example.com, name: Ann, role: admin, time_zone: UTC}
  - {email: bob@example.com, name: Bob, role: user, time_zone: UTC}
  - {email: cid@example.com, name: Cid, role: user, time_zone: UTC}
  - {email: dan@example.com, name: Dan, role: user, time_zone: UTC}
chat_channels:
  - {provider: telegram, chat_id: "-100", title: Core alerts}
teams:
  - name: Core
    shared_chat_channel: Core alerts
    members: [{user: ann@example.com, role: manager}, {user: bob@example.com, role: member}, {user: dan@example.com, role: member}]
    working_hours: {time_zone: Europe/Berlin, time_windows: [{weekdays: [monday, tuesday, wednesday, thursday, friday], start_time: "09:00", end_time: "17:00"}]}
schedules:
  - name: Primary
    team: Core
    time_zone: Europe/Berlin
    rotation: {type: daily, handover_time: "08:00", start_date: "2027-01-04", participants: [ann@example.com, bob@example.com]}
    upper_layers:
      - type: weekly
        handover_time: "00:00"
        handover_weekday: monday
        start_date: "2027-01-04"
        participants: [cid@example.com]
        time_windows: [{weekdays: [saturday, sunday], start_time: "00:00", end_time: "00:00"}]
  - name: Lunch
    team: Core
    time_zone: Europe/Berlin
    rotation: {type: daily, handover_time: "00:00", start_date: "2027-01-04", participants: [cid@example.com], time_windows: [{start_time: "12:00", end_time: "13:00"}]}
escalation_policies:
  - name: Default
    team: Core
    steps: [{wait_minutes: 5, target: {schedule: Primary}}, {wait_minutes: 5, target: {user: cid@example.com}}]
  - name: Lunch
    team: Core
    steps: [{wait_minutes: 5, target: {schedule: Lunch}}, {wait_minutes: 5, target: {user: bob@example.com}}]
  - name: Everybody
    team: Core
    steps: [{wait_minutes: 5, target: {team: Core}}]
  - name: Chat
    team: Core
    steps: [{wait_minutes: 5, target: {chat_channel: Core alerts}}]
  - name: Unreachable
    team: Core
    steps: [{wait_minutes: 5, target: {user: dan@example.com}}]
services:
  - {name: Checkout, team: Core}
integrations:
  - name: Script
    service: Checkout
    escalation_policy: Default
    source_type: generic
    routes:
      - {condition: 'labels.team == "lunch"', escalation_policy: Lunch}
      - {condition: 'severity == "critical" && !working_hours', escalation_policy: Everybody}
      - {condition: 'int(labels.size) > 9', escalation_policy: Chat}
      - {condition: 'title.startsWith("dan")', escalation_policy: Unreachable}
  - {name: Alertmanager, service: Checkout, escalation_policy: Default, source_type: alertmanager}
`

// The acceptance criterion of EXC-302: the right policy and the right people
// for 20 samples.
func TestPreviewOfTwentyAlerts(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ann, ctx := f.client(t, "ann"), t.Context()
	apply(t, ann, previewed, false)
	names := map[uuid.UUID]string{}
	for _, u := range must(ann.ListUsersWithResponse(ctx, nil)).JSON200.Items {
		names[u.Id] = u.Name
		if u.Name == "Dan" || !strings.Contains("Ann Bob Cid", u.Name) {
			continue
		}
		account := uuid.New()
		for _, sql := range []string{
			`INSERT INTO chat_identity (organization_id, id, user_id, provider, external_user_id, linked_at) VALUES ($1, $2, $3, 'telegram', $2::uuid::text, $4)`,
			`INSERT INTO contact_method (organization_id, id, user_id, type, chat_identity_id, verified_at, created_at) VALUES ($1, $2, $3, 'telegram', $2, $4, $4)`,
		} {
			if err := f.exec(sql, callers["ann"].OrganizationID, account, u.Id, at); err != nil {
				t.Fatal(err)
			}
		}
	}
	policies := map[uuid.UUID]string{}
	for _, p := range must(ann.ListEscalationPoliciesWithResponse(ctx, nil)).JSON200.Items {
		policies[p.Id] = p.Name
	}
	integrations := map[string]uuid.UUID{}
	for _, v := range must(ann.ListIntegrationsWithResponse(ctx, nil)).JSON200.Items {
		integrations[v.Name] = v.Id
	}
	people := func(ids []uuid.UUID) string {
		var all []string
		for _, id := range ids {
			all = append(all, names[id])
		}
		return strings.Join(all, "+")
	}
	// describe puts an answer into words: the route, the policy, the hold,
	// the step with whom it pages, and what is incomplete.
	describe := func(p apiclient.AlertPreview) string {
		words := []string{string(p.Outcome)}
		if p.Route != nil {
			words = append(words, fmt.Sprintf("route %d", *p.Route))
		}
		if p.EscalationPolicyId != nil {
			words = append(words, policies[*p.EscalationPolicyId])
		}
		if p.HeldUntil != nil {
			words = append(words, "at "+p.HeldUntil.Format("Mon 15:04"))
		}
		if p.Step != nil {
			words = append(words, fmt.Sprintf("step %d", *p.Step), people(p.UserIds))
		}
		if p.ChatChannelId != nil {
			words = append(words, "chat")
		}
		for _, s := range p.IncompleteSteps {
			words = append(words, fmt.Sprintf("without step %d %s", s.Step, people(s.UserIds)))
		}
		for _, r := range p.FailedRoutes {
			if !r.MissingLabel {
				words = append(words, fmt.Sprintf("route %d failed", r.Route))
			}
		}
		return strings.Join(strings.Fields(strings.Join(words, " ")), " ")
	}
	day := func(day, hour int) time.Time { return time.Date(2027, 1, day, hour, 0, 0, 0, time.UTC) } // Berlin is an hour ahead
	const critical, warning, info = `{"title": "x"}`, `{"title": "x", "severity": "warning"}`, `{"title": "x", "severity": "info"}`
	for i, tt := range []struct {
		at      time.Time
		payload string
		want    string
	}{
		{day(4, 10), critical, "pages Default step 1 Ann"},
		{day(5, 10), critical, "pages Default step 1 Bob"},
		{day(5, 6), warning, "pages Default step 1 Ann"},  // before the handover
		{day(5, 7), warning, "pages Default step 1 Bob"},  // at the handover
		{day(9, 10), warning, "pages Default step 1 Cid"}, // the layer of the weekend
		{day(4, 16), critical, "pages route 2 Everybody step 1 Ann+Bob without step 1 Dan"},
		{day(9, 10), critical, "pages route 2 Everybody step 1 Ann+Bob without step 1 Dan"},
		{day(4, 10), info, "pages Default step 1 Ann"},
		{day(4, 16), info, "pages Default at Tue 08:00 step 1 Bob"},
		{day(8, 16), info, "pages Default at Mon 08:00 step 1 Bob"}, // after the weekend, day 7 of the rotation
		{day(4, 11), `{"title": "x", "labels": {"team": "lunch"}}`, "pages route 1 Lunch step 1 Cid"},
		{day(4, 12), `{"title": "x", "labels": {"team": "lunch"}}`, "pages route 1 Lunch step 2 Bob without step 1"},
		{day(4, 16), `{"title": "x", "labels": {"team": "lunch"}}`, "pages route 1 Lunch step 2 Bob without step 1"},
		{day(4, 10), `{"title": "x", "labels": {"size": "10"}}`, "pages route 3 Chat step 1 chat"},
		{day(4, 10), `{"title": "x", "labels": {"size": "9"}}`, "pages Default step 1 Ann"},
		{day(4, 10), `{"title": "x", "labels": {"size": "big"}}`, "pages Default step 1 Ann route 3 failed"},
		{day(4, 10), `{"title": "dan is out"}`, "reaches_nobody route 4 Unreachable without step 1 Dan"},
		{day(4, 10), `{"title": "x", "status": "resolved"}`, "resolves"},
		{day(4, 10), `{"titel": "x"}`, "unreadable"},
		{day(4, 16), `{"title": "x", "severity": "info", "labels": {"team": "lunch"}}`, "pages route 1 Lunch at Tue 08:00 step 2 Bob without step 1"},
	} {
		answer := must(ann.PreviewAlertWithResponse(ctx, integrations["Script"], apiclient.AlertPreviewRequest{Payload: tt.payload, At: &tt.at}))
		if answer.JSON200 == nil {
			t.Fatalf("sample %d: %d %s", i+1, answer.StatusCode(), answer.Body)
		}
		if got := describe(*answer.JSON200); got != tt.want {
			t.Errorf("sample %d, %s at %v: %s, want %s", i+1, tt.payload, tt.at, got, tt.want)
		}
	}

	ask := func(id uuid.UUID, body apiclient.AlertPreviewRequest) *apiclient.PreviewAlertResponse {
		return must(ann.PreviewAlertWithResponse(ctx, id, body))
	}
	before := f.dump()
	now := ask(integrations["Alertmanager"], apiclient.AlertPreviewRequest{Payload: `{"status": "firing", "groupKey": "g", "groupLabels": {}, "commonAnnotations": {}, "commonLabels": {"alertname": "Disk"}, "alerts": [{"status": "firing", "labels": {"alertname": "Disk"}, "annotations": {}}]}`}).JSON200
	if now == nil || now.Alert == nil {
		t.Fatalf("an alert of Alertmanager: %+v", now)
	}
	same(t, "an alert of Alertmanager now", []any{now.At.Equal(at), describe(*now), now.Alert.Severity}, []any{true, "pages Default step 1 Ann", apiclient.NormalizedAlertSeverity("critical")})
	unreadable := ask(integrations["Script"], apiclient.AlertPreviewRequest{Payload: "x"}).JSON200
	same(t, "the reason is there", unreadable.Error != nil && unreadable.Alert == nil, true)
	same(t, "a preview changes nothing", f.dump(), before)

	for _, wrong := range []time.Time{at.Add(-time.Second), at.Add(90*24*time.Hour + time.Second)} {
		same(t, "another time", pointers(ask(integrations["Script"], apiclient.AlertPreviewRequest{Payload: critical, At: &wrong}).ApplicationproblemJSON422), "/at")
	}
	wantCode(t, "an unknown integration", ask(uuid.New(), apiclient.AlertPreviewRequest{Payload: critical}).ApplicationproblemJSON404, "not_found")
	wantCode(t, "of another organization", must(f.client(t, "eve").PreviewAlertWithResponse(ctx, integrations["Script"], apiclient.AlertPreviewRequest{Payload: critical})).ApplicationproblemJSON404, "not_found")

	// The integration of the server has no policy of its own.
	server := ask(uuid.MustParse(defaultIntegration), apiclient.AlertPreviewRequest{Payload: critical}).JSON200
	same(t, "without a policy", describe(*server), "reaches_nobody")
}
