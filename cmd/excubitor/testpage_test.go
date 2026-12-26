// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sonphfs/excubitorhq/internal/app/config"
	"github.com/sonphfs/excubitorhq/internal/clock"
	"github.com/sonphfs/excubitorhq/internal/notify/email/fakesmtp"
	"github.com/sonphfs/excubitorhq/internal/notify/telegram/faketelegram"
	"github.com/sonphfs/excubitorhq/internal/platform/db/dbtest"
	"github.com/sonphfs/excubitorhq/internal/store"
)

// sendLog reads the log of sends, the oldest first.
const sendLog = `SELECT coalesce(string_agg(
		concat_ws(' ', CASE WHEN is_test THEN 'test' ELSE 'page' END, channel, attempt_number, outcome, error), E'\n' ORDER BY id), '')
	FROM notification_attempt`

// AC-N11-01, 02, 04 and 06.
func TestTestPage(t *testing.T) {
	t.Parallel()
	fake, telegramURL := startTelegram(t)
	mails := fakesmtp.New(t, fakesmtp.Options{})
	url := dbtest.New(t)
	pool := dbtest.Open(t, url)
	s, org, now := store.New(pool), store.Default.OrganizationID, clock.NewSystem().Now()
	if err := s.EnsureDefault(t.Context(), "generic", now); err != nil {
		t.Fatal(err)
	}
	const secret = "1:a-made-up-secret" //nolint:gosec // not a real token
	settings := map[string]string{
		config.DatabaseURL: url, config.MasterKey: masterKey, config.TelegramAPI: telegramURL, config.TelegramBotToken: secret,
		config.SMTPAddress: mails.Address, config.SMTPSecurity: "none", config.SMTPFrom: "pager@example.org",
	}
	logged := func() (log string) {
		t.Helper()
		if err := pool.QueryRow(t.Context(), sendLog).Scan(&log); err != nil {
			t.Fatal(err)
		}
		return log
	}
	page := func(want int, args ...string) (stdout, stderr string) {
		t.Helper()
		var out, problems strings.Builder
		if code := run(t.Context(), append([]string{"test-page"}, args...), func(name string) string { return settings[name] }, &out, &problems); code != want {
			t.Fatalf("%q: exit code %d, want %d: %s", args, code, want, problems.String())
		}
		return out.String(), problems.String()
	}

	if _, problem := page(exitFailure, "-email", "ann@example.com"); !strings.Contains(problem, "does not exist") {
		t.Errorf("nobody has the address: %s", problem)
	}
	user, err := s.CreateUser(t.Context(), org, store.User{Email: "ann@example.com", Name: "Ann", Role: "user", TimeZone: "UTC"}, now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddEmail(t.Context(), org, user.ID, "ann@home.example", false, now); err != nil {
		t.Fatal(err)
	}
	for _, channel := range []string{"telegram", "email"} { // the address is not verified
		if _, problem := page(exitFailure, "-email", "ann@example.com", "-channel", channel); !strings.Contains(problem, "the channel "+channel) {
			t.Errorf("Ann has no way to be reached through %s: %s", channel, problem)
		}
	}
	if len(fake.Requests()) != 0 || len(mails.Mails()) != 0 || logged() != "" {
		t.Fatal("something was sent to a person without a channel")
	}

	link(t, s, user.ID, "5")
	if _, err := pool.Exec(t.Context(), "UPDATE contact_method SET verified_at = created_at"); err != nil {
		t.Fatal(err)
	}
	if out, _ := page(exitOK, "-email", "Ann@Example.com"); out != "Test page for Ann sent through telegram. Messages: 1.\n" {
		t.Errorf("output %q", out)
	}
	messages := requestsOf(fake, "sendMessage")
	if len(messages) != 1 || !strings.Contains(string(messages[0].Body), `"5"`) || !strings.HasPrefix(messages[0].Shown.Text, "TEST\n") {
		t.Errorf("messages %+v", messages)
	}
	page(exitOK, "-email", "ann@example.com", "-channel", "email")
	if got := mails.Mails(); len(got) != 1 || got[0].To != "ann@home.example" || got[0].Subject != "[TEST] Test page for Ann" {
		t.Errorf("mails %+v", got)
	}
	fake.Inject(faketelegram.Fault{Status: 403, Times: 1})
	if out, problem := page(exitFailure, "-email", "ann@example.com"); out != "" || !strings.Contains(problem, "403") {
		t.Errorf("Ann has blocked the bot: %q, %q", out, problem)
	}
	settings[config.TelegramAPI] = "http://127.0.0.1:1"
	if _, problem := page(exitFailure, "-email", "ann@example.com"); strings.Contains(problem, "a-made-up-secret") {
		t.Errorf("the output has the token: %s", problem)
	}

	log := strings.Split(logged(), "\n")
	if len(log) != 4 || log[0] != "test telegram 1 accepted" || log[1] != "test email 1 accepted" ||
		!strings.HasPrefix(log[2], "test telegram 1 permanent_failure ") || !strings.HasPrefix(log[3], "test telegram 1 temporary_failure ") {
		t.Errorf("log of sends %q", log)
	}
	if strings.Contains(strings.Join(log, "\n"), "a-made-up-secret") {
		t.Errorf("the log has the token: %q", log)
	}
	var groups, notifications int
	if err := pool.QueryRow(t.Context(), "SELECT (SELECT count(*) FROM alert_group), (SELECT count(*) FROM notification)").Scan(&groups, &notifications); err != nil || groups+notifications != 0 {
		t.Errorf("%d alert groups and %d notifications, want none: %v", groups, notifications, err)
	}
	if _, err := pool.Exec(t.Context(), "DELETE FROM notification_attempt"); err == nil {
		t.Error("the log can be changed")
	}

	page(exitUsage)
	page(exitUsage, "-email", "ann@example.com", "-channel", "pigeon")
	page(exitUsage, "-email", "ann@example.com", "now")
	delete(settings, config.TelegramBotToken)
	delete(settings, config.SMTPAddress)
	for channel, variable := range map[string]string{"telegram": config.TelegramBotToken, "email": config.SMTPAddress} {
		if _, problem := page(exitUsage, "-email", "ann@example.com", "-channel", channel); !strings.Contains(problem, variable) {
			t.Errorf("%s is not configured: %s", channel, problem)
		}
	}
}

// AC-N11-03 and 05: each try to send a real page is in the log.
func TestTheLogHasEachTry(t *testing.T) {
	t.Parallel()
	fake, telegramURL := startTelegram(t)
	url := dbtest.New(t)
	pool := dbtest.Open(t, url)
	fake.Inject(faketelegram.Fault{Status: 502, Times: 2})
	server := startServer(t, url, telegramURL, "ingest,engine,notifier")
	server.sendAlert(t, `{"title":"Disk is full"}`)
	var log []string
	waitUntil(t, "the page is sent at the third try", func() bool {
		var lines string
		if err := pool.QueryRow(t.Context(), sendLog).Scan(&lines); err != nil {
			t.Fatal(err)
		}
		log = strings.Split(lines, "\n")
		return slices.Contains(log, "page telegram 3 accepted")
	})
	if len(log) != 3 || !strings.HasPrefix(log[0], "page telegram 1 temporary_failure ") || !strings.HasPrefix(log[1], "page telegram 2 temporary_failure ") {
		t.Errorf("log of sends %q", log)
	}
}

func link(t *testing.T, s *store.Store, userID, account string) {
	t.Helper()
	ctx, org, now := context.WithoutCancel(t.Context()), store.Default.OrganizationID, clock.NewSystem().Now()
	code, err := s.CreateLinkCode(ctx, org, userID, "telegram", now, now.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.LinkChatAccount(ctx, org, code, store.ChatAccount{Provider: "telegram", ID: account}, now); err != nil {
		t.Fatal(err)
	}
}
