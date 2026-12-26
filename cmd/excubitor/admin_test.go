// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sonphfs/excubitorhq/internal/apiclient"
	"github.com/sonphfs/excubitorhq/internal/app/config"
	"github.com/sonphfs/excubitorhq/internal/auth"
	"github.com/sonphfs/excubitorhq/internal/notify/telegram/faketelegram"
	"github.com/sonphfs/excubitorhq/internal/platform/db/dbtest"
	"github.com/sonphfs/excubitorhq/internal/store"
)

func TestTheFirstAdmin(t *testing.T) {
	t.Parallel()
	url := dbtest.New(t)
	s := store.New(dbtest.Open(t, url))
	admin := func(want int, args ...string) (stdout, stderr string) {
		t.Helper()
		var out, problems strings.Builder
		getenv := func(name string) string { return map[string]string{config.DatabaseURL: url}[name] }
		if code := run(t.Context(), append([]string{"admin"}, args...), getenv, &out, &problems); code != want {
			t.Fatalf("%q: exit code %d, want %d: %s", args, code, want, problems.String())
		}
		return out.String(), problems.String()
	}
	stored := func() (id, hash string) {
		t.Helper()
		id, hash, err := s.Password(t.Context(), store.Default.OrganizationID, "ann@example.com")
		if err != nil {
			t.Fatal(err)
		}
		return id, hash
	}
	fits := func(output, hash string) bool {
		t.Helper()
		found := regexp.MustCompile(`^Password of ann@example\.com: (\S{26})\nIt is not shown again\.\n$`).FindStringSubmatch(output)
		if found == nil {
			t.Fatalf("output %q", output)
		}
		ok, err := auth.CheckPassword(t.Context(), found[1], hash)
		if err != nil {
			t.Fatal(err)
		}
		return ok
	}

	if id, hash := stored(); id != "" || hash != "" {
		t.Fatal("a new installation has an account")
	}
	first, _ := admin(exitOK, "create", "-email", "Ann@Example.com", "-name", "Ann")
	id, hash := stored()
	if !fits(first, hash) {
		t.Error("the printed password does not work")
	}
	if user, err := s.User(t.Context(), store.Default.OrganizationID, id); err != nil || user.Role != "admin" || user.TimeZone != "UTC" {
		t.Errorf("%+v, %v", user, err)
	}
	if _, problem := admin(exitFailure, "create", "-email", "ann@example.com", "-name", "Eve"); !strings.Contains(problem, "exists already") {
		t.Error(problem)
	}
	if _, again := stored(); again != hash {
		t.Error("a second create has changed the password")
	}

	now := time.Date(2027, 1, 4, 9, 0, 0, 0, time.UTC)
	session, err := s.CreateSession(t.Context(), store.Default.OrganizationID, id, hash, now, now.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	second, _ := admin(exitOK, "reset-password", "-email", "ann@example.com")
	if _, hash := stored(); !fits(second, hash) || fits(first, hash) {
		t.Error("the new password must work, and the old one must not")
	}
	if _, err := s.UserOfSession(t.Context(), session, now); err == nil {
		t.Error("a session has survived the new password")
	}
	if _, problem := admin(exitFailure, "reset-password", "-email", "eve@example.com"); !strings.Contains(problem, "does not exist") {
		t.Error(problem)
	}

	for _, args := range [][]string{
		{},
		{"delete"},
		{"create"},
		{"create", "-email", "ann"},
		{"create", "-email", "a@example.com"},
		{"reset-password"},
		{"create", "-email", "a@example.com", "-name", "A", "-time-zone", "Mars"},
		{"create", "-email", "a@example.com", "-name", "A", "x"},
	} {
		if out, _ := admin(exitUsage, args...); out != "" {
			t.Errorf("%q printed %q", args, out)
		}
	}
}

// The way of a new installation: create the admin, sign in, and route the
// alerts of the server to a person.
func TestTheAPIOfARunningServer(t *testing.T) {
	t.Parallel()
	url := dbtest.New(t)
	fake, telegramURL := startTelegram(t)
	s := startServer(t, url, telegramURL, "ingest,api")
	var out strings.Builder
	getenv := func(name string) string { return map[string]string{config.DatabaseURL: url}[name] }
	if code := run(t.Context(), []string{"admin", "create", "-email", "ann@example.com", "-name", "Ann"}, getenv, &out, io.Discard); code != exitOK {
		t.Fatalf("exit code %d", code)
	}
	password := strings.Fields(out.String())[3]

	var headers []string
	client, err := apiclient.NewClientWithResponses("http://"+s.api+"/v1", apiclient.WithRequestEditorFn(func(_ context.Context, r *http.Request) error {
		for i := 0; i < len(headers); i += 2 {
			r.Header.Set(headers[i], headers[i+1])
		}
		return nil
	}))
	if err != nil {
		t.Fatal(err)
	}
	if got, err := client.ListIntegrationsWithResponse(t.Context(), nil); err != nil || got.StatusCode() != http.StatusUnauthorized {
		t.Fatalf("without a sign-in: %v, %v", got, err)
	}
	session, err := client.CreateSessionWithResponse(t.Context(), apiclient.SessionCreate{Email: "ann@example.com", Password: password})
	if err != nil || session.JSON201 == nil {
		t.Fatalf("sign in: %v", err)
	}
	cookie, _, _ := strings.Cut(session.HTTPResponse.Header.Get("Set-Cookie"), ";")
	headers = []string{"Cookie", cookie, "X-CSRF-Token", session.JSON201.CsrfToken}
	created, err := client.CreateApiTokenWithResponse(t.Context(), apiclient.ApiTokenCreate{Name: "setup"})
	if err != nil || created.JSON201 == nil {
		t.Fatalf("create a token: %v", err)
	}
	link, err := client.CreateTelegramLinkCodeWithResponse(t.Context())
	if err != nil || link.JSON201 == nil || link.JSON201.Url == nil {
		t.Fatalf("a code for Telegram: %v, %v", link, err)
	}
	fake.Write(5, "ann", "/start "+link.JSON201.Code)
	waitUntil(t, "the bot answers", func() bool {
		return slices.ContainsFunc(fake.Requests(), func(r faketelegram.Request) bool { return strings.Contains(string(r.Body), "Linked to Ann.") })
	})
	headers = []string{"Authorization", "Bearer " + created.JSON201.Token}
	list, err := client.ListIntegrationsWithResponse(t.Context(), nil)
	if err != nil || list.JSON200 == nil || len(list.JSON200.Items) != 1 {
		t.Fatalf("the integrations: %v", err)
	}
	if status, _ := get(t, "http://"+s.address+"/v1/teams"); status != http.StatusNotFound {
		t.Errorf("the listener for alert sources answers for the API: %d", status)
	}
	s.terminate(t)

	// The standard output holds nothing but the audit records.
	var actions []string
	lines := json.NewDecoder(strings.NewReader(s.audit.String()))
	for lines.More() {
		var line struct{ Msg, Action string }
		if err := lines.Decode(&line); err != nil || line.Msg != "audit" {
			t.Fatalf("%+v, %v in %s", line, err, s.audit.String())
		}
		actions = append(actions, line.Action)
	}
	if want := []string{"createSession", "createApiToken", "createTelegramLinkCode"}; !slices.Equal(actions, want) {
		t.Errorf("audit records of %q, want %q", actions, want)
	}
	if secret := dbtest.FindSecret(requestID.ReplaceAllString(s.audit.String(), "")); secret != "" {
		t.Errorf("an audit record holds a secret: %q", secret)
	}
}
