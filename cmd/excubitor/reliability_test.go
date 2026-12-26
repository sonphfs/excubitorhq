// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sonphfs/excubitorhq/internal/app/ingest"
	"github.com/sonphfs/excubitorhq/internal/clock"
	"github.com/sonphfs/excubitorhq/internal/escalation"
	"github.com/sonphfs/excubitorhq/internal/notify/telegram/faketelegram"
	"github.com/sonphfs/excubitorhq/internal/platform/db"
	"github.com/sonphfs/excubitorhq/internal/platform/db/dbtest"
	"github.com/sonphfs/excubitorhq/internal/store"
)

// The tests in this file run real processes on one database, and compare what
// an alert source was told with what the provider got (docs/testing.md). A
// pull request runs each of them once and small. The nightly workflow
// reliability.yml sets the variable to the number of rounds.
const roundsVariable = "EXCUBITOR_TEST_ROUNDS"

// rounds returns how often to run a test, and whether it is the small one.
func rounds(t *testing.T) (count int, small bool) {
	t.Helper()
	value := os.Getenv(roundsVariable)
	if value == "" {
		return 1, true
	}
	count, err := strconv.Atoi(value)
	if err != nil || count < 1 {
		t.Fatalf("%s=%q is not a number of rounds", roundsVariable, value)
	}
	return count, false
}

// report tells the result of all rounds. The nightly workflow shows it.
func report(t *testing.T, format string, args ...any) {
	t.Helper()
	line := fmt.Sprintf(format, args...)
	t.Log(line)
	name := os.Getenv("EXCUBITOR_TEST_REPORT")
	if name == "" {
		return
	}
	file, err := os.OpenFile(name, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600) //nolint:gosec // the person who runs the test names the file
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.WriteString("- " + line + "\n"); err != nil {
		t.Error(err)
	}
	if err := file.Close(); err != nil {
		t.Error(err)
	}
}

const allRoles = "ingest,engine,notifier,api"

// people is how many people get the pages: Telegram takes ten messages for a
// chat at once and then one a second.
const people = 100

// fleet is a database on which each person has an integration of their
// own, whose alerts page them.
type fleet struct {
	databaseURL string
	fake        *faketelegram.Server
	telegramURL string
	tokens      []string // of the integration of each person
	// row reads one row of the database.
	row func(t *testing.T, sql string, into ...any)
	// expected returns how many different notifications there are for each
	// alert and recipient, by the seven parts of ADR-0006.
	expected func(t *testing.T) map[string]int

	mu       sync.Mutex
	accepted map[string]bool // the alerts that got a 202, as in expected
}

// place names an alert and who gets it.
func place(title, chat string) string { return title + " to " + chat }

func chatOf(alert int) string { return strconv.Itoa(5000 + alert%people) }

func titleOf(alert int) string { return fmt.Sprintf("Alert %06d", alert) }

func newFleet(t *testing.T) *fleet {
	t.Helper()
	f := &fleet{databaseURL: dbtest.New(t), accepted: map[string]bool{}}
	f.fake, f.telegramURL = startTelegram(t)
	pool := dbtest.Open(t, f.databaseURL)
	f.row = func(t *testing.T, sql string, into ...any) {
		t.Helper()
		if err := pool.QueryRow(t.Context(), sql).Scan(into...); err != nil {
			t.Fatal(err)
		}
	}
	f.expected = func(t *testing.T) map[string]int {
		t.Helper()
		rows, err := pool.Query(t.Context(), `SELECT g.title, n.recipient,
				count(DISTINCT (n.alert_group_id, n.escalation_run_id, n.loop_number, n.step_position, n.user_id, n.channel, n.rule_position))
			FROM notification AS n JOIN alert_group AS g ON g.id = n.alert_group_id GROUP BY 1, 2`)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		found := map[string]int{}
		for rows.Next() {
			var title, recipient string
			var keys int
			if err := rows.Scan(&title, &recipient, &keys); err != nil {
				t.Fatal(err)
			}
			found[place(title, recipient)] = keys
		}
		if rows.Err() != nil {
			t.Fatal(rows.Err())
		}
		return found
	}

	ctx, org, now := t.Context(), store.Default.OrganizationID, clock.NewSystem().Now()
	s := store.New(pool)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(db.EnsurePartitions(ctx, pool, now))
	must(s.EnsureDefault(ctx, "generic", now))
	team, err := s.CreateTeam(ctx, org, "Core", now)
	must(err)
	service, err := s.CreateService(ctx, org, store.Service{TeamID: team.ID, Name: "Database"}, now)
	must(err)
	for i := range people {
		name := "person" + chatOf(i)
		user, err := s.CreateUser(ctx, org, store.User{Email: name, Name: name, Role: "user", TimeZone: "UTC"}, now)
		must(err)
		_, err = pool.Exec(ctx, `WITH i AS (
				INSERT INTO chat_identity (organization_id, id, user_id, provider, external_user_id, linked_at)
				VALUES ($1, gen_random_uuid(), $2, 'telegram', $3, $4) RETURNING *)
			INSERT INTO contact_method (organization_id, id, user_id, type, chat_identity_id, verified_at, created_at)
			SELECT organization_id, id, user_id, provider, id, linked_at, linked_at FROM i`, org, user.ID, chatOf(i), now)
		must(err)
		policy, err := s.CreatePolicy(ctx, org, store.Policy{TeamID: team.ID, Name: name, Policy: escalation.Policy{
			Steps: []escalation.Step{{Kind: escalation.User, TargetID: user.ID, Wait: time.Hour}},
		}}, now)
		must(err)
		source, err := s.CreateSource(ctx, org, store.Source{ServiceID: service.ID, Name: name, SourceType: "generic", PolicyID: policy.ID}, now)
		must(err)
		token, _, err := s.CreateToken(ctx, org, source.ID, now, nil)
		must(err)
		f.tokens = append(f.tokens, token)
	}
	return f
}

func (f *fleet) start(t *testing.T, roles string, settings ...string) *server {
	t.Helper()
	return startServer(t, f.databaseURL, f.telegramURL, roles, settings...)
}

// send sends an alert to a server and remembers a 202. An error means that
// there was no answer.
func (f *fleet) send(ctx context.Context, s *server, alert int) (status int, err error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://"+s.address+ingest.Path+"generic", strings.NewReader(`{"title":"`+titleOf(alert)+`"}`))
	if err != nil {
		return 0, err
	}
	request.Header.Set("Authorization", "Bearer "+f.tokens[alert%people])
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return 0, err
	}
	_ = response.Body.Close()
	if response.StatusCode == http.StatusAccepted {
		f.mu.Lock()
		f.accepted[place(titleOf(alert), chatOf(alert))] = true
		f.mu.Unlock()
	}
	return response.StatusCode, nil
}

// settle waits until the servers have nothing left to do.
func (f *fleet) settle(t *testing.T, atMost time.Duration) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), atMost)
	defer cancel()
	for {
		var events, unsent int
		f.row(t, `SELECT (SELECT count(*) FROM alert_event WHERE processed_at IS NULL),
			(SELECT count(*) FROM notification WHERE status IN ('pending', 'sending'))`, &events, &unsent)
		if events+unsent == 0 {
			return
		}
		if clock.NewSystem().Sleep(ctx, 100*time.Millisecond) != nil {
			t.Fatalf("after %v there are %d events and %d messages left", atMost, events, unsent)
		}
	}
}

// history compares the two ends: what the source was told, and what the
// provider accepted.
type history struct {
	accepted   int // alerts with a 202
	messages   int
	lost       []string // alerts with a 202 and without a message, or notifications without one
	duplicates []string // more messages than notifications
}

func (f *fleet) history(t *testing.T) (h history) {
	t.Helper()
	sent := map[string]int{}
	for _, r := range requestsOf(f.fake, "sendMessage") {
		if r.Status != http.StatusOK || r.Shown == nil {
			continue
		}
		at := strings.Index(r.Shown.Text, "Alert ")
		if at < 0 || len(r.Shown.Text) < at+len(titleOf(0)) {
			t.Errorf("nobody expects the message %q", r.Shown.Text)
			continue
		}
		h.messages++
		sent[place(r.Shown.Text[at:at+len(titleOf(0))], recipientOf(t, r))]++
	}
	expected := f.expected(t)
	f.mu.Lock()
	defer f.mu.Unlock()
	h.accepted = len(f.accepted)
	for alert := range f.accepted {
		expected[alert] = max(expected[alert], 1)
	}
	for notification, count := range expected {
		for range count - sent[notification] {
			h.lost = append(h.lost, notification)
		}
	}
	for message, count := range sent {
		for range count - expected[message] {
			h.duplicates = append(h.duplicates, message)
		}
	}
	return h
}

// A comparison that finds nothing would prove nothing.
func TestTheHistoryFindsWhatIsWrong(t *testing.T) {
	t.Parallel()
	f := newFleet(t)
	for alert := range 3 {
		f.accepted[place(titleOf(alert), chatOf(alert))] = true
	}
	for _, alert := range []int{0, 1, 1, 1} { // 2 is lost
		body := fmt.Sprintf(`{"chat_id": %s, "text": "FIRING critical\n%s"}`, chatOf(alert), titleOf(alert))
		request, err := http.NewRequestWithContext(t.Context(), http.MethodPost, f.telegramURL+"/bot"+botToken+"/sendMessage", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		_ = response.Body.Close()
	}
	h := f.history(t)
	twice := place(titleOf(1), chatOf(1))
	if h.accepted != 3 || h.messages != 4 || !slices.Equal(h.lost, []string{place(titleOf(2), chatOf(2))}) || !slices.Equal(h.duplicates, []string{twice, twice}) {
		t.Errorf("found %+v", h)
	}
}

// The test of EXC-388: two processes with all roles share 1,000 alerts, and
// each of them gets every alert. In a small run there are 100.
func TestTwoProcessesSendEachPageOnce(t *testing.T) {
	t.Parallel()
	count, small := rounds(t)
	alerts := 1000
	if small {
		alerts = 100
	}
	var done, messages, lost, duplicates atomic.Int64
	t.Cleanup(func() { // after all rounds
		report(t, "Two processes, %d alerts in each round: %d of %d rounds ended, %d messages, %d lost, %d duplicates",
			alerts, done.Load(), count, messages.Load(), lost.Load(), duplicates.Load())
	})
	together := make(chan struct{}, 4) // so many rounds at once
	for round := range count {
		t.Run(fmt.Sprint("round ", round+1), func(t *testing.T) {
			t.Parallel()
			together <- struct{}{}
			defer func() { <-together }()
			f := newFleet(t)
			servers := []*server{f.start(t, allRoles), f.start(t, allRoles)}
			numbers := make(chan int)
			var senders sync.WaitGroup
			for range 10 {
				senders.Go(func() {
					for alert := range numbers {
						for _, s := range servers {
							if status, err := f.send(t.Context(), s, alert); status != http.StatusAccepted {
								t.Errorf("%s: status %d, error %v", titleOf(alert), status, err)
							}
						}
					}
				})
			}
			for alert := range alerts {
				numbers <- alert
			}
			close(numbers)
			senders.Wait()
			f.settle(t, 3*time.Minute)
			for _, s := range servers {
				s.terminate(t) // after that, nothing can be sent
			}
			h := f.history(t)
			done.Add(1)
			messages.Add(int64(h.messages))
			lost.Add(int64(len(h.lost)))
			duplicates.Add(int64(len(h.duplicates)))
			if h.accepted != alerts || h.messages != alerts || len(h.lost)+len(h.duplicates) != 0 {
				t.Errorf("%d alerts accepted and %d messages sent, want %d; lost %q, twice %q", h.accepted, h.messages, alerts, h.lost, h.duplicates)
			}
			var groups int
			if f.row(t, "SELECT count(*) FROM alert_group", &groups); groups != alerts {
				t.Errorf("%d alert groups, want %d", groups, alerts)
			}
		})
	}
}

func recipientOf(t *testing.T, r faketelegram.Request) string {
	t.Helper()
	var body struct {
		ChatID any `json:"chat_id"`
	}
	if err := json.Unmarshal(r.Body, &body); err != nil {
		t.Fatal(err)
	}
	return fmt.Sprint(body.ChatID)
}
