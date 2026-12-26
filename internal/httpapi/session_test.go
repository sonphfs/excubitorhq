// SPDX-License-Identifier: Apache-2.0

package httpapi_test

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/sonphfs/excubitorhq/internal/apiclient"
	"github.com/sonphfs/excubitorhq/internal/auth"
	"github.com/sonphfs/excubitorhq/internal/httpapi"
	"github.com/sonphfs/excubitorhq/internal/platform/clientip"
	"github.com/sonphfs/excubitorhq/internal/platform/db/dbtest"
	"github.com/sonphfs/excubitorhq/internal/store"
)

const password = "correct horse battery"

func init() { dbtest.Secrets = append(dbtest.Secrets, password) }

// signInFixture is a fixture whose server knows sessions, with one admin.
type signInFixture struct {
	*fixture
	admin store.User
}

func newSignIn(t *testing.T) *signInFixture {
	t.Helper()
	return newSignInWith(t, botNamed("fake_bot"))
}

func newSignInWith(t *testing.T, bot httpapi.Bot) *signInFixture {
	t.Helper()
	f := newFixture(t)
	server := httptest.NewServer(httpapi.New(httpapi.Config{
		Store: f.store, Clock: f.clock, Logger: slog.New(slog.NewTextHandler(f.log, nil)), Audit: slog.New(slog.NewJSONHandler(f.audit, nil)), Authenticate: httpapi.Authenticate(f.store, f.clock), Telegram: bot, Slack: bot != nil,
		Proxies: must(clientip.Parse("127.0.0.1, ::1")),
	}))
	t.Cleanup(server.Close)
	f.url = server.URL + "/v1"
	hash, err := auth.HashPassword(t.Context(), password)
	if err != nil {
		t.Fatal(err)
	}
	admin, err := f.store.CreateAdmin(t.Context(), store.Default.OrganizationID, store.User{Email: "ann@example.com", Name: "Ann", TimeZone: "UTC"}, hash, at)
	if err != nil {
		t.Fatal(err)
	}
	f.seen[f.read("SELECT id::text FROM audit_log WHERE action = 'admin create'")] = true
	return &signInFixture{f, admin}
}

// with returns a client that sends these headers, as name and value.
func (f *signInFixture) with(t *testing.T, headers ...string) *apiclient.ClientWithResponses {
	t.Helper()
	c, err := apiclient.NewClientWithResponses(f.url, apiclient.WithRequestEditorFn(func(_ context.Context, r *http.Request) error {
		for i := 0; i < len(headers); i += 2 {
			r.Header.Set(headers[i], headers[i+1])
		}
		return nil
	}))
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func (f *signInFixture) try(t *testing.T, email, password string) *apiclient.CreateSessionResponse {
	t.Helper()
	return must(f.with(t).CreateSessionWithResponse(t.Context(), apiclient.SessionCreate{Email: email, Password: password}))
}

// signIn returns the cookie, as a browser sends it, and the CSRF token.
func (f *signInFixture) signIn(t *testing.T, password string) (cookie, csrf string) {
	t.Helper()
	answer := f.try(t, "Ann@Example.com", password)
	if answer.JSON201 == nil {
		t.Fatalf("sign in: %d %s", answer.StatusCode(), answer.Body)
	}
	cookie, _, _ = strings.Cut(answer.HTTPResponse.Header.Get("Set-Cookie"), ";")
	return cookie, answer.JSON201.CsrfToken
}

// AC-N8-04.
func TestASessionFromSignInToSignOut(t *testing.T) {
	t.Parallel()
	f := newSignIn(t)
	ctx := t.Context()

	answer := f.try(t, "ann@example.com", password)
	if answer.JSON201 == nil || answer.JSON201.User.Id.String() != f.admin.ID || answer.JSON201.User.Role != "admin" {
		t.Fatalf("sign in: %d %s", answer.StatusCode(), answer.Body)
	}
	header := answer.HTTPResponse.Header
	cookie, attributes, _ := strings.Cut(header.Get("Set-Cookie"), "; ")
	same(t, "attributes of the cookie", attributes, "Path=/; Max-Age=604800; HttpOnly; Secure; SameSite=Strict")
	same(t, "caching", header.Get("Cache-Control"), "no-store")
	value, found := strings.CutPrefix(cookie, "__Host-excubitor_session=")
	if !found || len(value) < 52 || strings.Contains(string(answer.Body), value) {
		t.Errorf("cookie %q, body %s", cookie, answer.Body)
	}

	csrf := answer.JSON201.CsrfToken
	reading, writing := f.with(t, "Cookie", cookie), f.with(t, "Cookie", cookie, "X-CSRF-Token", csrf)
	got := must(reading.GetSessionWithResponse(ctx))
	same(t, "the session", got.JSON200, answer.JSON201)
	if created := create(t, writing, "Core", nil); created.JSON201 == nil {
		t.Errorf("a change with the CSRF token: %d %s", created.StatusCode(), created.Body)
	}

	gone := must(writing.DeleteSessionWithResponse(ctx))
	same(t, "sign out", gone.StatusCode(), 204)
	same(t, "the cookie after it", gone.HTTPResponse.Header.Get("Set-Cookie"), "__Host-excubitor_session=; Path=/; Max-Age=0; HttpOnly; Secure; SameSite=Strict")
	wantCode(t, "after signing out", must(reading.GetSessionWithResponse(ctx)).ApplicationproblemJSON401, "unauthenticated")
	if strings.Contains(f.log.String(), value) || strings.Contains(f.log.String(), password) {
		t.Error("the log holds a secret")
	}
}

func TestASessionEnds(t *testing.T) {
	t.Parallel()
	f := newSignIn(t)
	cookie, _ := f.signIn(t, password)
	c := f.with(t, "Cookie", cookie)
	f.clock.Advance(7*24*time.Hour - time.Second)
	same(t, "in the last second", must(c.ListTeamsWithResponse(t.Context(), nil)).StatusCode(), 200)
	f.clock.Advance(time.Second)
	wantCode(t, "after 7 days", must(c.ListTeamsWithResponse(t.Context(), nil)).ApplicationproblemJSON401, "unauthenticated")
}

// AC-N8-05: nothing changes without the proof.
func TestAChangeNeedsTheCSRFToken(t *testing.T) {
	t.Parallel()
	f := newSignIn(t)
	cookie, csrf := f.signIn(t, password)
	_, other := f.signIn(t, password)
	if csrf == other {
		t.Error("two sessions have the same CSRF token")
	}
	for what, headers := range map[string][]string{
		"none": nil, "a wrong one": {"X-CSRF-Token", "x"}, "that of another session": {"X-CSRF-Token", other},
		"the cookie itself": {"X-CSRF-Token", strings.TrimPrefix(cookie, "__Host-excubitor_session=")},
	} {
		c := f.with(t, append([]string{"Cookie", cookie}, headers...)...)
		wantCode(t, what, create(t, c, "Core", nil).ApplicationproblemJSON403, "csrf_token_invalid")
		wantCode(t, what+", sign out", must(c.DeleteSessionWithResponse(t.Context())).ApplicationproblemJSON403, "csrf_token_invalid")
	}
	teams := must(f.with(t, "Cookie", cookie).ListTeamsWithResponse(t.Context(), nil))
	if teams.JSON200 == nil || len(teams.JSON200.Items) != 0 {
		t.Errorf("teams: %s", teams.Body)
	}
}

func TestAnotherWebsiteCannotSendChanges(t *testing.T) {
	t.Parallel()
	f := newSignIn(t)
	cookie, csrf := f.signIn(t, password)
	for _, headers := range [][]string{{"Sec-Fetch-Site", "cross-site"}, {"Origin", "https://evil.example"}} {
		c := f.with(t, append(headers, "Cookie", cookie, "X-CSRF-Token", csrf)...)
		wantCode(t, "a change", create(t, c, "Core", nil).ApplicationproblemJSON403, "cross_origin")
		signIn := must(c.CreateSessionWithResponse(t.Context(), apiclient.SessionCreate{Email: "ann@example.com", Password: password}))
		wantCode(t, "a sign-in", signIn.ApplicationproblemJSON403, "cross_origin")
	}
}

func TestAWrongSignInTellsNothing(t *testing.T) {
	t.Parallel()
	f := newSignIn(t)
	if _, err := f.store.CreateUser(t.Context(), store.Default.OrganizationID, store.User{Email: "bob@example.com", Name: "Bob", Role: "user", TimeZone: "UTC"}, at); err != nil {
		t.Fatal(err)
	}
	for what, email := range map[string]string{"wrong password": "ann@example.com", "no password set": "bob@example.com", "no such user": "eve@example.com", "no address": "x"} {
		for _, guess := range []string{"", "admin"} {
			answer := f.try(t, email, guess)
			wantCode(t, what, answer.ApplicationproblemJSON401, "sign_in_failed")
			same(t, what+": cookie", answer.HTTPResponse.Header.Get("Set-Cookie"), "")
			same(t, what+": detail", *answer.ApplicationproblemJSON401.Detail, "The email address or the password is wrong.")
		}
	}
	if strings.Contains(f.log.String(), "@example.com") {
		t.Error("the log names the people")
	}
}

// AC-N8-06.
func TestGuessingIsLimited(t *testing.T) {
	t.Parallel()
	f := newSignIn(t)
	cookie, csrf := f.signIn(t, password)
	for range 5 {
		wantCode(t, "a guess", f.try(t, "ANN@example.com", "wrong").ApplicationproblemJSON401, "sign_in_failed")
	}
	f.clock.Advance(5*time.Minute + time.Millisecond)
	refused := f.try(t, "ann@example.com", password)
	wantCode(t, "the right password", refused.ApplicationproblemJSON429, "too_many_attempts")
	same(t, "Retry-After", refused.HTTPResponse.Header.Get("Retry-After"), "600")
	c := f.with(t, "Cookie", cookie, "X-CSRF-Token", csrf)
	same(t, "the running session", must(c.GetSessionWithResponse(t.Context())).StatusCode(), 200)
	other := must(f.with(t, "X-Forwarded-For", "198.51.100.1").CreateSessionWithResponse(t.Context(), apiclient.SessionCreate{Email: "ann@example.com", Password: password}))
	same(t, "from another address behind the proxy", other.StatusCode(), 201)
	change := must(c.ChangePasswordWithResponse(t.Context(), apiclient.PasswordChange{CurrentPassword: password, NewPassword: "a new password"}))
	wantCode(t, "a change of the password", change.ApplicationproblemJSON429, "too_many_attempts")
	f.clock.Advance(10 * time.Minute)
	f.signIn(t, password)
}

func TestChangeYourPassword(t *testing.T) {
	t.Parallel()
	f := newSignIn(t)
	cookie, csrf := f.signIn(t, password)
	c := f.with(t, "Cookie", cookie, "X-CSRF-Token", csrf)
	change := func(current, wanted string) *apiclient.ChangePasswordResponse {
		return must(c.ChangePasswordWithResponse(t.Context(), apiclient.PasswordChange{CurrentPassword: current, NewPassword: wanted}))
	}
	wantCode(t, "wrong password", change("wrong", "a new password").ApplicationproblemJSON401, "sign_in_failed")
	same(t, "too short", pointers(change(password, "short").ApplicationproblemJSON422), "/new_password")
	f.signIn(t, password)
	same(t, "change", change(password, "a new password").StatusCode(), 204)
	wantCode(t, "the session", must(c.GetSessionWithResponse(t.Context())).ApplicationproblemJSON401, "unauthenticated")
	wantCode(t, "the old password", f.try(t, "ann@example.com", password).ApplicationproblemJSON401, "sign_in_failed")
	f.signIn(t, "a new password")
}

func TestSignInWithoutADatabase(t *testing.T) {
	t.Parallel()
	f := newSignIn(t)
	cookie, _ := f.signIn(t, password)
	f.close()
	wantCode(t, "sign in", f.try(t, "ann@example.com", password).ApplicationproblemJSON503, "unavailable")
	wantCode(t, "a session", must(f.with(t, "Cookie", cookie).GetSessionWithResponse(t.Context())).ApplicationproblemJSON503, "unavailable")
}
