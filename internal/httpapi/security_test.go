// SPDX-License-Identifier: Apache-2.0

package httpapi_test

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/sonphfs/excubitorhq/internal/auth"
	"github.com/sonphfs/excubitorhq/internal/platform/token"
	"github.com/sonphfs/excubitorhq/internal/store"
)

// This file is the part of the security suite (backlog task EXC-435) that
// calls every operation of the spec. docs/testing.md lists the other parts.

// members returns an organization with one object of each kind that belongs
// to its admin, and a user who is no admin.
func (f *signInFixture) members(t *testing.T) (admin *tenant, bob store.User) {
	t.Helper()
	admin = f.tenant(store.Default.OrganizationID, f.admin)
	admin.everyObject(t)
	// Every parameter for a user is the admin, and not the user of examples.
	admin.ids["user_id"] = f.admin.ID
	method := admin.f.send(t, http.MethodPost, "/users/"+f.admin.ID+"/contact_methods", `{"type": "email", "address": "ann.private@example.org"}`, admin.signIn(t)...)
	if method.status != http.StatusCreated {
		t.Fatalf("an address of the admin: %d %s", method.status, method.body)
	}
	admin.ids["contact_method_id"] = method.id
	bob, err := f.store.CreateUser(t.Context(), store.Default.OrganizationID, store.User{Email: "member@example.com", Name: "Member", Role: auth.User, TimeZone: "UTC"}, at)
	if err != nil {
		t.Fatal(err)
	}
	return admin, bob
}

// bearer returns the header of a new token.
func (f *fixture) bearer(t *testing.T, new store.APIToken) []string {
	t.Helper()
	raw, _, err := f.store.AddAPIToken(t.Context(), store.Default.OrganizationID, new, at)
	if err != nil {
		t.Fatal(err)
	}
	return []string{"Authorization", "Bearer " + raw}
}

// writes says whether an operation changes something. The test of a mapping
// and the preview of an alert are a POST that does not.
func (o operation) writes() bool {
	return !o.reads() && o.id != "testMapping" && o.id != "previewAlert"
}

func refusedToUsers(o operation) string {
	if o.permission == auth.AdminOnly || o.permission == auth.SelfOrAdmin {
		return "forbidden" // the object of the request is that of the admin
	}
	return ""
}

// The matrix of two roles and two scopes on every operation, with objects
// that exist. Who may not do something gets a refusal, and nothing changes
// (AC-N8-14).
func TestEveryRoleAndScopeOnEveryOperation(t *testing.T) {
	t.Parallel()
	f := newSignIn(t)
	admin, bob := f.members(t)
	over, end := at, at.Add(time.Hour)
	callers := []struct {
		name    string
		headers []string
		want    func(o operation) string // the code of the refusal, or nothing
	}{
		{"nobody", nil, func(operation) string { return "unauthenticated" }},
		{"an unknown token", []string{"Authorization", "Bearer " + token.New(token.API)}, func(operation) string { return "unauthenticated" }},
		{"a token that has ended", f.bearer(t, store.APIToken{UserID: f.admin.ID, Name: "x", Scope: "write", ExpiresAt: &over}), func(operation) string { return "unauthenticated" }},
		{"a read-only token of the admin", f.bearer(t, store.APIToken{UserID: f.admin.ID, Name: "x", Scope: "read", ExpiresAt: &end}), func(o operation) string {
			if o.writes() {
				return "read_only_token"
			}
			return ""
		}},
		{"a read-only service that is an admin", f.bearer(t, store.APIToken{Role: auth.Admin, Name: "x", Scope: "read"}), func(o operation) string {
			if o.writes() {
				return "read_only_token"
			}
			return ""
		}},
		{"a user", f.bearer(t, store.APIToken{UserID: bob.ID, Name: "x", Scope: "write"}), refusedToUsers},
		{"a service that is a user", f.bearer(t, store.APIToken{Role: auth.User, Name: "x", Scope: "write"}), refusedToUsers},
	}
	for _, c := range callers { // or else the first request would store the last use
		f.send(t, http.MethodGet, "/teams", "", c.headers...)
	}
	refused := map[string]int{}
	for _, o := range operations(t) {
		if o.permission == auth.Public {
			continue
		}
		path, missing := admin.fill(o.path)
		body, missingInBody := admin.fill(examples[o.id].body)
		if missing+missingInBody != "" {
			t.Fatalf("%s needs %s%s", o.id, missing, missingInBody)
		}
		for _, c := range callers {
			want := c.want(o)
			if want == "" && o.writes() {
				continue // it would succeed; the other tests call it
			}
			before := f.dump()
			got := f.send(t, o.method, path, body, c.headers...)
			switch {
			case want == "" && (got.status == http.StatusUnauthorized || got.code == "forbidden" || got.code == "read_only_token" || got.status >= 500):
				t.Errorf("%s as %s: %d %s", o.id, c.name, got.status, got.body)
			case want != "" && got.code != want:
				t.Errorf("%s as %s: %d %s, want %s", o.id, c.name, got.status, got.body, want)
			case want != "":
				refused[c.name]++
			}
			if f.dump() != before {
				t.Errorf("%s as %s has changed something", o.id, c.name)
			}
		}
	}
	for _, c := range callers {
		if refused[c.name] < 20 {
			t.Errorf("%s was refused %d times only", c.name, refused[c.name])
		}
	}
}

// AC-N8-12: no answer to a user has an address or a chat account of somebody
// else. That holds for every type of contact method, so also for phone
// numbers once there are any.
func TestContactDataStaysWithItsOwner(t *testing.T) {
	t.Parallel()
	f := newSignIn(t)
	admin, bob := f.members(t)
	const secret, chat = "ann.private@example.org", "998877665544"
	code, err := f.store.CreateLinkCode(t.Context(), store.Default.OrganizationID, f.admin.ID, "telegram", at, at.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.store.LinkChatAccount(t.Context(), store.Default.OrganizationID, code, store.ChatAccount{Provider: "telegram", ID: chat}, at); err != nil {
		t.Fatal(err)
	}
	user := f.bearer(t, store.APIToken{UserID: bob.ID, Name: "x", Scope: "write"})
	seen := func(a answer) bool { return strings.Contains(a.body, secret) || strings.Contains(a.body, chat) }
	called := 0
	for _, o := range operations(t) {
		if !o.reads() {
			continue // with its own objects a user gets back what they send
		}
		called++
		path, _ := admin.fill(o.path)
		if got := f.send(t, o.method, path, "", user...); seen(got) {
			t.Errorf("%s shows a user the contact data of the admin: %s", o.id, got.body)
		}
	}
	if called < 20 {
		t.Errorf("only %d operations were called", called)
	}
	// The test looks for the right thing: the owner does see it.
	if own := f.send(t, http.MethodGet, "/users/"+f.admin.ID+"/contact_methods", "", admin.signIn(t)...); !strings.Contains(own.body, secret) {
		t.Errorf("the owner gets %d %s", own.status, own.body)
	}
	// A refused change does not show it either.
	for _, body := range []string{`{"type": "email", "address": "ann.private@example.org"}`, `{"type": "email"}`} {
		if got := f.send(t, http.MethodPost, "/users/"+f.admin.ID+"/contact_methods", body, user...); got.code != "forbidden" || seen(got) {
			t.Errorf("a user adds an address for the admin: %d %s", got.status, got.body)
		}
	}
}

// A user cannot reach the personal objects of another one, although both are
// in the same organization (AC-N8-14).
func TestPersonalObjectsOfAnotherUser(t *testing.T) {
	t.Parallel()
	f := newSignIn(t)
	admin, bob := f.members(t)
	user := f.bearer(t, store.APIToken{UserID: bob.ID, Name: "x", Scope: "write"})
	f.send(t, http.MethodGet, "/teams", "", user...)
	before := f.dump()
	for request, want := range map[string]string{
		"DELETE /api_tokens/{api_token_id}":                                "not_found",
		"DELETE /service_tokens/{service_token_id}":                        "forbidden",
		"GET /users/{user_id}/contact_methods":                             "forbidden",
		"DELETE /users/{user_id}/contact_methods/{contact_method_id}":      "forbidden",
		"DELETE /users/" + bob.ID + "/contact_methods/{contact_method_id}": "not_found",
	} {
		method, path, _ := strings.Cut(request, " ")
		path, missing := admin.fill(path)
		if got := f.send(t, method, path, "", user...); got.code != want || missing != "" {
			t.Errorf("%s: %d %s, want %s%s", request, got.status, got.body, want, missing)
		}
	}
	if f.dump() != before {
		t.Error("one of the requests has changed something")
	}
	if got := f.send(t, http.MethodGet, "/api_tokens", "", user...); strings.Contains(got.body, admin.ids["api_token_id"]) {
		t.Errorf("a user lists the tokens of the admin: %s", got.body)
	}
}
