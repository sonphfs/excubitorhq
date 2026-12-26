// SPDX-License-Identifier: Apache-2.0

package httpapi_test

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/sonphfs/excubitorhq/internal/apiclient"
	"github.com/sonphfs/excubitorhq/internal/platform/token"
	"github.com/sonphfs/excubitorhq/internal/store"
)

// token creates an API token of the admin and returns it.
func (f *signInFixture) token(t *testing.T) *apiclient.NewApiToken {
	t.Helper()
	cookie, csrf := f.signIn(t, password)
	got := must(f.with(t, "Cookie", cookie, "X-CSRF-Token", csrf).CreateApiTokenWithResponse(t.Context(), apiclient.ApiTokenCreate{Name: "deploy script"}))
	if got.JSON201 == nil {
		t.Fatalf("create a token: %d %s", got.StatusCode(), got.Body)
	}
	same(t, "caching", got.HTTPResponse.Header.Get("Cache-Control"), "no-store")
	return got.JSON201
}

// AC-N8-09.
func TestAnAPITokenFromCreationToRevocation(t *testing.T) {
	t.Parallel()
	f := newSignIn(t)
	ctx := t.Context()
	created, spare := f.token(t), f.token(t)
	if !strings.HasPrefix(created.Token, "exc_api_") || !strings.HasPrefix(created.Token, created.Prefix) || created.Prefix == created.Token || created.Name != "deploy script" {
		t.Errorf("created %+v", created)
	}
	c := f.with(t, "Authorization", "Bearer "+created.Token)
	if team := create(t, c, "Core", nil); team.JSON201 == nil {
		t.Errorf("a change with a token, which needs no CSRF token: %d %s", team.StatusCode(), team.Body)
	}
	listed := must(c.ListApiTokensWithResponse(ctx, nil))
	want := []apiclient.ApiToken{
		{Id: created.Id, Name: created.Name, Prefix: created.Prefix, CreatedAt: at}, {Id: spare.Id, Name: spare.Name, Prefix: spare.Prefix, CreatedAt: at},
	}
	slices.SortFunc(want, func(a, b apiclient.ApiToken) int { return strings.Compare(a.Id.String(), b.Id.String()) })
	same(t, "listed", listed.JSON200.Items, want)
	if strings.Contains(string(listed.Body), created.Token) {
		t.Error("the list shows a token")
	}
	wantCode(t, "a token from a token", must(c.CreateApiTokenWithResponse(ctx, apiclient.ApiTokenCreate{Name: "x"})).ApplicationproblemJSON403, "session_required")
	wantCode(t, "the session of a token", must(c.GetSessionWithResponse(ctx)).ApplicationproblemJSON404, "not_found")

	same(t, "revoke", must(c.DeleteApiTokenWithResponse(ctx, created.Id)).StatusCode(), 204)
	wantCode(t, "the next request", must(c.ListTeamsWithResponse(ctx, nil)).ApplicationproblemJSON401, "unauthenticated")
	other := f.with(t, "Authorization", "Bearer "+spare.Token)
	same(t, "the other token", must(other.ListTeamsWithResponse(ctx, nil)).StatusCode(), 200)
	wantCode(t, "a second revocation", must(other.DeleteApiTokenWithResponse(ctx, created.Id)).ApplicationproblemJSON404, "not_found")
}

func TestATokenBelongsToItsUser(t *testing.T) {
	t.Parallel()
	f := newSignIn(t)
	ctx := t.Context()
	created := f.token(t)
	bob, err := f.store.CreateUser(ctx, store.Default.OrganizationID, store.User{Email: "bob@example.com", Name: "Bob", Role: "user", TimeZone: "UTC"}, at)
	if err != nil {
		t.Fatal(err)
	}
	raw, _, err := f.store.CreateAPIToken(ctx, store.Default.OrganizationID, bob.ID, "x", at)
	if err != nil {
		t.Fatal(err)
	}
	c := f.with(t, "Authorization", "Bearer "+raw)
	same(t, "tokens of bob", len(must(c.ListApiTokensWithResponse(ctx, nil)).JSON200.Items), 1)
	wantCode(t, "revoke that of ann", must(c.DeleteApiTokenWithResponse(ctx, created.Id)).ApplicationproblemJSON404, "not_found")
	if err := f.store.DeleteUser(ctx, store.Default.OrganizationID, bob.ID); err != nil {
		t.Fatal(err)
	}
	wantCode(t, "after bob has left", must(c.ListApiTokensWithResponse(ctx, nil)).ApplicationproblemJSON401, "unauthenticated")
}

// AC-N8-10 and AC-A1-09.
func TestWhatIsNoAPIToken(t *testing.T) {
	t.Parallel()
	f := newSignIn(t)
	good := f.token(t).Token
	cookie, _ := f.signIn(t, password)
	integration, _, err := f.store.CreateToken(t.Context(), store.Default.OrganizationID, store.Default.ID, at, nil)
	if err != nil {
		t.Fatal(err)
	}
	for what, header := range map[string]string{
		"an integration token": "Bearer " + integration, "an unknown token": "Bearer " + token.New(token.API), "half a token": "Bearer " + good[:20],
		"no scheme": good, "another scheme": "Basic " + good, "nothing": "Bearer ", "the value of a session": "Bearer " + strings.TrimPrefix(cookie, "__Host-excubitor_session="),
	} {
		c := f.with(t, "Authorization", header)
		wantCode(t, what, must(c.ListTeamsWithResponse(t.Context(), nil)).ApplicationproblemJSON401, "unauthenticated")
		// A valid session does not make up for it.
		both := f.with(t, "Authorization", header, "Cookie", cookie)
		wantCode(t, what+" with a session", must(both.ListTeamsWithResponse(t.Context(), nil)).ApplicationproblemJSON401, "unauthenticated")
	}
	request, err := http.NewRequestWithContext(context.Background(), http.MethodGet, f.url+"/teams?token="+good, nil)
	if err != nil {
		t.Fatal(err)
	}
	answer, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	_ = answer.Body.Close()
	same(t, "a token in the URL", answer.StatusCode, 401)
}
