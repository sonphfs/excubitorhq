// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/sonphfs/excubitorhq/internal/app/config"
	"github.com/sonphfs/excubitorhq/internal/app/ingest"
	"github.com/sonphfs/excubitorhq/internal/clock"
	"github.com/sonphfs/excubitorhq/internal/escalation"
	"github.com/sonphfs/excubitorhq/internal/notify/email/fakesmtp"
	"github.com/sonphfs/excubitorhq/internal/notify/notifytest"
	"github.com/sonphfs/excubitorhq/internal/notify/telegram/faketelegram"
	"github.com/sonphfs/excubitorhq/internal/platform/db/dbtest"
	"github.com/sonphfs/excubitorhq/internal/store"
)

// asProgram makes the test binary behave like excubitor, so that a test can
// kill a real process.
const asProgram = "EXCUBITOR_TEST_AS_PROGRAM"

func TestMain(m *testing.M) {
	loopback = true
	if os.Getenv(asProgram) != "" {
		main()
		return
	}
	dbtest.Secrets = []string{ingestToken, botToken, slackBotToken, slackAppToken, slackSecret, masterKey, strings.Repeat("\x5a", 32), webhookSecret} // the key as text and as bytes
	os.Exit(m.Run())
}

// botToken is the one that startServer sets.
const botToken = "1:made-up"

var webhookSecret = strings.Repeat("s_-9", 8)

// masterKey belongs to every test database.
var masterKey = strings.Repeat("5a", 32)

const ingestToken = "a-made-up-token-of-32-characters" //nolint:gosec // not a real token

type server struct {
	command  *exec.Cmd
	address  string        // set when the ingest role runs
	internal string        // the internal listener
	api      string        // set when the api role runs
	logged   chan struct{} // closed at the end of the log
	lines    int           // of the log; read it after logged is closed
	audit    bytes.Buffer  // the standard output; read it after terminate
}

// requestID looks like a secret and is none.
var requestID = regexp.MustCompile(`"request_id":"[A-Z2-7]{26}"`)

// startServer runs "excubitor serve" and waits until it receives alerts and
// answers the API, if it has these roles.
func startServer(t *testing.T, databaseURL, telegramURL, roles string, settings ...string) *server {
	t.Helper()
	s := launchServer(t, databaseURL, telegramURL, roles, settings...)
	if s.address != "" || s.api != "" {
		waitUntil(t, "the server is ready", func() bool {
			_, body := get(t, "http://"+s.internal+"/readyz")
			return !strings.Contains(body, "ingest") && !strings.Contains(body, "api")
		})
	}
	return s
}

// launchServer runs "excubitor serve" and waits until it is listening.
func launchServer(t *testing.T, databaseURL, telegramURL, roles string, settings ...string) *server {
	t.Helper()
	command := exec.CommandContext(t.Context(), os.Args[0], "serve", "--roles", roles) //nolint:gosec // this test binary itself
	command.Env = append(os.Environ(), asProgram+"=1",
		config.DatabaseURL+"="+databaseURL, config.MasterKey+"="+masterKey, config.ListenAddress+"=127.0.0.1:0", config.APIAddress+"=127.0.0.1:0", config.InternalAddress+"=127.0.0.1:0", config.IngestToken+"="+ingestToken,
		config.TelegramBotToken+"="+botToken, config.TelegramChatID+"=42", config.TelegramAPI+"="+telegramURL)
	command.Env = append(command.Env, settings...)
	s := &server{command: command, logged: make(chan struct{})}
	command.Stdout = &s.audit
	stderr, err := command.StderrPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := command.Start(); err != nil {
		t.Fatal(err)
	}
	listening, api, internal := make(chan string, 1), make(chan string, 1), make(chan string, 1)
	go func() {
		defer close(s.logged)
		lines := bufio.NewScanner(stderr)
		for lines.Scan() {
			t.Log(lines.Text())
			s.lines++
			if secret := dbtest.FindSecret(requestID.ReplaceAllString(lines.Text(), "")); secret != "" {
				t.Errorf("the log holds a secret: %q", secret)
			}
			var entry struct{ Msg, Address string }
			if json.Unmarshal(lines.Bytes(), &entry) != nil {
				t.Errorf("not a JSON log line: %s", lines.Text())
			}
			switch entry.Msg {
			case "listening":
				listening <- entry.Address
			case "API listening":
				api <- entry.Address
			case "internal listener ready":
				internal <- entry.Address
			}
		}
	}()
	t.Cleanup(func() {
		_ = command.Process.Kill()
		<-s.logged
		_ = command.Wait()
	})
	wait := func(address <-chan string) string {
		select {
		case a := <-address:
			return a
		case <-s.logged:
			t.Fatal("the server ended before it was listening")
			return ""
		}
	}
	s.internal = wait(internal)
	if strings.Contains(roles, "ingest") {
		s.address = wait(listening)
	}
	if strings.Contains(roles, "api") {
		s.api = wait(api)
	}
	return s
}

func get(t *testing.T, url string) (int, string) {
	t.Helper()
	request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	return response.StatusCode, string(body)
}

func (s *server) sendAlert(t *testing.T, payload string) {
	t.Helper()
	request, err := http.NewRequestWithContext(t.Context(), http.MethodPost, "http://"+s.address+ingest.Path+"generic", strings.NewReader(payload))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Authorization", "Bearer "+ingestToken)
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusAccepted {
		t.Fatalf("status %d, want 202", response.StatusCode)
	}
}

func startTelegram(t *testing.T) (*faketelegram.Server, string) {
	t.Helper()
	fake := faketelegram.New(clock.NewSystem())
	server := httptest.NewServer(fake)
	t.Cleanup(server.Close)
	return fake, server.URL
}

// waitForMessages returns the tries to send a message. Changes of messages
// and answers to buttons are not among them.
func waitForMessages(t *testing.T, fake *faketelegram.Server, count int) (messages []faketelegram.Request) {
	t.Helper()
	waitUntil(t, "messages arrive", func() bool {
		messages = requestsOf(fake, "sendMessage")
		return len(messages) >= count
	})
	return messages
}

func requestsOf(fake *faketelegram.Server, method string) (some []faketelegram.Request) {
	for _, r := range fake.Requests() {
		if r.Method == method {
			some = append(some, r)
		}
	}
	return some
}

func waitUntil(t *testing.T, what string, done func() bool) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	for !done() {
		if clock.NewSystem().Sleep(ctx, 20*time.Millisecond) != nil {
			t.Fatalf("gave up waiting until %s", what)
		}
	}
}

func (s *server) terminate(t *testing.T) {
	t.Helper()
	if err := s.command.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	<-s.logged
	if err := s.command.Wait(); err != nil {
		t.Errorf("the server did not stop cleanly: %v", err)
	}
}

// The acceptance test of EXC-113, and of the last part of EXC-118.
func TestAnAlertReachesTelegram(t *testing.T) {
	t.Parallel()
	fake, telegramURL := startTelegram(t)
	fake.Inject(faketelegram.Fault{Status: http.StatusBadGateway})
	s := startServer(t, dbtest.New(t), telegramURL, "ingest,engine,notifier,api")
	s.sendAlert(t, `{"title":"Disk is full"}`)

	got := waitForMessages(t, fake, 2) // the first try fails
	if got[0].Status != http.StatusBadGateway || got[1].Status != http.StatusOK || !strings.Contains(string(got[1].Body), "Disk is full") || !strings.Contains(string(got[1].Body), "callback_data") {
		t.Errorf("requests = %+v", got)
	}

	s.terminate(t)
	if left := len(fake.Requests()); left != 2 {
		t.Errorf("%d requests, want 2", left)
	}
}

// The acceptance test of EXC-158: repeats are silent, and the end is told.
func TestRepeatedAlertsAreOneMessage(t *testing.T) {
	t.Parallel()
	fake, telegramURL := startTelegram(t)
	s := startServer(t, dbtest.New(t), telegramURL, "ingest,engine,notifier")
	for _, status := range []string{"firing", "firing", "firing", "resolved", "resolved"} {
		s.sendAlert(t, `{"title":"Disk is full","status":"`+status+`"}`)
	}
	s.sendAlert(t, `{"title":"The last one"}`)
	got := waitForMessages(t, fake, 3)
	all := ""
	for _, request := range got {
		all += string(request.Body) + "\n"
	}
	for _, want := range []string{"FIRING critical", "RESOLVED critical", "The last one"} {
		if len(got) != 3 || !strings.Contains(all, want) {
			t.Errorf("%d messages, want 3 with %q:\n%s", len(got), want, all)
		}
	}
}

// AC-N17-01 on the real program, from the webhook to the chat.
func TestHostilePayloadsReachTelegramAsText(t *testing.T) {
	t.Parallel()
	fake, telegramURL := startTelegram(t)
	s := startServer(t, dbtest.New(t), telegramURL, "ingest,engine,notifier")
	// Three texts in each alert: one chat gets only ten messages at once.
	messages := 0
	for texts := range slices.Chunk(notifytest.Hostile, 3) {
		payload, err := json.Marshal(map[string]any{"title": texts[0], "labels": map[string]string{"a": texts[1], "b": texts[2]}})
		if err != nil {
			t.Fatal(err)
		}
		s.sendAlert(t, string(payload))
		messages++
	}
	for _, request := range waitForMessages(t, fake, messages) {
		if request.Status != http.StatusOK || request.Shown == nil {
			t.Errorf("Telegram refused %s", request.Body)
			continue
		}
		var types []string
		for _, e := range request.Shown.Entities {
			types = append(types, e.Type)
		}
		if strings.Join(types, " ") != "bold code code code" || strings.Count(request.Shown.Text, "\n") != 4 {
			t.Errorf("people see %+v", *request.Shown)
		}
	}
}

// The acceptance test of EXC-157: what Alertmanager sends is readable.
func TestAWebhookOfAlertmanagerReachesTelegram(t *testing.T) {
	t.Parallel()
	payload, err := os.ReadFile("../../internal/expr/presets/alertmanager/firing.payload.json")
	if err != nil {
		t.Fatal(err)
	}
	fake, telegramURL := startTelegram(t)
	s := startServer(t, dbtest.New(t), telegramURL, "ingest,engine,notifier", config.IngestSourceType+"=alertmanager")
	s.sendAlert(t, string(payload))
	got := string(waitForMessages(t, fake, 1)[0].Body)
	for _, want := range []string{"FIRING critical", "Disk /var on node-1:9100 is 95% full (and 1 more)", "mountpoint=/var"} {
		if !strings.Contains(got, want) {
			t.Errorf("the message lacks %q: %s", want, got)
		}
	}
}

// AC-A1-02.
func TestAnAcceptedAlertSurvivesAKill(t *testing.T) {
	t.Parallel()
	fake, telegramURL := startTelegram(t)
	databaseURL := dbtest.New(t)

	// Only ingest runs, so nothing can be sent before the kill.
	first := startServer(t, databaseURL, telegramURL, "ingest")
	first.sendAlert(t, `{"title":"Sent before the crash"}`)
	if err := first.command.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	if len(fake.Requests()) != 0 {
		t.Fatal("a message was sent without a notifier")
	}

	startServer(t, databaseURL, telegramURL, "ingest,engine,notifier")
	got := waitForMessages(t, fake, 1)
	if !strings.Contains(string(got[0].Body), "Sent before the crash") {
		t.Errorf("message = %s", got[0].Body)
	}
}

// The acceptance test of EXC-119: SIGTERM does not drop work in progress.
func TestSIGTERMFinishesTheSendInProgress(t *testing.T) {
	t.Parallel()
	fake, telegramURL := startTelegram(t)
	fake.Inject(faketelegram.Fault{DelayMillis: 1500})
	databaseURL := dbtest.New(t)
	s := startServer(t, databaseURL, telegramURL, "ingest,engine,notifier")
	s.sendAlert(t, `{"title":"Slow provider"}`)
	waitForMessages(t, fake, 1) // Telegram has the request but has not answered
	s.terminate(t)

	var status string
	var attempts int
	if err := dbtest.Open(t, databaseURL).QueryRow(t.Context(),
		"SELECT status, attempt_count FROM notification").Scan(&status, &attempts); err != nil {
		t.Fatal(err)
	}
	if status != "sent" || attempts != 1 {
		t.Errorf("status %s after %d attempts, want sent after 1: the message would go out again", status, attempts)
	}
}

// AC-N10-02.
func TestHealthAndMetricsAreInternal(t *testing.T) {
	t.Parallel()
	_, telegramURL := startTelegram(t)
	s := startServer(t, dbtest.New(t), telegramURL, "ingest,engine,notifier,api")
	waitUntil(t, "the server is ready", func() bool {
		status, _ := get(t, "http://"+s.internal+"/readyz")
		return status == http.StatusOK
	})
	if status, _ := get(t, "http://"+s.internal+"/healthz"); status != http.StatusOK {
		t.Errorf("/healthz: status %d", status)
	}
	if status, body := get(t, "http://"+s.internal+"/metrics"); status != http.StatusOK ||
		!strings.Contains(body, "excubitor_build_info{") || !strings.Contains(body, `pool="notifier"`) || !strings.Contains(body, "excubitor_ingest_requests_total{") {
		t.Errorf("/metrics: status %d\n%s", status, body)
	}
	for path, want := range map[string]string{
		"/debug/pprof/":                    "goroutine",
		"/debug/pprof/goroutine?debug=1":   "goroutine profile: total ",
		"/debug/pprof/heap":                "\x1f\x8b", // a compressed profile
		"/debug/pprof/profile?seconds=1":   "\x1f\x8b",
		"/debug/pprof/trace?seconds=0.1":   "go 1.",
		"/debug/pprof/symbol":              "num_symbols: 1",
		"/debug/pprof/cmdline":             "excubitor",
		"/debug/pprof/a-profile-of-no-one": "Unknown profile",
	} {
		if _, body := get(t, "http://"+s.internal+path); !strings.Contains(body, want) {
			t.Errorf("%s has no %q: %.200q", path, want, body)
		}
	}
	for _, path := range []string{"/metrics", "/healthz", "/readyz", "/debug/pprof/", "/debug/pprof/heap", "/debug/pprof/cmdline", "/v1/../debug/pprof/", "//debug/pprof/heap"} {
		for _, public := range []string{s.address, s.api} {
			// The API asks who is there before it says that it has no such path.
			if status, body := get(t, "http://"+public+path); status != http.StatusNotFound && status != http.StatusUnauthorized || strings.Contains(body, "excubitor_") || strings.Contains(body, "goroutine") {
				t.Errorf("%s on a public listener: status %d\n%s", path, status, body)
			}
		}
	}
}

// AC-N10-01: one alert goes the whole way, and then every hot path metric of
// the page is there. Package obs tests their types, labels and buckets.
func TestEveryDocumentedMetricIsServed(t *testing.T) {
	t.Parallel()
	page, err := os.ReadFile("../../docs/observability.md")
	if err != nil {
		t.Fatal(err)
	}
	_, table, _ := strings.Cut(string(page), "\n## Hot path metrics\n")
	table, _, _ = strings.Cut(table, "\n### Reserved for later tasks\n")
	names := regexp.MustCompile("(?m)^\\| `(excubitor_[a-z_]+)` \\|").FindAllStringSubmatch(table, -1)
	if len(names) < 20 {
		t.Fatalf("only %d metrics found on the page", len(names))
	}

	fake, telegramURL := startTelegram(t)
	_, slackURL := startSlack(t)
	s := startServer(t, dbtest.New(t), telegramURL, "ingest,engine,notifier,api",
		config.SlackBotToken+"="+slackBotToken, config.SlackAppToken+"="+slackAppToken, config.SlackAPI+"="+slackURL)
	s.sendAlert(t, `{"title":"Disk full"}`)
	waitForMessages(t, fake, 1)
	var body string
	waitUntil(t, "the accepted message is counted", func() bool {
		_, body = get(t, "http://"+s.internal+"/metrics")
		return strings.Contains(body, `excubitor_channel_send_attempts_total{channel="telegram",result="accepted"} 1`+"\n")
	})
	for _, name := range names {
		if !strings.Contains(body, "\n# TYPE "+name[1]+" ") {
			t.Errorf("%s is on the page, but not on /metrics", name[1])
		}
	}
	for _, sample := range []string{
		`excubitor_ingest_requests_total{code="202",source="generic"} 1`,
		`excubitor_db_pool_acquire_duration_seconds_count{pool="ingest"} `,
	} {
		if !strings.Contains(body, "\n"+sample) {
			t.Errorf("/metrics has no %s", sample)
		}
	}
}

func TestReadinessWithoutADatabase(t *testing.T) {
	t.Parallel()
	_, telegramURL := startTelegram(t)
	s := startServer(t, "postgres://127.0.0.1:1/nothing", telegramURL, "engine")
	if status, _ := get(t, "http://"+s.internal+"/healthz"); status != http.StatusOK {
		t.Errorf("/healthz: status %d, want 200", status)
	}
	if status, body := get(t, "http://"+s.internal+"/readyz"); status != http.StatusServiceUnavailable || !strings.Contains(body, "engine") {
		t.Errorf("/readyz: status %d %s, want 503 naming the engine", status, body)
	}
}

// The setting of EXC-159 reaches the engine, and its metrics are served.
func TestTheServerDropsOldPartitions(t *testing.T) {
	t.Parallel()
	databaseURL := dbtest.New(t)
	pool := dbtest.Open(t, databaseURL)
	count := func() (count int) {
		if err := pool.QueryRow(t.Context(), "SELECT count(*) FROM pg_inherits WHERE inhparent = 'alert_event'::regclass").Scan(&count); err != nil {
			t.Fatal(err)
		}
		return count
	}
	if _, err := pool.Exec(t.Context(), "SELECT alert_event_create_partition(($1::timestamptz AT TIME ZONE 'UTC')::date - g) FROM generate_series(5, 7) AS g", clock.NewSystem().Now()); err != nil {
		t.Fatal(err)
	}
	_, telegramURL := startTelegram(t)
	s := startServer(t, databaseURL, telegramURL, "engine", config.EventRetention+"=5") // 5 days ago has not ended 5 days ago
	waitUntil(t, "the old partitions are dropped", func() bool {
		_, body := get(t, "http://"+s.internal+"/metrics")
		return count() == 9 && strings.Contains(body, "excubitor_inbox_partition_missing 0\n") && strings.Contains(body, "excubitor_inbox_overdue_partitions 0\n")
	})
}

// EXC-215 on the real program: a press of Ack stops the escalation within 5
// seconds, and names the person.
//
// AC-B6-03.
func TestAnAckThroughTelegram(t *testing.T) {
	t.Parallel()
	fake, telegramURL := startTelegram(t)
	databaseURL := dbtest.New(t)
	server := startServer(t, databaseURL, telegramURL, "ingest,engine,notifier,api")
	pool := dbtest.Open(t, databaseURL)
	s, system, org := store.New(pool), clock.NewSystem(), store.Default.OrganizationID
	now := system.Now()

	user, err := s.CreateUser(t.Context(), org, store.User{Email: "ann@example.com", Name: "Ann", Role: "user", TimeZone: "UTC"}, now)
	if err != nil {
		t.Fatal(err)
	}
	code, err := s.CreateLinkCode(t.Context(), org, user.ID, "telegram", now, now.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	fake.Write(5, "ann", code)
	waitForMessages(t, fake, 1)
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
	page := waitForMessages(t, fake, 2)[1]
	var body struct {
		ChatID string `json:"chat_id"`
		Markup struct {
			Rows [][]struct {
				Data string `json:"callback_data"`
			} `json:"inline_keyboard"`
		} `json:"reply_markup"`
	}
	if err := json.Unmarshal(page.Body, &body); err != nil || body.ChatID != "5" || len(body.Markup.Rows) != 1 {
		t.Fatalf("page %s, %v", page.Body, err)
	}

	pressed := system.Now()
	fake.Press(5, 5, 2, body.Markup.Rows[0][0].Data)
	var status, by string
	waitUntil(t, "the group is acknowledged", func() bool {
		err := pool.QueryRow(t.Context(), `SELECT g.status, coalesce(u.name, '') FROM alert_group AS g LEFT JOIN users AS u ON u.id = g.acknowledged_by_user_id
			WHERE NOT EXISTS (SELECT FROM alert_group_timer WHERE kind = 'escalation_step' AND executed_at IS NULL)`).Scan(&status, &by)
		return err == nil && status == "acknowledged"
	})
	if took := system.Now().Sub(pressed); took > 5*time.Second || by != "Ann" {
		t.Errorf("acknowledged by %q after %s", by, took)
	}
	waitUntil(t, "the message says so", func() bool { return len(requestsOf(fake, "editMessageText")) > 0 })
	answer, edit := requestsOf(fake, "answerCallbackQuery"), requestsOf(fake, "editMessageText")[0]
	if len(answer) != 1 || !strings.Contains(string(answer[0].Body), "Acknowledged.") || edit.Status != http.StatusOK || !strings.Contains(string(edit.Body), "ACKNOWLEDGED by Ann at ") {
		t.Errorf("answers %+v, edit %+v", answer, edit)
	}
}

// AC-B6-07 on the real program: a page of a person also goes to their email
// address. A temporary error is tried again, a permanent one is not.
func TestAPageByEmail(t *testing.T) {
	t.Parallel()
	fake, telegramURL := startTelegram(t)
	mails := fakesmtp.New(t, fakesmtp.Options{})
	databaseURL := dbtest.New(t)
	server := startServer(t, databaseURL, telegramURL, "ingest,engine,notifier",
		config.SMTPAddress+"="+mails.Address, config.SMTPSecurity+"=none", config.SMTPFrom+"=pager@example.org", config.InstallationName+"=pager.example")
	pool := dbtest.Open(t, databaseURL)
	s, org, now := store.New(pool), store.Default.OrganizationID, clock.NewSystem().Now()

	user, err := s.CreateUser(t.Context(), org, store.User{Email: "ann@example.com", Name: "Ann", Role: "user", TimeZone: "UTC"}, now)
	if err != nil {
		t.Fatal(err)
	}
	code, err := s.CreateLinkCode(t.Context(), org, user.ID, "telegram", now, now.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.LinkChatAccount(t.Context(), org, code, store.ChatAccount{Provider: "telegram", ID: "5"}, now); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddEmail(t.Context(), org, user.ID, "ann@example.com", true, now); err != nil {
		t.Fatal(err)
	}
	team, err := s.CreateTeam(t.Context(), org, "Core", now)
	if err != nil {
		t.Fatal(err)
	}
	policy, err := s.CreatePolicy(t.Context(), org, store.Policy{TeamID: team.ID, Name: "P", Policy: escalation.Policy{
		Steps: []escalation.Step{{Kind: escalation.User, TargetID: user.ID, Wait: time.Hour}},
	}}, now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(t.Context(), "UPDATE integration SET escalation_policy_id = $1", policy.ID); err != nil {
		t.Fatal(err)
	}

	mails.Inject(fakesmtp.Fault{Command: "RCPT", Answer: "451 4.3.0 Come back later"})
	server.sendAlert(t, `{"title":"Disk is full"}`)
	waitForMessages(t, fake, 1)
	waitUntil(t, "the mail arrives", func() bool { return len(mails.Mails()) > 0 })
	m := mails.Mails()[0]
	if m.To != "ann@example.com" || m.Subject != "[FIRING][critical] Disk is full" || !strings.Contains(m.Text, "Sent by Excubitor at pager.example.") || m.Header.Get("References") == "" {
		t.Errorf("mail %+v", m)
	}

	state := func() (state string) {
		if err := pool.QueryRow(t.Context(), `SELECT string_agg(concat_ws(' ', status, attempt_count, last_error), ', ' ORDER BY created_at)
			FROM notification WHERE channel = 'email'`).Scan(&state); err != nil {
			t.Fatal(err)
		}
		return state
	}
	waitUntil(t, "the first mail is recorded", func() bool { return state() == "sent 2" })
	mails.Inject(fakesmtp.Fault{Command: "RCPT", Answer: "550 5.1.1 No such user"})
	server.sendAlert(t, `{"title":"Disk is gone"}`)
	waitUntil(t, "the second mail has failed for good", func() bool {
		return state() == "sent 2, failed 1 email: recipient: status 550: 5.1.1 No such user"
	})
	if got := len(mails.Mails()); got != 1 {
		t.Errorf("%d mails, want 1", got)
	}
}

// EXC-213 on the real program: in webhook mode Telegram delivers, and nobody
// else.
func TestTelegramReachesTheWebhook(t *testing.T) {
	t.Parallel()
	fake, telegramURL := startTelegram(t)
	databaseURL := dbtest.New(t)
	pool := dbtest.Open(t, databaseURL)
	s, org, now := store.New(pool), store.Default.OrganizationID, clock.NewSystem().Now()
	if err := s.EnsureDefault(t.Context(), "generic", now); err != nil {
		t.Fatal(err)
	}
	user, err := s.CreateUser(t.Context(), org, store.User{Email: "ann@example.com", Name: "Ann", Role: "user", TimeZone: "UTC"}, now)
	if err != nil {
		t.Fatal(err)
	}
	code, err := s.CreateLinkCode(t.Context(), org, user.ID, "telegram", now, now.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}

	server := startServer(t, databaseURL, telegramURL, "api",
		config.WebhookURL+"=https://pager.example/telegram/webhook", config.WebhookSecret+"="+webhookSecret)
	waitUntil(t, "the webhook is registered", func() bool { return len(requestsOf(fake, "setWebhook")) > 0 })
	fake.Write(5, "ann", code)
	if status, err := fake.Deliver(t.Context(), "http://"+server.api); err != nil || status != http.StatusOK {
		t.Fatalf("status %d, %v", status, err)
	}
	if answer := waitForMessages(t, fake, 1)[0]; !strings.Contains(string(answer.Body), "Linked to Ann.") {
		t.Errorf("answer %s", answer.Body)
	}
	for path, want := range map[string]int{"/telegram/webhook": http.StatusUnauthorized, "/v1/users": http.StatusUnauthorized} {
		request, err := http.NewRequestWithContext(t.Context(), http.MethodPost, "http://"+server.api+path, strings.NewReader(`{"update_id":7}`))
		if err != nil {
			t.Fatal(err)
		}
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		_ = response.Body.Close()
		if response.StatusCode != want {
			t.Errorf("%s without a secret: status %d, want %d", path, response.StatusCode, want)
		}
	}
	for _, r := range fake.Requests() {
		if r.Method == "getUpdates" {
			t.Error("the server asks Telegram although there is a webhook")
		}
	}
}

// EXC-332: a token in a URL works until it is revoked, and not a request
// longer, also in a process that did not hear about it.
func TestARevokedURLStopsAtOnce(t *testing.T) {
	t.Parallel()
	_, telegramURL := startTelegram(t)
	databaseURL := dbtest.New(t)
	servers := []*server{
		startServer(t, databaseURL, telegramURL, "ingest,engine,notifier,api"),
		startServer(t, databaseURL, telegramURL, "ingest"),
	}
	s, org, now := store.New(dbtest.Open(t, databaseURL)), store.Default.OrganizationID, clock.NewSystem().Now()
	admin, err := s.CreateUser(t.Context(), org, store.User{Email: "ann@example.com", Name: "Ann", Role: "admin", TimeZone: "UTC"}, now)
	if err != nil {
		t.Fatal(err)
	}
	key, _, err := s.CreateAPIToken(t.Context(), org, admin.ID, "x", now)
	if err != nil {
		t.Fatal(err)
	}
	raw, created, err := s.CreateToken(t.Context(), org, store.Default.ID, now, nil)
	if err != nil {
		t.Fatal(err)
	}
	do := func(method, url, authorization string) int {
		t.Helper()
		r, err := http.NewRequestWithContext(t.Context(), method, url, strings.NewReader(`{"title":"Disk is full"}`))
		if err != nil {
			t.Fatal(err)
		}
		r.Header.Set("Authorization", authorization)
		answer, err := http.DefaultClient.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		defer answer.Body.Close()
		return answer.StatusCode
	}
	send := func(when string, want int) {
		t.Helper()
		for i, server := range servers {
			if got := do(http.MethodPost, "http://"+server.address+ingest.Path+"generic/"+raw, ""); got != want {
				t.Errorf("%s: server %d answers %d, want %d", when, i, got, want)
			}
		}
	}
	send("before", http.StatusAccepted)
	revoke := "http://" + servers[0].api + "/v1/integrations/" + store.Default.ID + "/tokens/" + created.ID
	if got := do(http.MethodDelete, revoke, "Bearer "+key); got != http.StatusNoContent {
		t.Fatalf("the token is not revoked: status %d", got)
	}
	send("after", http.StatusUnauthorized)
}
