// SPDX-License-Identifier: Apache-2.0

// Package smoke tests an installation from the outside: a real Alertmanager
// sends alerts, and a fake Telegram shows what people get. "make smoke" runs
// it (docs/testing.md).
package smoke

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sonphfs/excubitorhq/internal/apiclient"
	"github.com/sonphfs/excubitorhq/internal/clock"
)

const (
	// limit is the promise of milestone M1a, from the alert in Alertmanager to
	// the message in Telegram (AC-B6-01).
	limit = 10 * time.Second
	// wait is the shortest wait of an escalation step.
	wait = time.Minute

	annChat, benChat, teamChat = "1001", "1002", "-1003"
)

var system = clock.NewSystem()

// docker runs a command of Docker Compose. smoke.sh sets the files and the
// name of the project in the environment.
func docker(t *testing.T, args ...string) string {
	t.Helper()
	return run(t, append([]string{"compose"}, args...)...)
}

// run runs a command of Docker.
func run(t *testing.T, args ...string) string {
	t.Helper()
	command := exec.CommandContext(t.Context(), "docker", args...) //nolint:gosec // the arguments are in this package
	var stderr strings.Builder
	command.Stderr = &stderr
	out, err := command.Output()
	if err != nil {
		t.Fatalf("docker %s: %v\n%s", strings.Join(args[:min(2, len(args))], " "), err, stderr.String())
	}
	return strings.TrimSpace(string(out))
}

// call sends JSON and returns the body of a successful answer.
func call(ctx context.Context, method, url string, body any) ([]byte, error) {
	content, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	request, err := http.NewRequestWithContext(ctx, method, url, bytes.NewReader(content))
	if err != nil {
		return nil, err
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	answer, err := io.ReadAll(response.Body)
	if err == nil && response.StatusCode >= 300 {
		err = fmt.Errorf("%s %s: status %d: %s", method, url, response.StatusCode, answer)
	}
	return answer, err
}

// waitUntil returns how long it took.
func waitUntil(t *testing.T, what string, atMost time.Duration, done func() bool) time.Duration {
	t.Helper()
	began := system.Now()
	ctx, cancel := context.WithTimeout(t.Context(), atMost)
	defer cancel()
	for !done() {
		if system.Sleep(ctx, 100*time.Millisecond) != nil {
			t.Fatalf("after %v still not: %s", atMost, what)
		}
	}
	took := system.Now().Sub(began)
	t.Logf("%6.2f s: %s", took.Seconds(), what)
	return took
}

type created[T any] interface {
	GetJSON201() *T
	GetBody() []byte
}

// must returns the new thing out of an answer of the API.
func must[T any](t *testing.T) func(answer created[T], err error) *T {
	return func(answer created[T], err error) *T {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		if answer.GetJSON201() == nil {
			t.Fatalf("the API refuses: %s", answer.GetBody())
		}
		return answer.GetJSON201()
	}
}

// telegram is the control API of the fake.
type telegram struct{ url string }

type button struct {
	Text string `json:"text"`
	Data string `json:"callback_data"`
}

type message struct {
	id     int
	method string
	status int
	at     time.Time
	from   string // the address of the server
	chat   string
	text   string // as people see it, or the answer to a press
	edits  int    // the ID of the message that it changes
	rows   [][]button
}

// failures counts the messages that Telegram has not answered with success.
func (f telegram) failures(t *testing.T) (count int) {
	t.Helper()
	for _, m := range f.calls(t, "sendMessage") {
		if m.status != http.StatusOK {
			count++
		}
	}
	return count
}

// messages returns the calls of a method that Telegram accepted, oldest
// first.
func (f telegram) messages(t *testing.T, method string) []message {
	t.Helper()
	return slices.DeleteFunc(f.calls(t, method), func(m message) bool { return m.status != http.StatusOK })
}

func (f telegram) calls(t *testing.T, method string) (found []message) {
	t.Helper()
	content, err := call(t.Context(), http.MethodGet, f.url+"/_control/requests", nil)
	if err != nil {
		t.Fatal(err)
	}
	var requests []struct {
		Method string
		At     time.Time `json:"received_at"`
		Status int
		From   string
		Shown  *struct{ Text string }
		Body   struct {
			ChatID    any    `json:"chat_id"`
			MessageID int    `json:"message_id"`
			Text      string `json:"text"`
			Markup    struct {
				Rows [][]button `json:"inline_keyboard"`
			} `json:"reply_markup"`
		}
	}
	if err := json.Unmarshal(content, &requests); err != nil {
		t.Fatal(err)
	}
	sent := 0
	for _, r := range requests {
		m := message{method: r.Method, status: r.Status, at: r.At, from: r.From, chat: fmt.Sprint(r.Body.ChatID), text: r.Body.Text, edits: r.Body.MessageID, rows: r.Body.Markup.Rows}
		if r.Shown != nil {
			m.text = r.Shown.Text
		}
		if r.Method == "sendMessage" && r.Status == http.StatusOK {
			sent++ // the fake counts the same way
			m.id = sent
		}
		if r.Method == method {
			found = append(found, m)
		}
	}
	return found
}

// to returns the messages to a chat that have a text in them.
func (f telegram) to(t *testing.T, chat, text string) []message {
	t.Helper()
	return slices.DeleteFunc(f.messages(t, "sendMessage"), func(m message) bool {
		return m.chat != chat || !strings.Contains(m.text, text)
	})
}

// press presses a button of a message, and waits for the answer.
func (f telegram) press(t *testing.T, from int, m message, label, answer string) {
	t.Helper()
	data := ""
	for _, b := range slices.Concat(m.rows...) {
		if b.Text == label {
			data = b.Data
		}
	}
	if data == "" {
		t.Fatalf("the message has no button %s: %+v", label, m)
	}
	before := len(f.messages(t, "answerCallbackQuery"))
	if _, err := call(t.Context(), http.MethodPost, f.url+"/_control/presses", map[string]any{"from": from, "chat_id": from, "message_id": m.id, "data": data}); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, "the press on "+label+" is answered", limit, func() bool { return len(f.messages(t, "answerCallbackQuery")) > before })
	if got := f.messages(t, "answerCallbackQuery")[before].text; got != answer {
		t.Fatalf("the answer to %s is %q, want %q", label, got, answer)
	}
}

// waitForEdit waits until the last change of a message has a text in it.
func (f telegram) waitForEdit(t *testing.T, m message, text string) message {
	t.Helper()
	var last message
	waitUntil(t, "message "+fmt.Sprint(m.id)+" says "+text, limit, func() bool {
		for _, edit := range f.messages(t, "editMessageText") {
			if edit.edits == m.id {
				last = edit
			}
		}
		return strings.Contains(last.text, text)
	})
	return last
}

// password runs an admin command that prints a password.
func password(t *testing.T, args ...string) string {
	t.Helper()
	words := strings.Fields(docker(t, slices.Concat([]string{"run", "--rm", "--no-deps", "--no-TTY", "server", "admin"}, args)...))
	if len(words) < 4 {
		t.Fatalf("admin %s printed no password", args[0])
	}
	return words[3]
}

func client(t *testing.T, api string, headers ...string) *apiclient.ClientWithResponses {
	t.Helper()
	c, err := apiclient.NewClientWithResponses(api, apiclient.WithRequestEditorFn(func(_ context.Context, r *http.Request) error {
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

func signIn(t *testing.T, api, email, password string) (*apiclient.ClientWithResponses, apiclient.Session) {
	t.Helper()
	answer, err := client(t, api).CreateSessionWithResponse(t.Context(), apiclient.SessionCreate{Email: email, Password: password})
	session := must[apiclient.Session](t)(answer, err)
	cookie, _, _ := strings.Cut(answer.HTTPResponse.Header.Get("Set-Cookie"), ";")
	return client(t, api, "Cookie", cookie, "X-CSRF-Token", session.CsrfToken), *session
}

func TestAnAlertFromAlertmanagerToTelegram(t *testing.T) {
	if os.Getenv("EXCUBITOR_SMOKE") != "smoke" {
		t.Skip("run it with: make smoke")
	}
	api := "http://" + docker(t, "port", "server", "8082") + "/v1"
	fake := telegram{"http://" + docker(t, "port", "fake-telegram", "8081")}

	// The setup of a new installation. AC-F1-08: after the sign-in, only an
	// API token and the generated client.
	adminPassword := password(t, "create", "-email", "ann@example.com", "-name", "Ann")
	link := func(c *apiclient.ClientWithResponses, account, name string) {
		t.Helper()
		code := must[apiclient.TelegramLinkCode](t)(c.CreateTelegramLinkCodeWithResponse(t.Context()))
		if _, err := call(t.Context(), http.MethodPost, fake.url+"/_control/messages", map[string]any{"from": json.Number(account), "text": "/start " + code.Code}); err != nil {
			t.Fatal(err)
		}
		waitUntil(t, name+" is linked to Telegram", limit, func() bool { return len(fake.to(t, account, "Linked to "+name)) == 1 })
	}

	ctx := t.Context()
	browser, session := signIn(t, api, "ann@example.com", adminPassword)
	link(browser, annChat, "Ann")
	token := must[apiclient.NewApiToken](t)(browser.CreateApiTokenWithResponse(ctx, apiclient.ApiTokenCreate{Name: "smoke"}))
	c := client(t, api, "Authorization", "Bearer "+token.Token)
	ben := must[apiclient.User](t)(c.CreateUserWithResponse(ctx, nil, apiclient.UserCreate{Email: "ben@example.com", Name: "Ben", Role: apiclient.UserCreateRoleUser, TimeZone: "UTC"}))
	benBrowser, _ := signIn(t, api, "ben@example.com", password(t, "reset-password", "-email", "ben@example.com"))
	link(benBrowser, benChat, "Ben")

	team := must[apiclient.Team](t)(c.CreateTeamWithResponse(ctx, nil, apiclient.TeamCreate{Name: "Core"}))
	chat := must[apiclient.ChatChannel](t)(c.CreateChatChannelWithResponse(ctx, nil, apiclient.ChatChannelCreate{Provider: apiclient.ChatChannelCreateProviderTelegram, ExternalChatId: teamChat, Title: "Core"}))
	shared := chat.Id.String()
	if got, err := c.UpdateTeamWithResponse(ctx, team.Id, nil, apiclient.TeamUpdate{SharedChatChannelId: &shared}); err != nil || got.StatusCode() != http.StatusOK {
		t.Fatalf("the shared channel: %v, %s", err, got.Body)
	}
	service := must[apiclient.Service](t)(c.CreateServiceWithResponse(ctx, nil, apiclient.ServiceCreate{Name: "Database", TeamId: team.Id}))
	now := system.Now().UTC()
	schedule := must[apiclient.Schedule](t)(c.CreateScheduleWithResponse(ctx, nil, apiclient.ScheduleCreate{Name: "Primary", TeamId: team.Id, TimeZone: "UTC", Rotation: apiclient.Rotation{
		Type: apiclient.Daily, StartDate: now.AddDate(0, 0, -2).Format(time.DateOnly), HandoverTime: "00:00", Participants: []apiclient.UserId{ben.Id},
	}}))
	must[apiclient.Override](t)(c.CreateOverrideWithResponse(ctx, schedule.Id, nil, apiclient.OverrideCreate{UserId: session.User.Id, Start: now.Add(-time.Hour), End: now.Add(time.Hour)}))
	policy := must[apiclient.EscalationPolicy](t)(c.CreateEscalationPolicyWithResponse(ctx, nil, apiclient.EscalationPolicyCreate{Name: "Primary, then Ben", TeamId: team.Id, Steps: []apiclient.EscalationStep{
		{TargetType: apiclient.EscalationStepTargetTypeSchedule, TargetId: schedule.Id, WaitMinutes: int32(wait / time.Minute)},
		{TargetType: apiclient.EscalationStepTargetTypeUser, TargetId: ben.Id, WaitMinutes: 60},
	}}))
	integration := must[apiclient.Integration](t)(c.CreateIntegrationWithResponse(ctx, nil, apiclient.IntegrationCreate{Name: "Alertmanager", SourceType: "alertmanager", ServiceId: service.Id, EscalationPolicyId: policy.Id}))
	secret := must[apiclient.NewIntegrationToken](t)(c.CreateIntegrationTokenWithResponse(ctx, integration.Id, apiclient.IntegrationTokenCreate{}))

	t.Setenv("SMOKE_INTEGRATION_TOKEN", secret.Token)
	docker(t, "up", "--detach", "--no-deps", "alertmanager")
	alertmanager := "http://" + docker(t, "port", "alertmanager", "9093")
	waitUntil(t, "Alertmanager is ready", 30*time.Second, func() bool {
		_, err := call(ctx, http.MethodGet, alertmanager+"/-/ready", nil)
		return err == nil
	})
	// alert reports an alert as Prometheus does.
	alert := func(name string, ends time.Time) {
		t.Helper()
		a := map[string]any{"labels": map[string]string{"alertname": name, "severity": "critical"}, "annotations": map[string]string{"summary": name}, "endsAt": ends}
		if _, err := call(ctx, http.MethodPost, alertmanager+"/api/v2/alerts", []any{a}); err != nil {
			t.Fatal(err)
		}
	}
	// page sends an alert, and returns the message that Ann gets.
	page := func(name string) message {
		t.Helper()
		began := system.Now()
		alert(name, began.Add(time.Hour))
		waitUntil(t, "Ann is paged: "+name, 3*limit, func() bool { return len(fake.to(t, annChat, name)) > 0 })
		if took := system.Now().Sub(began); took >= limit {
			t.Errorf("%s: the message took %v, and the limit is %v", name, took, limit)
		}
		return fake.to(t, annChat, name)[0]
	}

	first := page("Disk is full")
	fake.press(t, 1001, first, "Ack", "Acknowledged.")
	fake.waitForEdit(t, first, "ACKNOWLEDGED by Ann")

	began := system.Now()
	second := page("Database is down")
	waitUntil(t, "nobody acknowledges, and Ben is paged", wait+limit, func() bool { return len(fake.to(t, benChat, "Database is down")) > 0 })
	// A second less, because the server has a clock of its own.
	if took := system.Now().Sub(began); took < wait-time.Second {
		t.Errorf("Ben was paged after %v, and Ann had %v", took, wait)
	}
	escalated := fake.to(t, benChat, "Database is down")[0]
	// The first alert is older, so its second step would have come before.
	if early := fake.to(t, benChat, "Disk is full"); len(early) != 0 {
		t.Errorf("Ben is paged for an alert that Ann has acknowledged: %+v", early)
	}

	alert("Database is down", system.Now())
	for _, m := range []message{second, escalated} {
		if edit := fake.waitForEdit(t, m, "RESOLVED"); len(edit.rows) != 0 {
			t.Errorf("a resolved alert has buttons: %+v", edit)
		}
	}
	waitUntil(t, "the team hears that the source has resolved it", limit, func() bool { return len(fake.to(t, teamChat, "Database is down")) == 1 })

	fake.press(t, 1001, first, "Resolve", "Resolved.")
	fake.waitForEdit(t, first, "RESOLVED by Ann")

	for _, name := range []string{"Disk is full", "Database is down"} {
		if got := fake.to(t, annChat, name); len(got) != 1 {
			t.Errorf("Ann got %d messages about %q, want 1: %+v", len(got), name, got)
		}
	}
}
