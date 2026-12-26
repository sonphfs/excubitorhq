// SPDX-License-Identifier: Apache-2.0

package httpapi_test

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/sonphfs/excubitorhq/internal/apiclient"
	"github.com/sonphfs/excubitorhq/internal/auth"
	"github.com/sonphfs/excubitorhq/internal/httpapi"
	"github.com/sonphfs/excubitorhq/internal/store"
)

func readSpec(t *testing.T) *spec {
	t.Helper()
	text, err := os.ReadFile(specFile)
	if err != nil {
		t.Fatal(err)
	}
	return lint(t, text)
}

// AC-N8-08: an operation without a permission turns CI red.
//
// AC-F1-07.
func TestThePermissionsAreThoseOfTheSpec(t *testing.T) {
	inSpec := readSpec(t).permissions
	for id, want := range inSpec {
		name := strings.ToUpper(id[:1]) + id[1:]
		switch got := httpapi.Permissions[name]; got {
		case auth.Permission(want):
		case "":
			t.Errorf("%s has no entry in permissions.go", name)
		default:
			t.Errorf("%s: %q in permissions.go, %q in the spec", name, got, want)
		}
		switch auth.Permission(want) {
		case auth.Public, auth.SignedIn, auth.SelfOrAdmin, auth.AdminOnly:
		default:
			t.Errorf("%s has the unknown permission %q", id, want)
		}
		if want == string(auth.Public) && id != "createSession" {
			t.Errorf("%s is open to everybody", id)
		}
	}
	if len(httpapi.Permissions) != len(inSpec) {
		t.Errorf("%d entries in permissions.go, %d operations in the spec", len(httpapi.Permissions), len(inSpec))
	}
}

// Calls every operation of the spec: without credentials (AC-N8-07), as
// a user, and as an admin.
//
// AC-F1-06. Requirement F5 (2 roles).
func TestEveryOperationAsksThePolicy(t *testing.T) {
	t.Parallel()
	f := newSignIn(t)
	bob, err := f.store.CreateUser(t.Context(), store.Default.OrganizationID, store.User{Email: "bob@example.com", Name: "Bob", Role: "user", TimeZone: "UTC"}, at)
	if err != nil {
		t.Fatal(err)
	}
	tokenOf := func(userID string) string {
		raw, _, err := f.store.CreateAPIToken(t.Context(), store.Default.OrganizationID, userID, "x", at)
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	admin, user := tokenOf(f.admin.ID), tokenOf(bob.ID)

	serviceToken, _, err := f.store.AddAPIToken(t.Context(), store.Default.OrganizationID, store.APIToken{Role: auth.Admin, Name: "x", Scope: store.ScopeWrite}, at)
	if err != nil {
		t.Fatal(err)
	}

	// call returns the status and the code of the problem, if it is one.
	call := func(method, path, token string) (int, string) {
		t.Helper()
		request, err := http.NewRequestWithContext(t.Context(), strings.ToUpper(method), f.url+path, strings.NewReader("{}"))
		if err != nil {
			t.Fatal(err)
		}
		request.Header.Set("Content-Type", "application/json")
		if token != "" {
			request.Header.Set("Authorization", "Bearer "+token)
		}
		answer, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		defer answer.Body.Close()
		body, err := io.ReadAll(answer.Body)
		if err != nil {
			t.Fatal(err)
		}
		var problem struct{ Code string }
		_ = json.Unmarshal(body, &problem) // a 204 has no body
		return answer.StatusCode, problem.Code
	}

	s := readSpec(t)
	paths, _ := s.root["paths"].(map[string]any)
	calls := 0
	for _, path := range keys(paths) {
		operations, _ := paths[path].(map[string]any)
		for _, method := range keys(operations) {
			operation, _ := operations[method].(map[string]any)
			id, _ := operation["operationId"].(string)
			permission := auth.Permission(s.permissions[id])
			if permission == "" { // the list of parameters, and ingest
				continue
			}
			calls++
			// Nothing has this ID, so no call changes much.
			target := strings.ReplaceAll(path, "{event_id}", "1")
			for strings.Contains(target, "{") {
				before, rest, _ := strings.Cut(target, "{")
				_, after, _ := strings.Cut(rest, "}")
				target = before + uuid.NewString() + after
			}
			if status, _ := call(method, target, ""); status != http.StatusUnauthorized {
				t.Errorf("%s without credentials: %d, want 401", id, status)
			}
			if permission == auth.Public {
				continue
			}
			_, code := call(method, target, user)
			if refused := permission == auth.AdminOnly || permission == auth.SelfOrAdmin; (code == "forbidden") != refused {
				t.Errorf("%s as a user: %q, permission %s", id, code, permission)
			}
			if _, code := call(method, target, admin); code == "forbidden" {
				t.Errorf("%s as an admin is forbidden", id)
			}
			// A service token belongs to nobody. No operation may stumble over that.
			if status, code := call(method, target, serviceToken); code == "forbidden" || status >= 500 {
				t.Errorf("%s as a service that is an admin: %d %s", id, status, code)
			}
		}
	}
	if calls < 50 {
		t.Errorf("only %d operations were called", calls)
	}
}

func TestWhatAUserMayDoAboutThemselves(t *testing.T) {
	t.Parallel()
	f := newSignIn(t)
	ctx, org := t.Context(), store.Default.OrganizationID
	bob, err := f.store.CreateUser(ctx, org, store.User{Email: "bob@example.com", Name: "Bob", Role: "user", TimeZone: "UTC"}, at)
	if err != nil {
		t.Fatal(err)
	}
	raw, _, err := f.store.CreateAPIToken(ctx, org, bob.ID, "x", at)
	if err != nil {
		t.Fatal(err)
	}
	c := f.with(t, "Authorization", "Bearer "+raw)
	own, admin := uuid.MustParse(bob.ID), uuid.MustParse(f.admin.ID)

	same(t, "their name", must(c.UpdateUserWithResponse(ctx, own, nil, apiclient.UserUpdate{Name: ptr("Bobby")})).JSON200.Name, "Bobby")
	for what, change := range map[string]apiclient.UserUpdate{
		"their role": {Role: ptr(apiclient.UserUpdateRoleAdmin)}, "their address": {Email: ptr("b@example.com")},
	} {
		wantCode(t, what, must(c.UpdateUserWithResponse(ctx, own, nil, change)).ApplicationproblemJSON403, "forbidden")
	}
	wantCode(t, "the name of the admin", must(c.UpdateUserWithResponse(ctx, admin, nil, apiclient.UserUpdate{Name: ptr("x")})).ApplicationproblemJSON403, "forbidden")
	user, err := f.store.User(ctx, org, bob.ID)
	if err != nil || user.Role != "user" || user.Email != "bob@example.com" {
		t.Errorf("%+v, %v", user, err)
	}

	// AC-N8-12, for the addresses that exist so far.
	same(t, "their contact methods", must(c.ListContactMethodsWithResponse(ctx, own, nil)).StatusCode(), 200)
	wantCode(t, "those of the admin", must(c.ListContactMethodsWithResponse(ctx, admin, nil)).ApplicationproblemJSON403, "forbidden")

	// Pages would go to an address that nobody has checked.
	added := must(c.CreateContactMethodWithResponse(ctx, own, nil, apiclient.ContactMethodCreate{Type: "email", Address: "stranger@example.com"})).JSON201
	if added == nil || added.VerifiedAt != nil {
		t.Errorf("an address that they add themselves: %+v, want one that is not verified", added)
	}

	// A role counts from the next request on.
	if _, err := f.store.UpdateUser(ctx, org, bob.ID, at, func(u *store.User) { u.Role = "admin" }); err != nil {
		t.Fatal(err)
	}
	same(t, "after the promotion", must(c.ListContactMethodsWithResponse(ctx, admin, nil)).StatusCode(), 200)
}
