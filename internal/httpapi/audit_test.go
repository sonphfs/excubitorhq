// SPDX-License-Identifier: Apache-2.0

package httpapi_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/sonphfs/excubitorhq/internal/apiclient"
	"github.com/sonphfs/excubitorhq/internal/httpapi"
	"github.com/sonphfs/excubitorhq/internal/store"
)

// audited is an audit record, as the database and the log have it.
type audited struct {
	ID       string         `json:"audit_id"`
	Actor    string         `json:"actor"`
	User     string         `json:"user_id"`
	Token    string         `json:"api_token_id"`
	Address  string         `json:"address"`
	Action   string         `json:"action"`
	Resource string         `json:"resource"`
	Outcome  string         `json:"outcome"`
	Detail   map[string]any `json:"detail"`
}

// audits returns the records that were not returned before. The database and
// the log must have the same ones.
func (f *fixture) audits(t *testing.T) []audited {
	t.Helper()
	var logged []audited
	for line := range strings.Lines(f.audit.String()) {
		var r audited
		if err := json.Unmarshal([]byte(line), &r); err != nil {
			t.Fatalf("%q: %v", line, err)
		}
		logged = append(logged, r)
	}
	f.audit.Reset()
	var all []audited
	records := f.read(`SELECT coalesce(json_agg(json_build_object('audit_id', id, 'actor', actor, 'user_id', coalesce(user_id::text, ''), 'api_token_id', coalesce(api_token_id::text, ''),
		'address', coalesce(address, ''), 'action', action, 'resource', resource, 'outcome', outcome, 'detail', detail)), '[]')::text FROM audit_log`)
	if err := json.Unmarshal([]byte(records), &all); err != nil {
		t.Fatal(err)
	}
	stored := map[string]audited{}
	for _, r := range all {
		if !f.seen[r.ID] {
			stored[r.ID] = r
			f.seen[r.ID] = true
		}
	}
	for _, r := range logged {
		same(t, "the record in the log", r, stored[r.ID])
		delete(stored, r.ID)
	}
	for _, r := range stored {
		t.Errorf("this record is not in the log: %+v", r)
	}
	return logged
}

// AC-N25-01, for every operation of the spec. AC-N25-03 follows from the
// search for secrets that dbtest does at the end.
func TestEveryWriteLeavesOneAuditRecord(t *testing.T) {
	t.Parallel()
	f := newSignIn(t)
	n := f.tenant(store.Default.OrganizationID, f.admin)
	writes := 0
	n.everyOperation(t, func(o operation, a answer) {
		records := f.audits(t)
		name := strings.ToUpper(o.id[:1]) + o.id[1:]
		if o.reads() || a.status >= 300 || httpapi.ChangesNothing[name] {
			if len(records) > 0 {
				t.Errorf("%s has changed nothing, but left %+v", o.id, records)
			}
			return
		}
		writes++
		if len(records) != 1 {
			t.Errorf("%s has left %d records, want 1: %+v", o.id, len(records), records)
			return
		}
		r := records[0]
		if r.Action != o.id || r.Outcome != "done" || r.Actor != "user" || r.User != f.admin.ID || r.Address != "127.0.0.1" {
			t.Errorf("the record of %s: %+v", o.id, r)
		}
		if a.id != "" && !strings.HasSuffix(r.Resource, a.id) {
			t.Errorf("the record of %s is about %s, not about %s", o.id, r.Resource, a.id)
		}
	})
	if writes < 35 {
		t.Errorf("only %d writes", writes)
	}
}

func TestWhatAnAuditRecordSays(t *testing.T) {
	t.Parallel()
	f := newSignIn(t)
	ctx, org := t.Context(), store.Default.OrganizationID
	one := func(what string) audited {
		t.Helper()
		records := f.audits(t)
		if len(records) != 1 {
			t.Fatalf("%s: %d records, want 1: %+v", what, len(records), records)
		}
		return records[0]
	}
	none := func(what string) {
		t.Helper()
		if records := f.audits(t); len(records) > 0 {
			t.Errorf("%s left %+v", what, records)
		}
	}

	// AC-N25-04.
	f.try(t, "ann@example.com", "wrong password")
	r := one("a wrong password")
	same(t, "a wrong password", r, audited{ID: r.ID, Actor: "anonymous", Address: "127.0.0.1", Action: "createSession", Resource: "session", Outcome: "refused", Detail: map[string]any{"account": f.admin.ID}})
	f.try(t, "nobody@example.com", "wrong password")
	r = one("an unknown user")
	same(t, "an unknown user", r, audited{ID: r.ID, Actor: "anonymous", Address: "127.0.0.1", Action: "createSession", Resource: "session", Outcome: "refused", Detail: map[string]any{}})
	cookie, csrf := f.signIn(t, password)
	r = one("a sign-in")
	same(t, "a sign-in", r, audited{ID: r.ID, Actor: "user", User: f.admin.ID, Address: "127.0.0.1", Action: "createSession", Resource: "session", Outcome: "done", Detail: map[string]any{"fields": []any{"email", "password"}}})
	c := f.with(t, "Cookie", cookie, "X-CSRF-Token", csrf)
	must(c.ChangePasswordWithResponse(ctx, apiclient.PasswordChange{CurrentPassword: "wrong password", NewPassword: password}))
	r = one("a wrong present password")
	same(t, "a wrong present password", []string{r.Action, r.Outcome, r.User}, []string{"changePassword", "refused", f.admin.ID})

	raw, token, err := f.store.CreateAPIToken(ctx, org, f.admin.ID, "x", at)
	if err != nil {
		t.Fatal(err)
	}
	c = f.with(t, "Authorization", "Bearer "+raw)
	created := must(c.CreateUserWithResponse(ctx, nil, apiclient.UserCreate{Email: "bob@example.com", Name: "Bob", Role: "user", TimeZone: "UTC"})).JSON201
	r = one("a new user")
	same(t, "a new user", r, audited{
		ID: r.ID, Actor: "user", User: f.admin.ID, Token: token.ID, Address: "127.0.0.1", Action: "createUser", Resource: "users/" + created.Id.String(), Outcome: "done",
		Detail: map[string]any{"fields": []any{"email", "name", "role", "time_zone"}, "role": "user"},
	})

	// Requests that change nothing.
	key := ptr("once")
	create(t, c, "Core", key)
	one("the first request with a key")
	create(t, c, "Core", key)
	none("a repeat")
	create(t, c, "Core", nil)
	none("a name that is taken")
	create(t, c, "", nil)
	none("a mistake")

	apply := func(preview bool, name string) {
		t.Helper()
		answer := must(c.ApplyConfigurationWithResponse(ctx, apiclient.ConfigurationChange{Preview: &preview, Configuration: apiclient.Configuration{
			Version: 1, Teams: &[]apiclient.ConfigurationTeam{{Name: name, Members: []apiclient.ConfigurationMember{{User: "bob@example.com", Role: "member"}}}},
		}}))
		same(t, "apply", answer.StatusCode(), 200)
	}
	apply(true, "Core")
	none("a preview")
	apply(false, "Core")
	r = one("a configuration")
	objects, _ := r.Detail["objects"].([]any)
	if len(objects) != 1 {
		t.Fatalf("the detail of a configuration: %+v", r.Detail)
	}
	object, _ := objects[0].(map[string]any)
	same(t, "what a configuration has changed", []any{object["type"], object["action"]}, []any{"team", "updated"})
	apply(false, "Core")
	none("a configuration that the server already has")
}
