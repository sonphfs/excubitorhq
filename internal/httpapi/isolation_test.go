// SPDX-License-Identifier: Apache-2.0

package httpapi_test

import (
	"context"
	"fmt"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/sonphfs/excubitorhq/internal/app/ingest"
	"github.com/sonphfs/excubitorhq/internal/auth"
	"github.com/sonphfs/excubitorhq/internal/store"
)

// unknown stands for objects that no organization has.
const unknown = "00000000-0000-4000-8000-0000000000ff"

// rowsOf returns every row of an organization.
func (f *fixture) rowsOf(organization string) string {
	return f.read(`SELECT string_agg(table_name || query_to_xml(format('SELECT * FROM %I AS t WHERE organization_id = ''` + organization + `'' ORDER BY t::text', table_name), true, false, '')::text, E'\n' ORDER BY table_name)
		FROM information_schema.columns JOIN information_schema.tables USING (table_schema, table_name)
		WHERE table_schema = 'public' AND table_type = 'BASE TABLE' AND column_name = 'organization_id'`)
}

// attempt is a request of one organization that names objects of another.
type attempt struct {
	operation
	names      string // which of the parameters
	path, body string
	same       string // the same request with an ID that nobody has
}

// fresh keeps a request from failing only because its organization has an
// object with the same name or an override at the same time.
var fresh = strings.NewReplacer(`"name": "`, `"name": "Another `, "2027-03-", "2027-04-")

// attempts returns the requests for each operation that names an object: with
// each one of the other organization, and with all of them.
func attempts(own, other *tenant, o operation) (all []attempt) {
	request := o.path + "\n" + fresh.Replace(examples[o.id].body)
	var names []string
	for _, m := range parameter.FindAllStringSubmatch(request, -1) {
		if m[1] != "email" && !slices.Contains(names, m[1]) {
			names = append(names, m[1])
		}
	}
	try := func(foreign ...string) {
		mixed := &tenant{ids: maps.Clone(own.ids)}
		nobody := &tenant{ids: maps.Clone(own.ids)}
		for _, name := range foreign {
			mixed.ids[name], nobody.ids[name] = other.ids[name], unknown
			if name == "event_id" {
				nobody.ids[name] = "999999"
			}
		}
		filled, _ := mixed.fill(request)
		path, body, _ := strings.Cut(filled, "\n")
		same, _ := nobody.fill(request)
		all = append(all, attempt{o, strings.Join(foreign, " and "), path, body, same})
	}
	for _, name := range names {
		try(name)
	}
	if len(names) > 1 {
		try(names...)
	}
	return all
}

// otherTenant returns the other organization, with one object of each kind.
func (f *signInFixture) otherTenant(t *testing.T) *tenant {
	t.Helper()
	hash, err := auth.HashPassword(t.Context(), password)
	if err != nil {
		t.Fatal(err)
	}
	eve, err := f.store.CreateAdmin(t.Context(), otherOrganization, store.User{Email: "eve@example.com", Name: "Eve", TimeZone: "UTC"}, hash, at)
	if err != nil {
		t.Fatal(err)
	}
	n := f.tenant(otherOrganization, eve)
	n.everyObject(t)
	return n
}

// AC of EXC-377: no operation of the API reads or changes an object of
// another organization, and none tells whether it exists.
func TestTwoOrganizations(t *testing.T) {
	t.Parallel()
	f := newSignIn(t)
	other := f.otherTenant(t)
	theirs := []string{otherOrganization, other.admin.ID}
	for name, id := range other.ids {
		if name != "event_id" { // a small number, which can be a part of any text
			theirs = append(theirs, id)
		}
	}
	foreign := regexp.MustCompile(strings.Join(theirs, "|"))
	before := f.rowsOf(otherOrganization)
	unchanged := func(what string) {
		t.Helper()
		if after := f.rowsOf(otherOrganization); after != before {
			t.Errorf("%s has changed the other organization", what)
			before = after
		}
	}

	// The requests that belong to the own organization see and change only that.
	called := map[string]bool{}
	f.tenant(store.Default.OrganizationID, f.admin).everyOperation(t, func(o operation, a answer) {
		called[o.id] = true
		if found := foreign.FindString(a.body); found != "" {
			t.Errorf("%s returns %s of the other organization: %s", o.id, found, a.body)
		}
		unchanged(o.id)
	})
	if all := operations(t); len(called) != len(all) {
		t.Errorf("%d of %d operations were called", len(called), len(all))
	}

	own := f.tenant(store.Default.OrganizationID, f.admin)
	own.everyObject(t)
	for name, id := range other.ids {
		if own.ids[name] == "" || own.ids[name] == id {
			t.Fatalf("%s is %q in one organization and %q in the other", name, own.ids[name], id)
		}
	}
	tried := 0
	for _, o := range operations(t) {
		for _, a := range attempts(own, other, o) {
			tried++
			what := fmt.Sprintf("%s with %s of the other organization", o.id, a.names)
			got := f.send(t, o.method, a.path, a.body, own.signIn(t)...)
			if got.status != http.StatusNotFound && got.status != http.StatusUnprocessableEntity {
				t.Errorf("%s: %d %s", what, got.status, got.body)
			}
			unchanged(what)
			path, body, _ := strings.Cut(a.same, "\n")
			nobody := f.send(t, o.method, path, body, own.signIn(t)...)
			if hidden(got, foreign) != hidden(nobody, foreign) {
				t.Errorf("%s is told apart from an ID that nobody has:\n%s\n%s", what, got.body, nobody.body)
			}
		}
	}
	if tried < 60 {
		t.Errorf("only %d attempts", tried)
	}
}

var ofTheRequest = regexp.MustCompile(`"(request_id|instance)": ?"[^"]*"`)

// hidden returns an answer without what differs between any two requests.
func hidden(a answer, foreign *regexp.Regexp) string {
	body := foreign.ReplaceAllString(ofTheRequest.ReplaceAllString(a.body, ""), "ID")
	return fmt.Sprint(a.status, strings.ReplaceAll(body, unknown, "ID"))
}

// Both organizations use the same key. Each gets the answer to its own request.
func TestAnIdempotencyKeyBelongsToOneOrganization(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	first := f.send(t, http.MethodPost, "/teams", `{"name": "Core"}`, "Authorization", "Bearer ann", "Idempotency-Key", "one")
	second := f.send(t, http.MethodPost, "/teams", `{"name": "Core"}`, "Authorization", "Bearer eve", "Idempotency-Key", "one")
	if first.status != http.StatusCreated || second.status != http.StatusCreated || first.id == second.id {
		t.Errorf("%+v\n%+v", first, second)
	}
}

// serviceToken returns the header of a new one that may do everything.
func (f *fixture) serviceToken(t *testing.T, organization string) []string {
	t.Helper()
	raw, _, err := f.store.AddAPIToken(t.Context(), organization, store.APIToken{Name: "Deployment", Role: auth.Admin, Scope: "write"}, at)
	if err != nil {
		t.Fatal(err)
	}
	return []string{"Authorization", "Bearer " + raw}
}

// A token leads to its own organization and to no other.
func TestATokenBelongsToOneOrganization(t *testing.T) {
	t.Parallel()
	f := newSignIn(t)
	header := f.serviceToken(t, otherOrganization)
	made := f.send(t, http.MethodPost, "/teams", `{"name": "Core"}`, header...)
	if made.status != http.StatusCreated {
		t.Fatalf("%d %s", made.status, made.body)
	}
	if got := f.read(`SELECT organization_id::text FROM team WHERE id = '` + made.id + `'`); got != otherOrganization {
		t.Errorf("the team is in %s", got)
	}
	if got := f.send(t, http.MethodGet, "/users", "", header...); strings.Contains(got.body, f.admin.ID) {
		t.Errorf("the token of the other organization lists %s", got.body)
	}
}

// The ingest operations name no object, only a token. The alert is in the
// organization of the token.
func TestAnAlertIsInTheOrganizationOfItsToken(t *testing.T) {
	t.Parallel()
	f := newSignIn(t)
	integration := f.otherTenant(t).ids["integration_id"]
	batcher := ingest.NewBatcher(f.store)
	ctx, stop := context.WithCancel(t.Context())
	stopped := make(chan struct{})
	go func() { defer close(stopped); batcher.Run(ctx) }()
	defer func() { stop(); <-stopped }()
	server := httptest.NewServer(&ingest.Handler{Tokens: f.store, Events: batcher, Clock: f.clock, Logger: slog.New(slog.DiscardHandler), MaxBody: 1000})
	defer server.Close()

	raw, _, err := f.store.CreateToken(t.Context(), otherOrganization, integration, at, nil)
	if err != nil {
		t.Fatal(err)
	}
	paths, _ := readSpec(t).root["paths"].(map[string]any)
	sent := 1 // by everyObject
	for _, path := range keys(paths) {
		if !strings.HasPrefix(path, "/ingest/") {
			continue
		}
		sent++
		in := fixture{url: server.URL + "/v1"}
		a := in.send(t, http.MethodPost, strings.ReplaceAll(path, "{token}", raw), `{"title": "x"}`, "Authorization", "Bearer "+raw)
		if a.status != http.StatusAccepted {
			t.Errorf("%s: %d %s", path, a.status, a.body)
		}
	}
	got := f.read(`SELECT string_agg(DISTINCT organization_id || ' ' || integration_id, ',') || ' ' || count(*) FROM alert_event`)
	same(t, "where the alerts are", got, fmt.Sprintf("%s %s %d", otherOrganization, integration, sent))
}
