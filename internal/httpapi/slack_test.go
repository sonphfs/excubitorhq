// SPDX-License-Identifier: Apache-2.0

package httpapi_test

import (
	"log/slog"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/sonphfs/excubitorhq/internal/apiclient"
	"github.com/sonphfs/excubitorhq/internal/httpapi"
	"github.com/sonphfs/excubitorhq/internal/store"
)

func TestASlackLinkCode(t *testing.T) {
	t.Parallel()
	f := newSignInWith(t, nil)
	cookie, csrf := f.signIn(t, password)
	ask := func() *apiclient.CreateSlackLinkCodeResponse {
		return must(f.with(t, "Cookie", cookie, "X-CSRF-Token", csrf).CreateSlackLinkCodeWithResponse(t.Context()))
	}
	wantCode(t, "without an app", ask().ApplicationproblemJSON409, "slack_not_configured")

	server := httptest.NewServer(httpapi.New(httpapi.Config{
		Store: f.store, Clock: f.clock, Logger: slog.New(slog.NewTextHandler(f.log, nil)), Authenticate: httpapi.Authenticate(f.store, f.clock), Slack: true,
	}))
	t.Cleanup(server.Close)
	f.url = server.URL + "/v1"
	answer := ask()
	if answer.JSON201 == nil {
		t.Fatalf("%d %s", answer.StatusCode(), answer.Body)
	}
	got := answer.JSON201
	same(t, "Cache-Control", answer.HTTPResponse.Header.Get("Cache-Control"), "no-store")
	same(t, "the end", got.ExpiresAt.UTC(), at.Add(15*time.Minute))
	same(t, "the command", got.Command, "/excubitor link "+got.Code)
	if _, err := f.store.LinkChatAccount(t.Context(), store.Default.OrganizationID, got.Code, store.ChatAccount{Provider: "telegram", ID: "5"}, at); err == nil {
		t.Error("the code links a Telegram account")
	}
	user, err := f.store.LinkChatAccount(t.Context(), store.Default.OrganizationID, got.Code, store.ChatAccount{Provider: "slack", ID: "U5"}, at)
	if err != nil || user.ID != f.admin.ID {
		t.Errorf("the code belongs to %+v, %v", user, err)
	}

	raw, _, err := f.store.CreateAPIToken(t.Context(), store.Default.OrganizationID, f.admin.ID, "x", at)
	if err != nil {
		t.Fatal(err)
	}
	wantCode(t, "with an API token", must(f.with(t, "Authorization", "Bearer "+raw).CreateSlackLinkCodeWithResponse(t.Context())).ApplicationproblemJSON403, "session_required")
}
