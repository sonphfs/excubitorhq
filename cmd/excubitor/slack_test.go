// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/sonphfs/excubitorhq/internal/app/config"
	"github.com/sonphfs/excubitorhq/internal/chat"
	"github.com/sonphfs/excubitorhq/internal/clock"
	"github.com/sonphfs/excubitorhq/internal/escalation"
	"github.com/sonphfs/excubitorhq/internal/notify/slack/fakeslack"
	"github.com/sonphfs/excubitorhq/internal/platform/db/dbtest"
	"github.com/sonphfs/excubitorhq/internal/store"
)

// These look like the tokens of Slack and are none.
const (
	slackBotToken = "xoxb-made-up-bot" //nolint:gosec // see above
	slackAppToken = "xapp-made-up-app" //nolint:gosec // see above
	slackSecret   = "made-up-signing-secret-of-slack"
)

func startSlack(t *testing.T) (*fakeslack.Server, string) {
	t.Helper()
	fake := fakeslack.New(clock.NewSystem())
	server := httptest.NewServer(fake)
	t.Cleanup(server.Close)
	return fake, server.URL + "/api/"
}

// EXC-317 on the real program, without Telegram: a person links their Slack
// account, is paged there and acknowledges, over Socket Mode and over HTTP.
func TestAnAckThroughSlack(t *testing.T) {
	t.Parallel()
	for name, mode := range map[string]string{"socket": config.SlackAppToken + "=" + slackAppToken, "http": config.SlackSecret + "=" + slackSecret} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			fake, api := startSlack(t)
			databaseURL := dbtest.New(t)
			server := startServer(t, databaseURL, "http://127.0.0.1:1", "ingest,engine,notifier,api", config.TelegramBotToken+"=", config.TelegramChatID+"=",
				config.SlackBotToken+"="+slackBotToken, config.SlackChannelID+"=C0ALERTS", config.SlackAPI+"="+api, mode)
			pool := dbtest.Open(t, databaseURL)
			s, system, org := store.New(pool), clock.NewSystem(), store.Default.OrganizationID
			now := system.Now()

			// do returns what only the person sees.
			do := func(a fakeslack.Action) string {
				t.Helper()
				if name == "socket" {
					shown, err := fake.Deliver(t.Context(), a)
					if err != nil {
						t.Fatal(err)
					}
					if shown == nil {
						return ""
					}
					return shown.Text
				}
				r, err := a.Signed(t.Context(), "http://"+server.api+chat.SlackPath, slackSecret, system.Now())
				if err != nil {
					t.Fatal(err)
				}
				answer, err := http.DefaultClient.Do(r)
				if err != nil {
					t.Fatal(err)
				}
				defer answer.Body.Close()
				body, err := io.ReadAll(answer.Body)
				if err != nil || answer.StatusCode != http.StatusOK {
					t.Fatalf("status %d, %s, %v", answer.StatusCode, body, err)
				}
				return string(body)
			}
			if name == "socket" {
				waitUntil(t, "the server is connected", func() bool { return fake.Connections() == 1 })
				waitUntil(t, "the metrics say so", func() bool {
					_, body := get(t, "http://"+server.internal+"/metrics")
					return strings.Contains(body, "excubitor_chat_slack_connected 1\n")
				})
			}

			user, err := s.CreateUser(t.Context(), org, store.User{Email: "ann@example.com", Name: "Ann", Role: "user", TimeZone: "UTC"}, now)
			if err != nil {
				t.Fatal(err)
			}
			code, err := s.CreateLinkCode(t.Context(), org, user.ID, "slack", now, now.Add(time.Hour))
			if err != nil {
				t.Fatal(err)
			}
			if got := do(fakeslack.Command("U5", "ann", "link "+code)); !strings.Contains(got, "Linked to Ann. ") {
				t.Fatalf("answer %q", got)
			}

			// Without a policy the channel of the server gets the alert.
			server.sendAlert(t, `{"title":"Nobody owns this"}`)
			waitUntil(t, "the channel has the alert", func() bool { return len(fake.Messages()) == 1 })
			if m := fake.Messages()[0]; m.Channel != "C0ALERTS" || !strings.Contains(m.Shown.Text, "Nobody owns this") {
				t.Errorf("message %+v", m)
			}

			team, err := s.CreateTeam(t.Context(), org, "Core", now)
			if err != nil {
				t.Fatal(err)
			}
			policy, err := s.CreatePolicy(t.Context(), org, store.Policy{TeamID: team.ID, Name: "P", Policy: escalation.Policy{
				Steps: []escalation.Step{{Kind: escalation.User, TargetID: user.ID, Wait: time.Minute}},
			}}, now)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := pool.Exec(t.Context(), "UPDATE integration SET escalation_policy_id = $1", policy.ID); err != nil {
				t.Fatal(err)
			}
			server.sendAlert(t, `{"title":"Disk is full"}`)
			waitUntil(t, "Ann is paged", func() bool { return len(fake.Messages()) == 2 })
			page := fake.Messages()[1]
			if page.Channel != fakeslack.DirectMessage("U5") || len(page.Shown.Buttons) != 3 {
				t.Fatalf("page %+v", page)
			}
			do(fake.Press("U6", page, page.Shown.Buttons[0].Value)) // a stranger
			do(fake.Press("U5", page, page.Shown.Buttons[0].Value))
			waitUntil(t, "the message says who has it", func() bool { return strings.HasPrefix(fake.Messages()[1].Shown.Text, "ACKNOWLEDGED by Ann at ") })
			waitUntil(t, "both have an answer", func() bool { return len(fake.Calls("chat.postEphemeral")) == 2 })
			for _, answer := range fake.Calls("chat.postEphemeral") {
				want := map[string]string{"U5": "Acknowledged.", "U6": "Your Slack account is not linked"}[answer.Form.Get("user")]
				if !strings.HasPrefix(answer.Shown.Text, want) {
					t.Errorf("%s is told %q", answer.Form.Get("user"), answer.Shown.Text)
				}
			}

			// Ann also has an account on a channel that this server lacks.
			if code, err = s.CreateLinkCode(t.Context(), org, user.ID, "telegram", now, now.Add(time.Hour)); err != nil {
				t.Fatal(err)
			}
			if _, err := s.LinkChatAccount(t.Context(), org, code, store.ChatAccount{Provider: "telegram", ID: "5"}, now); err != nil {
				t.Fatal(err)
			}
			server.sendAlert(t, `{"title":"Disk is slow"}`)
			waitUntil(t, "Ann is paged in Slack", func() bool { return len(fake.Messages()) == 3 })
			waitUntil(t, "the other page fails visibly", func() bool {
				var reason string
				err := pool.QueryRow(t.Context(), "SELECT coalesce(min(error), '') FROM notification_attempt WHERE channel = 'telegram'").Scan(&reason)
				return err == nil && reason == "the channel is not configured in this process"
			})
		})
	}
}

func TestATestPageThroughSlack(t *testing.T) {
	t.Parallel()
	fake, api := startSlack(t)
	databaseURL := dbtest.New(t)
	s, org, now := store.New(dbtest.Open(t, databaseURL)), store.Default.OrganizationID, clock.NewSystem().Now()
	settings := map[string]string{config.DatabaseURL: databaseURL, config.MasterKey: masterKey, config.SlackAPI: api}
	if err := s.EnsureDefault(t.Context(), "generic", now); err != nil {
		t.Fatal(err)
	}
	page := func(want int) (output, problem string) {
		t.Helper()
		var stdout, stderr bytes.Buffer
		if got := runTestPage(t.Context(), []string{"-email", "ann@example.com", "-channel", "slack"}, func(name string) string { return settings[name] }, &stdout, &stderr); got != want {
			t.Fatalf("exit %d, want %d: %s", got, want, stderr.String())
		}
		return stdout.String(), stderr.String()
	}
	if _, problem := page(exitUsage); !strings.Contains(problem, config.SlackBotToken) {
		t.Errorf("without a token: %s", problem)
	}
	settings[config.SlackBotToken] = slackBotToken
	user, err := s.CreateUser(t.Context(), org, store.User{Email: "ann@example.com", Name: "Ann", Role: "user", TimeZone: "UTC"}, now)
	if err != nil {
		t.Fatal(err)
	}
	if _, problem := page(exitFailure); !strings.Contains(problem, "no Slack account is linked") {
		t.Errorf("without an account: %s", problem)
	}
	code, err := s.CreateLinkCode(t.Context(), org, user.ID, "slack", now, now.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.LinkChatAccount(t.Context(), org, code, store.ChatAccount{Provider: "slack", ID: "U5"}, now); err != nil {
		t.Fatal(err)
	}
	if out, _ := page(exitOK); out != "Test page for Ann sent through slack. Messages: 1.\n" {
		t.Errorf("output %q", out)
	}
	if got := fake.Messages(); len(got) != 1 || !strings.HasPrefix(got[0].Shown.Text, "TEST\n") {
		t.Errorf("messages %+v", got)
	}
}
