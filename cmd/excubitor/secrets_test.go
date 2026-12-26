// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/sonphfs/excubitorhq/internal/app/config"
	"github.com/sonphfs/excubitorhq/internal/app/ingest"
	"github.com/sonphfs/excubitorhq/internal/clock"
	"github.com/sonphfs/excubitorhq/internal/notify/telegram/faketelegram"
	"github.com/sonphfs/excubitorhq/internal/platform/db/dbtest"
	"github.com/sonphfs/excubitorhq/internal/platform/secret"
	"github.com/sonphfs/excubitorhq/internal/platform/token"
	"github.com/sonphfs/excubitorhq/internal/store"
)

// AC-N16-04: uses every kind of secret on the real program, also in requests
// that fail, with the most talkative log. That none is logged is checked by
// startServer, and that none is stored by dbtest, as in every other test.
//
// AC-N8-11.
func TestNoSecretIsStoredOrLogged(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	fake, telegram := startTelegram(t)
	url := dbtest.New(t)

	admin := func(args ...string) (password string) {
		t.Helper()
		var out bytes.Buffer
		code := run(ctx, append([]string{"admin"}, args...), func(name string) string { return map[string]string{config.DatabaseURL: url}[name] }, &out, &out)
		_, rest, _ := strings.Cut(out.String(), "ann@example.com: ")
		password, _, found := strings.Cut(rest, "\n")
		if code != exitOK || !found || dbtest.FindSecret(password) == "" {
			t.Fatalf("admin %v: %d, %s", args, code, out.String())
		}
		return password
	}
	first := admin("create", "-email", "ann@example.com", "-name", "Ann")
	password := admin("reset-password", "-email", "ann@example.com")

	s := startServer(t, url, telegram, "ingest,engine,notifier,api", config.LogLevel+"=debug")
	keys, err := secret.ParseKeys(masterKey, "")
	if err != nil {
		t.Fatal(err)
	}
	now := clock.NewSystem().Now()
	if err := store.New(dbtest.Open(t, url)).SetSecret(ctx, keys, store.Default.OrganizationID, "bot", []byte(botToken), now); err != nil {
		t.Fatal(err)
	}

	// call sends a request, checks the status, and returns the cookie and the
	// answer.
	call := func(address, path, body string, want int, headers ...string) (cookie string, answer map[string]any) {
		t.Helper()
		request, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://"+address+path, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		request.Header.Set("Content-Type", "application/json")
		for i := 0; i < len(headers); i += 2 {
			request.Header.Set(headers[i], headers[i+1])
		}
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		_ = json.NewDecoder(response.Body).Decode(&answer) // some have no body
		if response.StatusCode != want {
			t.Fatalf("POST %s: %d %v, want %d", path, response.StatusCode, answer, want)
		}
		cookie, _, _ = strings.Cut(response.Header.Get("Set-Cookie"), ";")
		return cookie, answer
	}
	text := func(answer map[string]any, name string) string {
		t.Helper()
		value, _ := answer[name].(string)
		if dbtest.FindSecret(value) == "" {
			t.Fatalf("%s is %q, which the check would not find", name, value)
		}
		return value
	}
	signIn := func(password string, want int) (cookie string, answer map[string]any) {
		t.Helper()
		return call(s.api, "/v1/session", `{"email":"ann@example.com","password":"`+password+`"}`, want)
	}

	// Passwords and sessions.
	signIn(first, http.StatusUnauthorized)
	call(s.api, "/v1/session", `{"email":"ann@example.com","password":["`+password+`"]}`, http.StatusBadRequest)
	call(s.api, "/v1/session", `{"password":"`+password+`" "`, http.StatusBadRequest)
	cookie, session := signIn(password, http.StatusCreated)
	if dbtest.FindSecret(cookie) == "" {
		t.Fatalf("the check would not find the cookie %q", cookie)
	}
	csrf, _ := session["csrf_token"].(string)
	signedIn := []string{"Cookie", cookie, "X-CSRF-Token", csrf}
	call(s.api, "/v1/teams", `{"name":"Core"}`, http.StatusForbidden, "Cookie", cookie)

	// Tokens.
	_, answer := call(s.api, "/v1/api_tokens", `{"name":"script"}`, http.StatusCreated, signedIn...)
	api := text(answer, "token")
	call(s.api, "/v1/teams", `{"name":"Core"}`, http.StatusCreated, "Authorization", "Bearer "+api, "Idempotency-Key", "one")
	call(s.api, "/v1/teams?token="+api, `{"name":`, http.StatusBadRequest, "Authorization", "Bearer "+api)
	_, answer = call(s.api, "/v1/integrations/"+store.Default.ID+"/tokens", `{}`, http.StatusCreated, "Authorization", "Bearer "+api)
	integration := text(answer, "token")
	call(s.address, ingest.Path+"generic", `{"title":"by header"}`, http.StatusAccepted, "Authorization", "Bearer "+integration)
	call(s.address, ingest.Path+"generic/"+integration, `{"title":"by address"}`, http.StatusAccepted)
	call(s.address, ingest.Path+"generic/"+integration, `{"title":`+strings.Repeat("[", 200), http.StatusBadRequest)
	call(s.address, ingest.Path+"generic/"+token.New(token.Integration), `{}`, http.StatusUnauthorized)

	// Telegram has the token of the bot in every address, also in one that fails.
	fake.Inject(faketelegram.Fault{NoAnswer: true})
	fake.Inject(faketelegram.Fault{Status: http.StatusBadGateway})
	_, answer = call(s.api, "/v1/telegram_link_codes", "", http.StatusCreated, signedIn...)
	fake.Write(5, "ann", "/start "+text(answer, "code"))
	waitUntil(t, "the account is linked", func() bool {
		return slices.ContainsFunc(requestsOf(fake, "sendMessage"), func(r faketelegram.Request) bool {
			return r.Status == http.StatusOK && strings.Contains(string(r.Body), "Linked to Ann")
		})
	})
	waitUntil(t, "the alerts are sent", func() bool {
		sent := 0
		for _, r := range requestsOf(fake, "sendMessage") {
			if r.Status == http.StatusOK && (strings.Contains(string(r.Body), "by header") || strings.Contains(string(r.Body), "by address")) {
				sent++
			}
		}
		return sent == 2
	})

	s.terminate(t)
	if s.lines < 10 {
		t.Errorf("only %d lines were logged", s.lines)
	}
}
