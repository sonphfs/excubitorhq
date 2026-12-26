// SPDX-License-Identifier: Apache-2.0

package httpapi_test

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/sonphfs/excubitorhq/internal/apiclient"
	"github.com/sonphfs/excubitorhq/internal/auth"
	"github.com/sonphfs/excubitorhq/internal/clock"
	"github.com/sonphfs/excubitorhq/internal/httpapi"
	"github.com/sonphfs/excubitorhq/internal/platform/db/dbtest"
	"github.com/sonphfs/excubitorhq/internal/store"
)

const otherOrganization = "00000000-0000-4000-8000-00000000000b"

// callers maps a token to the caller it stands for.
var callers = map[string]httpapi.Caller{
	"ann": {OrganizationID: store.Default.OrganizationID, UserID: "00000000-0000-4000-8000-0000000000a1", Role: auth.Admin},
	"bob": {OrganizationID: store.Default.OrganizationID, UserID: "00000000-0000-4000-8000-0000000000a2", Role: auth.Admin},
	"eve": {OrganizationID: otherOrganization, UserID: "00000000-0000-4000-8000-0000000000e1", Role: auth.Admin},
}

type fixture struct {
	url   string
	clock *clock.Fake
	log   *strings.Builder
	audit *strings.Builder        // the copies of the audit records
	seen  map[string]bool         // the IDs of the audit records that audits has returned
	read  func(sql string) string // the one text that a query returns
	store *store.Store
	close func() // closes the connections to the database
	exec  func(sql string, args ...any) error
	dump  func() string            // every row of every table
	serve func(clock.Clock) string // starts another server and returns its URL
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	pool := dbtest.Pool(t)
	s := store.New(pool)
	f := &fixture{store: s, clock: clock.NewFake(at), log: &strings.Builder{}, audit: &strings.Builder{}, seen: map[string]bool{}, close: pool.Close}
	if err := s.EnsureDefault(t.Context(), "generic", at); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(t.Context(), `INSERT INTO organization (id, name, created_at, updated_at) VALUES ($1, 'Other', $2, $2)`, otherOrganization, at); err != nil {
		t.Fatal(err)
	}
	f.exec = func(sql string, args ...any) error {
		_, err := pool.Exec(t.Context(), sql, args...)
		return err
	}
	f.read = func(sql string) (text string) {
		t.Helper()
		if err := pool.QueryRow(t.Context(), sql).Scan(&text); err != nil {
			t.Fatal(err)
		}
		return text
	}
	f.dump = func() string { return dbtest.Dump(t, pool) }
	f.serve = func(c clock.Clock) string {
		server := httptest.NewServer(httpapi.New(httpapi.Config{
			Store: s, Clock: c, Logger: slog.New(slog.NewTextHandler(f.log, nil)), Audit: slog.New(slog.NewJSONHandler(f.audit, nil)),
			Authenticate: func(r *http.Request) (httpapi.Caller, error) {
				return callers[strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")], nil
			},
		}))
		t.Cleanup(server.Close)
		return server.URL + "/v1"
	}
	f.url = f.serve(f.clock)
	return f
}

func (f *fixture) client(t *testing.T, token string) *apiclient.ClientWithResponses {
	t.Helper()
	c, err := apiclient.NewClientWithResponses(f.url, apiclient.WithRequestEditorFn(func(_ context.Context, r *http.Request) error {
		r.Header.Set("Authorization", "Bearer "+token)
		return nil
	}))
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// must returns the answer of a call that reached the server.
func must[T any](answer T, err error) T {
	if err != nil {
		panic(err)
	}
	return answer
}

func create(t *testing.T, c *apiclient.ClientWithResponses, name string, key *string) *apiclient.CreateTeamResponse {
	t.Helper()
	return must(c.CreateTeamWithResponse(t.Context(), &apiclient.CreateTeamParams{IdempotencyKey: key}, apiclient.TeamCreate{Name: name}))
}

func wantCode(t *testing.T, what string, p *apiclient.Problem, code string) {
	t.Helper()
	if p == nil || p.Code == nil || *p.Code != code || p.RequestId == nil {
		t.Errorf("%s: problem %+v, want the code %s and a request_id", what, p, code)
	}
}

func TestTeamFromCreationToDeletion(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ann := f.client(t, "ann")
	ctx := t.Context()

	created := create(t, ann, "Zürich ☕", nil)
	if created.JSON201 == nil {
		t.Fatalf("create: %d %s", created.StatusCode(), created.Body)
	}
	team := *created.JSON201
	if team.Name != "Zürich ☕" || !team.CreatedAt.Equal(at) || !team.UpdatedAt.Equal(at) {
		t.Errorf("created %+v", team)
	}
	if got, want := created.HTTPResponse.Header.Get("Location"), "/v1/teams/"+team.Id.String(); got != want {
		t.Errorf("Location = %q, want %q", got, want)
	}
	if got := must(ann.GetTeamWithResponse(ctx, team.Id)); got.JSON200 == nil || *got.JSON200 != team {
		t.Errorf("get: %s, want %+v", got.Body, team)
	}

	f.clock.Advance(time.Hour)
	same := must(ann.UpdateTeamWithResponse(ctx, team.Id, nil, apiclient.TeamUpdate{}))
	if same.JSON200 == nil || *same.JSON200 != team {
		t.Errorf("an empty update: %d %s, want no change", same.StatusCode(), same.Body)
	}
	renamed := must(ann.UpdateTeamWithResponse(ctx, team.Id, nil, apiclient.TeamUpdate{Name: ptr("Basel")}))
	team.Name, team.UpdatedAt = "Basel", at.Add(time.Hour)
	if renamed.JSON200 == nil || *renamed.JSON200 != team {
		t.Errorf("rename: %d %s, want %+v", renamed.StatusCode(), renamed.Body, team)
	}

	create(t, ann, "Bern", nil)
	wantCode(t, "taken name", create(t, ann, "Bern", nil).ApplicationproblemJSON409, "name_taken")
	taken := must(ann.UpdateTeamWithResponse(ctx, team.Id, nil, apiclient.TeamUpdate{Name: ptr("Bern")}))
	wantCode(t, "rename to a taken name", taken.ApplicationproblemJSON409, "name_taken")

	if got := must(ann.DeleteTeamWithResponse(ctx, team.Id)); got.StatusCode() != 204 || len(got.Body) != 0 {
		t.Errorf("delete: %d %s", got.StatusCode(), got.Body)
	}
	wantCode(t, "second delete", must(ann.DeleteTeamWithResponse(ctx, team.Id)).ApplicationproblemJSON404, "not_found")
	wantCode(t, "get after delete", must(ann.GetTeamWithResponse(ctx, team.Id)).ApplicationproblemJSON404, "not_found")
	wantCode(t, "update after delete", must(ann.UpdateTeamWithResponse(ctx, team.Id, nil, apiclient.TeamUpdate{Name: ptr("x")})).ApplicationproblemJSON404, "not_found")
}

func TestWorkingHoursOfATeam(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ann, ctx := f.client(t, "ann"), t.Context()
	team := *create(t, ann, "Core", nil).JSON201
	update := func(body apiclient.TeamUpdate) *apiclient.UpdateTeamResponse {
		return must(ann.UpdateTeamWithResponse(ctx, team.Id, nil, body))
	}
	hours := apiclient.WorkingHours{TimeZone: "Europe/Berlin", TimeWindows: []apiclient.TimeWindow{
		{Weekdays: &[]string{"monday", "tuesday"}, StartTime: "09:00", EndTime: "17:30"}, {StartTime: "22:00", EndTime: "06:00"},
	}}
	same(t, "set", update(apiclient.TeamUpdate{WorkingHours: &hours}).JSON200.WorkingHours, &hours)
	same(t, "a new name keeps them", update(apiclient.TeamUpdate{Name: ptr("Edge")}).JSON200.WorkingHours, &hours)
	same(t, "get", must(ann.GetTeamWithResponse(ctx, team.Id)).JSON200.WorkingHours, &hours)
	bad := apiclient.WorkingHours{TimeZone: "CET", TimeWindows: []apiclient.TimeWindow{{Weekdays: &[]string{"Monday"}, StartTime: "9:00", EndTime: "24:00"}}}
	same(t, "mistakes", pointers(update(apiclient.TeamUpdate{WorkingHours: &bad}).ApplicationproblemJSON422),
		"/working_hours/time_windows/0/end_time /working_hours/time_windows/0/start_time /working_hours/time_windows/0/weekdays/0 /working_hours/time_zone")
	same(t, "remove", update(apiclient.TeamUpdate{WorkingHours: &apiclient.WorkingHours{}}).JSON200.WorkingHours == nil, true)
}

func TestOrganizationsDoNotSeeEachOther(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ann, eve := f.client(t, "ann"), f.client(t, "eve")
	ctx := t.Context()
	team := create(t, ann, "Core", ptr("key")).JSON201

	wantCode(t, "get", must(eve.GetTeamWithResponse(ctx, team.Id)).ApplicationproblemJSON404, "not_found")
	wantCode(t, "update", must(eve.UpdateTeamWithResponse(ctx, team.Id, nil, apiclient.TeamUpdate{Name: ptr("x")})).ApplicationproblemJSON404, "not_found")
	wantCode(t, "delete", must(eve.DeleteTeamWithResponse(ctx, team.Id)).ApplicationproblemJSON404, "not_found")
	if list := must(eve.ListTeamsWithResponse(ctx, nil)).JSON200; len(list.Items) != 0 {
		t.Errorf("eve sees %+v", list.Items)
	}
	// The same name and the same key are free in another organization.
	if own := create(t, eve, "Core", ptr("key")); own.JSON201 == nil || own.JSON201.Id == team.Id {
		t.Errorf("eve creates a team: %d %s", own.StatusCode(), own.Body)
	}
	if got := must(ann.GetTeamWithResponse(ctx, team.Id)); got.JSON200 == nil || *got.JSON200 != *team {
		t.Errorf("the team changed: %s", got.Body)
	}
}

func TestPages(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ann := f.client(t, "ann")
	var want []string
	for i := range 7 {
		want = append(want, fmt.Sprintf("team %d", i))
	}
	for _, i := range []int{3, 0, 6, 2, 5, 1, 4} {
		create(t, ann, want[i], nil)
	}
	for _, size := range []int32{1, 3, 6, 7, 200} {
		var got []string
		var cursor *string
		for pages := 0; ; pages++ {
			page := must(ann.ListTeamsWithResponse(t.Context(), &apiclient.ListTeamsParams{Limit: &size, Cursor: cursor})).JSON200
			if len(page.Items) == 0 || len(page.Items) > int(size) || pages > 7 {
				t.Fatalf("limit %d: page %d has %d items", size, pages, len(page.Items))
			}
			for _, item := range page.Items {
				got = append(got, item.Name)
			}
			// A row before the position must not shift the next page.
			if pages == 0 && size == 3 {
				create(t, ann, "a new first team", nil)
			}
			if cursor = page.NextCursor; cursor == nil {
				break
			}
		}
		got = slices.DeleteFunc(got, func(name string) bool { return name == "a new first team" })
		if !slices.Equal(got, want) {
			t.Errorf("limit %d: %q, want %q", size, got, want)
		}
	}
}

func TestIdempotencyKey(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ann, bob := f.client(t, "ann"), f.client(t, "bob")
	ctx := t.Context()
	key := ptr("5f3c")

	first := create(t, ann, "Core", key).JSON201
	f.clock.Advance(23 * time.Hour)
	repeat := create(t, ann, "Core", key)
	if repeat.JSON201 == nil || *repeat.JSON201 != *first || repeat.HTTPResponse.Header.Get("Location") != "/v1/teams/"+first.Id.String() {
		t.Errorf("repeat: %d %s, want the first answer %+v", repeat.StatusCode(), repeat.Body, first)
	}
	wantCode(t, "another body", create(t, ann, "Edge", key).ApplicationproblemJSON422, "idempotency_key_reused")
	update := func(name string, key *string) *apiclient.UpdateTeamResponse {
		return must(ann.UpdateTeamWithResponse(ctx, first.Id, &apiclient.UpdateTeamParams{IdempotencyKey: key}, apiclient.TeamUpdate{Name: &name}))
	}
	wantCode(t, "another operation", update("Core", key).ApplicationproblemJSON422, "idempotency_key_reused")
	wantCode(t, "another user", create(t, bob, "Core", key).ApplicationproblemJSON409, "name_taken")

	// An update that is repeated late does not undo what came after it.
	update("One", ptr("u1"))
	update("Two", ptr("u2"))
	if again := update("One", ptr("u1")); again.JSON200 == nil || again.JSON200.Name != "One" {
		t.Errorf("repeated update: %d %s", again.StatusCode(), again.Body)
	}
	if now := must(ann.GetTeamWithResponse(ctx, first.Id)).JSON200; now.Name != "Two" {
		t.Errorf("the repeat renamed the team to %q", now.Name)
	}

	// A failure is not kept: the same request can succeed later.
	wantCode(t, "taken name", create(t, ann, "Two", ptr("later")).ApplicationproblemJSON409, "name_taken")
	must(ann.DeleteTeamWithResponse(ctx, first.Id))
	if later := create(t, ann, "Two", ptr("later")); later.JSON201 == nil {
		t.Errorf("after the name is free: %d %s", later.StatusCode(), later.Body)
	}

	// The key is forgotten after a day.
	f.clock.Advance(2 * time.Hour)
	if fresh := create(t, ann, "Core", key); fresh.JSON201 == nil || fresh.JSON201.Id == first.Id {
		t.Errorf("after a day: %d %s, want a new team", fresh.StatusCode(), fresh.Body)
	}
}

func TestRequestsThatAreRefused(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	id := uuid.NewString()
	for _, tt := range []struct {
		name, token, method, path, body, key string
		status                               int
		code                                 string
	}{
		{name: "no caller", method: "GET", path: "/teams", status: 401, code: "unauthenticated"},
		{name: "no caller, bad parameter", method: "GET", path: "/teams?limit=x", status: 401, code: "unauthenticated"},
		{name: "no caller, no path", method: "GET", path: "/nothing", status: 401, code: "unauthenticated"},
		{name: "no path", token: "ann", method: "GET", path: "/nothing", status: 404, code: "not_found"},
		{name: "wrong method", token: "ann", method: "PUT", path: "/teams", status: 405, code: "method_not_allowed"},
		{name: "limit is no number", token: "ann", method: "GET", path: "/teams?limit=x", status: 400, code: "malformed_request"},
		{name: "limit too small", token: "ann", method: "GET", path: "/teams?limit=0", status: 400, code: "malformed_request"},
		{name: "limit too large", token: "ann", method: "GET", path: "/teams?limit=201", status: 400, code: "malformed_request"},
		{name: "cursor", token: "ann", method: "GET", path: "/teams?cursor=x", status: 400, code: "malformed_request"},
		{name: "cursor with a zero byte", token: "ann", method: "GET", path: "/teams?cursor=eyJhZnRlciI6Ilx1MDAwMCJ9", status: 400, code: "malformed_request"},
		{name: "id", token: "ann", method: "GET", path: "/teams/1", status: 400, code: "malformed_request"},
		{name: "no body", token: "ann", method: "POST", path: "/teams", status: 400, code: "malformed_request"},
		{name: "not JSON", token: "ann", method: "POST", path: "/teams", body: `{"name": SECRET}`, status: 400, code: "malformed_request"},
		{name: "wrong type", token: "ann", method: "POST", path: "/teams", body: `{"name": 1}`, status: 400, code: "malformed_request"},
		{name: "large body", token: "ann", method: "POST", path: "/teams", body: `{"name": "` + strings.Repeat("a", 1<<20) + `"}`, status: 413, code: "body_too_large"},
		{name: "no name", token: "ann", method: "POST", path: "/teams", body: `{}`, status: 422, code: "invalid_field"},
		{name: "blank name", token: "ann", method: "POST", path: "/teams", body: `{"name": " \t"}`, status: 422, code: "invalid_field"},
		{name: "long name", token: "ann", method: "POST", path: "/teams", body: `{"name": "` + strings.Repeat("é", 101) + `"}`, status: 422, code: "invalid_field"},
		{name: "zero byte", token: "ann", method: "PATCH", path: "/teams/" + id, body: `{"name": "a\u0000"}`, status: 422, code: "invalid_field"},
		{name: "empty key", token: "ann", method: "POST", path: "/teams", body: `{"name": "a"}`, key: " ", status: 400, code: "malformed_request"},
		{name: "long key", token: "ann", method: "POST", path: "/teams", body: `{"name": "a"}`, key: strings.Repeat("k", 256), status: 400, code: "malformed_request"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r, err := http.NewRequestWithContext(t.Context(), tt.method, f.url+tt.path, strings.NewReader(tt.body))
			if err != nil {
				t.Fatal(err)
			}
			r.Header.Set("Authorization", "Bearer "+tt.token)
			if tt.key != "" {
				r.Header.Set("Idempotency-Key", tt.key)
			}
			answer, err := http.DefaultClient.Do(r)
			if err != nil {
				t.Fatal(err)
			}
			defer answer.Body.Close()
			got := must(apiclient.ParseGetTeamResponse(answer))
			if answer.StatusCode != tt.status || answer.Header.Get("Content-Type") != "application/problem+json" ||
				!strings.Contains(string(got.Body), `"code":"`+tt.code+`"`) || strings.Contains(string(got.Body), "SECRET") {
				t.Errorf("answer %d %s, want %d with the code %s", answer.StatusCode, got.Body, tt.status, tt.code)
			}
		})
	}
	if list := must(f.client(t, "ann").ListTeamsWithResponse(t.Context(), nil)).JSON200; len(list.Items) != 0 {
		t.Errorf("a refused request created %+v", list.Items)
	}
}

func TestDatabaseDown(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.close()
	answer := create(t, f.client(t, "ann"), "Core", ptr("k"))
	p := (*apiclient.Problem)(answer.ApplicationproblemJSON503)
	wantCode(t, "create", p, "unavailable")
	if answer.HTTPResponse.Header.Get("Retry-After") == "" || strings.Contains(string(answer.Body), "pool") {
		t.Errorf("answer %v %s", answer.HTTPResponse.Header, answer.Body)
	}
	if p != nil && !strings.Contains(f.log.String(), *p.RequestId) {
		t.Errorf("the log does not hold the request_id %s: %s", *p.RequestId, f.log)
	}
}
