// SPDX-License-Identifier: Apache-2.0

package httpapi_test

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/sonphfs/excubitorhq/internal/apiclient"
	"github.com/sonphfs/excubitorhq/internal/app/ingest"
	"github.com/sonphfs/excubitorhq/internal/store"
)

const defaultIntegration = "00000000-0000-4000-8000-000000000002"

// Requirement B5 (default route per integration).
func TestIntegrationFromCreationToDeletion(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ann := f.client(t, "ann")
	ctx := t.Context()
	team := create(t, ann, "Payments", nil).JSON201
	service := must(ann.CreateServiceWithResponse(ctx, nil, apiclient.ServiceCreate{TeamId: team.Id, Name: "Checkout"})).JSON201
	policy, other := createPolicy(t, ann, team.Id, "Day"), createPolicy(t, ann, team.Id, "Night")
	add := func(name string, service uuid.UUID, source string) *apiclient.CreateIntegrationResponse {
		return must(ann.CreateIntegrationWithResponse(ctx, nil, apiclient.IntegrationCreate{ServiceId: service, EscalationPolicyId: policy, Name: name, SourceType: source}))
	}
	created := add("Prometheus EU", service.Id, "alertmanager")
	if created.JSON201 == nil {
		t.Fatalf("create: %d %s", created.StatusCode(), created.Body)
	}
	v := *created.JSON201
	same(t, "created", v, apiclient.Integration{Id: v.Id, ServiceId: &service.Id, EscalationPolicyId: &policy, Name: "Prometheus EU", SourceType: "alertmanager", CreatedAt: at, UpdatedAt: at})
	same(t, "location", created.HTTPResponse.Header.Get("Location"), "/v1/integrations/"+v.Id.String())
	same(t, "get", must(ann.GetIntegrationWithResponse(ctx, v.Id)).JSON200, &v)
	wantCode(t, "taken name", add("Prometheus EU", service.Id, "generic").ApplicationproblemJSON409, "name_taken")
	wantCode(t, "unknown service", add("Other", uuid.New(), "generic").ApplicationproblemJSON422, "invalid_field")
	wantCode(t, "unknown source type", add("Other", service.Id, "nagios").ApplicationproblemJSON422, "invalid_field")
	wantCode(t, "delete a service with an integration", must(ann.DeleteServiceWithResponse(ctx, service.Id)).ApplicationproblemJSON409, "in_use")

	f.clock.Advance(time.Hour)
	v.Name, v.UpdatedAt = "Prometheus", at.Add(time.Hour)
	same(t, "rename", must(ann.UpdateIntegrationWithResponse(ctx, v.Id, nil, apiclient.IntegrationUpdate{Name: ptr("Prometheus")})).JSON200, &v)
	update := func(expression string) *apiclient.UpdateIntegrationResponse {
		return must(ann.UpdateIntegrationWithResponse(ctx, v.Id, nil, apiclient.IntegrationUpdate{MappingExpression: &expression}))
	}
	v.MappingExpression = ptr("Alert{title: payload.name}")
	same(t, "a mapping", update(*v.MappingExpression).JSON200, &v)
	refused := update("Alert{\n  title: name}").ApplicationproblemJSON422
	wantCode(t, "a mapping with a mistake", refused, "invalid_field")
	if errs := *refused.Errors; errs[0].Pointer != "/mapping_expression" || !strings.HasPrefix(errs[0].Detail, "line 2, column 10: undeclared reference to 'name'") {
		t.Errorf("errors %+v", errs)
	}
	wantCode(t, "a mapping that is too long", update(`Alert{title: "`+strings.Repeat("x", 10000)+`"}`).ApplicationproblemJSON422, "invalid_field")
	wantCode(t, "a mistake in a new integration", must(ann.CreateIntegrationWithResponse(ctx, nil, apiclient.IntegrationCreate{
		ServiceId: service.Id, EscalationPolicyId: policy, Name: "Other", SourceType: "generic", MappingExpression: ptr("1"),
	})).ApplicationproblemJSON422, "invalid_field")
	same(t, "the mapping is still there", must(ann.GetIntegrationWithResponse(ctx, v.Id)).JSON200, &v)
	v.MappingExpression = nil
	same(t, "no mapping", update("").JSON200, &v)

	// Every integration has a route, and it cannot lose it.
	wantCode(t, "delete the policy", must(ann.DeleteEscalationPolicyWithResponse(ctx, policy)).ApplicationproblemJSON409, "in_use")
	route := func(policy uuid.UUID) *apiclient.UpdateIntegrationResponse {
		return must(ann.UpdateIntegrationWithResponse(ctx, v.Id, nil, apiclient.IntegrationUpdate{EscalationPolicyId: &policy}))
	}
	v.EscalationPolicyId = &other
	same(t, "another policy", route(other).JSON200, &v)
	same(t, "a policy that does not exist", pointers(route(uuid.New()).ApplicationproblemJSON422), "/escalation_policy_id")
	missing := must(ann.CreateIntegrationWithBodyWithResponse(ctx, nil, "application/json",
		strings.NewReader(`{"service_id": "`+service.Id.String()+`", "name": "Other", "source_type": "generic"}`)))
	same(t, "no policy", pointers(missing.ApplicationproblemJSON422), "/escalation_policy_id")
	eve := f.client(t, "eve")
	evesPolicy := createPolicy(t, eve, create(t, eve, "Core", nil).JSON201.Id, "P")
	same(t, "a policy of another organization", pointers(route(evesPolicy).ApplicationproblemJSON422), "/escalation_policy_id")
	page := must(ann.ListIntegrationsWithResponse(ctx, nil)).JSON200
	same(t, "names", []string{page.Items[0].Name, page.Items[1].Name}, []string{"Default", "Prometheus"})

	same(t, "delete", must(ann.DeleteIntegrationWithResponse(ctx, v.Id)).StatusCode(), 204)
	wantCode(t, "delete it again", must(ann.DeleteIntegrationWithResponse(ctx, v.Id)).ApplicationproblemJSON404, "not_found")
	wantCode(t, "get it", must(ann.GetIntegrationWithResponse(ctx, v.Id)).ApplicationproblemJSON404, "not_found")
	wantCode(t, "update it", must(ann.UpdateIntegrationWithResponse(ctx, v.Id, nil, apiclient.IntegrationUpdate{Name: ptr("x")})).ApplicationproblemJSON404, "not_found")
	wantCode(t, "a token for it", must(ann.CreateIntegrationTokenWithResponse(ctx, v.Id, apiclient.IntegrationTokenCreate{})).ApplicationproblemJSON404, "not_found")
	same(t, "the list", len(must(ann.ListIntegrationsWithResponse(ctx, nil)).JSON200.Items), 1)
	same(t, "the name is free", add("Prometheus", service.Id, "generic").StatusCode(), 201)
	wantCode(t, "delete the default one", must(ann.DeleteIntegrationWithResponse(ctx, uuid.MustParse(defaultIntegration))).ApplicationproblemJSON409, "in_use")
}

func TestRoutesOfAnIntegration(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ann, ctx := f.client(t, "ann"), t.Context()
	team := create(t, ann, "Payments", nil).JSON201
	service := must(ann.CreateServiceWithResponse(ctx, nil, apiclient.ServiceCreate{TeamId: team.Id, Name: "Checkout"})).JSON201
	policy, night := createPolicy(t, ann, team.Id, "Day"), createPolicy(t, ann, team.Id, "Night")
	routes := []apiclient.Route{{Condition: `severity == "critical"`, EscalationPolicyId: night}, {Condition: `labels.env == "prod"`, EscalationPolicyId: policy}}
	add := func(name string, routes []apiclient.Route) *apiclient.CreateIntegrationResponse {
		return must(ann.CreateIntegrationWithResponse(ctx, nil, apiclient.IntegrationCreate{
			ServiceId: service.Id, EscalationPolicyId: policy, Name: name, SourceType: "generic", Routes: &routes,
		}))
	}
	v := add("Prometheus", routes).JSON201
	same(t, "created", v.Routes, &routes)
	same(t, "get", must(ann.GetIntegrationWithResponse(ctx, v.Id)).JSON200, v)
	same(t, "in the list", must(ann.ListIntegrationsWithResponse(ctx, nil)).JSON200.Items[1].Routes, &routes)

	update := func(body apiclient.IntegrationUpdate) *apiclient.UpdateIntegrationResponse {
		return must(ann.UpdateIntegrationWithResponse(ctx, v.Id, nil, body))
	}
	same(t, "a new name keeps them", update(apiclient.IntegrationUpdate{Name: ptr("Prom")}).JSON200.Routes, &routes)
	wantCode(t, "delete a policy of a route", must(ann.DeleteEscalationPolicyWithResponse(ctx, night)).ApplicationproblemJSON409, "in_use")
	reversed := []apiclient.Route{routes[1], routes[0]}
	same(t, "another order", update(apiclient.IntegrationUpdate{Routes: &reversed}).JSON200.Routes, &reversed)

	mistakes := []apiclient.Route{routes[0], {Condition: "severity", EscalationPolicyId: policy}, {EscalationPolicyId: policy}, {Condition: strings.Repeat("x", 2001), EscalationPolicyId: policy}}
	want := "/routes/1/condition /routes/2/condition /routes/3/condition"
	same(t, "conditions with mistakes", pointers(update(apiclient.IntegrationUpdate{Routes: &mistakes}).ApplicationproblemJSON422), want)
	same(t, "the same in a new one", pointers(add("Other", mistakes).ApplicationproblemJSON422), want)
	unknown := []apiclient.Route{routes[0], {Condition: "true", EscalationPolicyId: uuid.New()}}
	same(t, "an unknown policy", pointers(update(apiclient.IntegrationUpdate{Routes: &unknown}).ApplicationproblemJSON422), "/routes/1/escalation_policy_id")
	many := slices.Repeat(routes[:1], 51)
	same(t, "too many", pointers(update(apiclient.IntegrationUpdate{Routes: &many}).ApplicationproblemJSON422), "/routes")
	same(t, "nothing has changed", must(ann.GetIntegrationWithResponse(ctx, v.Id)).JSON200.Routes, &reversed)

	same(t, "remove", update(apiclient.IntegrationUpdate{Routes: &[]apiclient.Route{}}).JSON200.Routes == nil, true)
	same(t, "the policy is free", must(ann.DeleteEscalationPolicyWithResponse(ctx, night)).StatusCode(), 204)
}

func TestTryAMapping(t *testing.T) {
	t.Parallel()
	ann := newFixture(t).client(t, "ann")
	try := func(expression, payload string) *apiclient.TestMappingResponse {
		return must(ann.TestMappingWithResponse(t.Context(), apiclient.MappingTest{MappingExpression: expression, Payload: payload}))
	}
	same(t, "an alert", try(`Alert{title: payload.name, severity: "info", labels: {"id": string(payload.id)}, fingerprint: "f"}`, `{"name":"x","id":1234567890123456789}`).JSON200,
		&apiclient.MappingTestResult{Alert: &apiclient.NormalizedAlert{
			Title: "x", Severity: "info", Status: "firing", Labels: map[string]any{"id": "1234567890123456789"}, Fingerprint: "f",
		}})
	same(t, "a payload without the field", try(`Alert{title: payload.name}`, `{}`).JSON200, &apiclient.MappingTestResult{Error: ptr("no such key: name")})
	wantCode(t, "a mistake", try(`Alert{`, `{}`).ApplicationproblemJSON422, "invalid_field")
	wantCode(t, "no expression", try(``, `{}`).ApplicationproblemJSON422, "invalid_field")
}

// A token made by the API works at the ingest endpoint for as long as it
// should (EXC-153, AC-A1-08).
//
// AC-N16-05.
func TestReplaceATokenWithoutLosingAlerts(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ann, other := f.client(t, "ann"), f.client(t, "eve")
	ctx := t.Context()
	if err := f.exec("SELECT alert_event_create_partition($1)", at); err != nil {
		t.Fatal(err)
	}
	events := ingest.NewBatcher(f.store)
	go events.Run(ctx)
	server := httptest.NewServer(&ingest.Handler{Tokens: f.store, Events: events, Clock: f.clock, Logger: slog.New(slog.NewTextHandler(f.log, &slog.HandlerOptions{Level: slog.LevelDebug})), MaxBody: 1000})
	defer server.Close()
	send := func(token string) int {
		t.Helper()
		r := must(http.NewRequestWithContext(ctx, http.MethodPost, server.URL+ingest.Path+"grafana/"+token, strings.NewReader(`{"title":"x"}`)))
		answer, err := http.DefaultClient.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		defer answer.Body.Close()
		_, _ = io.Copy(io.Discard, answer.Body)
		return answer.StatusCode
	}
	team := create(t, ann, "Payments", nil).JSON201
	service := must(ann.CreateServiceWithResponse(ctx, nil, apiclient.ServiceCreate{TeamId: team.Id, Name: "Checkout"})).JSON201
	id := must(ann.CreateIntegrationWithResponse(ctx, nil, apiclient.IntegrationCreate{ServiceId: service.Id, EscalationPolicyId: createPolicy(t, ann, team.Id, "P"), Name: "Grafana", SourceType: "grafana"})).JSON201.Id
	add := func(minutes *int32) apiclient.NewIntegrationToken {
		t.Helper()
		answer := must(ann.CreateIntegrationTokenWithResponse(ctx, id, apiclient.IntegrationTokenCreate{ReplaceOthersAfterMinutes: minutes}))
		if answer.JSON201 == nil {
			t.Fatalf("create a token: %d %s", answer.StatusCode(), answer.Body)
		}
		return *answer.JSON201
	}

	first := add(nil)
	if !strings.HasPrefix(first.Token, "exc_int_") || !strings.HasPrefix(first.Token, first.Prefix) || first.Prefix == first.Token {
		t.Errorf("token %q with the prefix %q", first.Token, first.Prefix)
	}
	second := add(nil)
	same(t, "both work", []int{send(first.Token), send(second.Token)}, []int{202, 202})
	third := add(ptr(int32(60)))
	f.clock.Advance(time.Hour - time.Second)
	same(t, "all work during the overlap", []int{send(first.Token), send(second.Token), send(third.Token)}, []int{202, 202, 202})
	f.clock.Advance(time.Second)
	same(t, "only the new one works after it", []int{send(first.Token), send(second.Token), send(third.Token)}, []int{401, 401, 202})

	fourth := add(ptr(int32(10)))
	fifth := add(ptr(int32(10080)))
	ends := map[uuid.UUID]*time.Time{}
	params := apiclient.ListIntegrationTokensParams{Limit: ptr(int32(2))}
	for {
		page := must(ann.ListIntegrationTokensWithResponse(ctx, id, &params))
		if strings.Contains(string(page.Body), strings.TrimPrefix(third.Token, third.Prefix)) {
			t.Error("the list shows a token")
		}
		for _, item := range page.JSON200.Items {
			ends[item.Id] = item.ExpiresAt
		}
		if params.Cursor = page.JSON200.NextCursor; params.Cursor == nil {
			break
		}
	}
	now := at.Add(time.Hour)
	same(t, "a longer overlap does not prolong a token", ends, map[uuid.UUID]*time.Time{
		first.Id: &now, second.Id: &now, third.Id: ptr(now.Add(10 * time.Minute)), fourth.Id: ptr(now.Add(7 * 24 * time.Hour)), fifth.Id: nil,
	})

	wantCode(t, "another organization revokes", must(other.DeleteIntegrationTokenWithResponse(ctx, id, fifth.Id)).ApplicationproblemJSON404, "not_found")
	wantCode(t, "another organization creates", must(other.CreateIntegrationTokenWithResponse(ctx, id, apiclient.IntegrationTokenCreate{})).ApplicationproblemJSON404, "not_found")
	wantCode(t, "another organization lists", must(other.ListIntegrationTokensWithResponse(ctx, id, nil)).ApplicationproblemJSON404, "not_found")
	same(t, "revoke", must(ann.DeleteIntegrationTokenWithResponse(ctx, id, fifth.Id)).StatusCode(), 204)
	same(t, "a revoked token", send(fifth.Token), 401)
	wantCode(t, "revoke it again", must(ann.DeleteIntegrationTokenWithResponse(ctx, id, fifth.Id)).ApplicationproblemJSON404, "not_found")
	for _, minutes := range []int32{-1, 10081} {
		wantCode(t, "overlap", must(ann.CreateIntegrationTokenWithResponse(ctx, id, apiclient.IntegrationTokenCreate{ReplaceOthersAfterMinutes: &minutes})).ApplicationproblemJSON422, "invalid_field")
	}
	last := add(ptr(int32(0)))
	same(t, "replaced at once", []int{send(fourth.Token), send(last.Token)}, []int{401, 202})

	same(t, "delete the integration", must(ann.DeleteIntegrationWithResponse(ctx, id)).StatusCode(), 204)
	same(t, "its token", send(last.Token), 401)
	// first and second sent 2 alerts each, third 3 and last 1. None is lost
	// with the integration.
	count := 0
	for {
		n, err := f.store.ProcessInbox(ctx, store.Default.OrganizationID, now, 100, func(store.Event) store.Decision {
			return store.Decision{Voice: store.Voice{Channel: "telegram", Recipient: "42"}, Message: "x"}
		})
		if err != nil {
			t.Fatal(err)
		}
		if n == 0 {
			break
		}
		count += n
	}
	same(t, "alerts that the engine finds", count, 7)
	if strings.Contains(f.log.String(), "exc_int_") {
		t.Errorf("the log shows a token: %s", f.log.String())
	}
}

func TestTheTokenOfTheServerSettingsStays(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ann := f.client(t, "ann")
	ctx, id := t.Context(), uuid.MustParse(defaultIntegration)
	const raw = "a-made-up-token-of-32-characters"
	if err := f.store.SetDefaultToken(ctx, raw, at); err != nil {
		t.Fatal(err)
	}
	created := must(ann.CreateIntegrationTokenWithResponse(ctx, id, apiclient.IntegrationTokenCreate{ReplaceOthersAfterMinutes: ptr(int32(0))}))
	same(t, "a second token", created.StatusCode(), 201)
	if _, err := f.store.IntegrationOfToken(ctx, raw, at); err != nil {
		t.Errorf("the token of the settings after a replacement: %v", err)
	}
	for _, item := range must(ann.ListIntegrationTokensWithResponse(ctx, id, nil)).JSON200.Items {
		if item.Prefix == "environment" {
			wantCode(t, "revoke it", must(ann.DeleteIntegrationTokenWithResponse(ctx, id, item.Id)).ApplicationproblemJSON409, "in_use")
			return
		}
	}
	t.Error("the token of the settings is not in the list")
}
