// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/sonphfs/excubitorhq/internal/app/config"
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
	databaseURL string   // for the servers
	settings    []string // of the servers
	fake        *faketelegram.Server
	telegramURL string
	tokens      []string // of the integration of each person
	// row reads one row of the database.
	row func(t *testing.T, sql string, into ...any)
	// expected returns how many different notifications there are for each
	// alert and recipient, by the seven parts of ADR-0006.
	expected func(t *testing.T) map[string]int
	// lock takes a lock on a table that blocks the servers.
	lock func(t *testing.T, table, mode string) (unlock func())
	// sending returns the messages that a process has claimed and not finished.
	sending func(t *testing.T) []string

	mu       sync.Mutex
	accepted map[string]bool // the alerts that got a 202, as in expected
}

// place names an alert and who gets it.
func place(title, chat string) string { return title + " to " + chat }

func chatOf(alert int) string { return strconv.Itoa(5000 + alert%people) }

func titleOf(alert int) string { return fmt.Sprintf("Alert %06d", alert) }

func newFleet(t *testing.T) *fleet {
	t.Helper()
	databaseURL := dbtest.New(t)
	f := &fleet{databaseURL: databaseURL, accepted: map[string]bool{}}
	f.fake, f.telegramURL = startTelegram(t)
	pool := dbtest.Open(t, databaseURL)
	if dbtest.AllThroughPgBouncer() {
		f.databaseURL = dbtest.ThroughPgBouncer(t, databaseURL)
		f.settings = []string{config.DatabasePollOnly + "=true"}
		// The limits that docs/running.md tells an operator to set.
		for _, limit := range []string{"statement_timeout = '10s'", "idle_in_transaction_session_timeout = '5s'"} {
			if _, err := pool.Exec(t.Context(), "ALTER DATABASE "+pool.Config().ConnConfig.Database+" SET "+limit); err != nil {
				t.Fatal(err)
			}
		}
	}
	f.row = func(t *testing.T, sql string, into ...any) {
		t.Helper()
		if err := pool.QueryRow(t.Context(), sql).Scan(into...); err != nil {
			t.Fatal(err)
		}
	}
	f.lock = func(t *testing.T, table, mode string) func() {
		t.Helper()
		tx, err := pool.Begin(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		if _, err := tx.Exec(t.Context(), "LOCK TABLE "+table+" IN "+mode+" MODE"); err != nil {
			t.Fatal(err)
		}
		return func() {
			if err := tx.Rollback(t.Context()); err != nil {
				t.Error(err)
			}
		}
	}
	f.sending = func(t *testing.T) (messages []string) {
		t.Helper()
		if err := pool.QueryRow(t.Context(), `SELECT coalesce(array_agg(g.title || ' to ' || n.recipient), '{}')
			FROM notification AS n JOIN alert_group AS g ON g.id = n.alert_group_id WHERE n.status = 'sending'`).Scan(&messages); err != nil {
			t.Fatal(err)
		}
		return messages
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

func (f *fleet) start(t *testing.T, roles string) *server {
	t.Helper()
	return startServer(t, f.databaseURL, f.telegramURL, roles, f.settings...)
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

// takeover is how soon another process has to go on (EXC-389).
const takeover = 10 * time.Second

// The test of EXC-389: a process stops in the middle of its work, as in a long
// pause of its machine, and goes on when another one has taken over. Nobody
// gets a message twice.
func TestAFrozenProcess(t *testing.T) {
	t.Parallel()
	count, _ := rounds(t)
	for _, c := range []struct {
		name string
		// run returns how long nobody did the work.
		run func(t *testing.T, f *fleet) time.Duration
	}{
		{"reads the chat", freezeReader},
		{"escalates an alert", freezeEngine},
		{"sends a message", freezeNotifier},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			var mu sync.Mutex
			var took []time.Duration
			t.Cleanup(func() {
				inTime := 0
				for _, d := range took {
					if d < takeover {
						inTime++
					}
				}
				report(t, "A frozen process %s: another one took over within %v in %d of %d rounds, after %v at most",
					c.name, takeover, inTime, count, slices.Max(append(took, 0)).Round(10*time.Millisecond))
			})
			together := make(chan struct{}, 5)
			for round := range count {
				t.Run(fmt.Sprint("round ", round+1), func(t *testing.T) {
					t.Parallel()
					together <- struct{}{}
					defer func() { <-together }()
					f := newFleet(t)
					d := c.run(t, f)
					mu.Lock()
					took = append(took, d)
					mu.Unlock()
					if d >= takeover {
						t.Errorf("another process took over after %v, want less than %v", d, takeover)
					}
					if h := f.history(t); len(h.lost)+len(h.duplicates) != 0 {
						t.Errorf("lost %q, twice %q", h.lost, h.duplicates)
					}
				})
			}
		})
	}
}

func (s *server) signal(t *testing.T, signal syscall.Signal) {
	t.Helper()
	if err := s.command.Process.Signal(signal); err != nil {
		t.Fatal(err)
	}
}

// goOn lets a frozen process go on, and gives it the time to do what it was
// about to do.
func (f *fleet) goOn(t *testing.T, frozen *server, others ...*server) {
	t.Helper()
	frozen.signal(t, syscall.SIGCONT)
	if err := clock.NewSystem().Sleep(t.Context(), 3*time.Second); err != nil {
		t.Fatal(err)
	}
	f.settle(t, time.Minute)
	for _, s := range append(others, frozen) {
		s.terminate(t)
	}
}

func (f *fleet) mustSend(t *testing.T, s *server, alert int) {
	t.Helper()
	if status, err := f.send(t.Context(), s, alert); status != http.StatusAccepted {
		t.Fatalf("%s: status %d, error %v", titleOf(alert), status, err)
	}
}

func (f *fleet) waitForPage(t *testing.T, alert int) {
	t.Helper()
	waitUntil(t, titleOf(alert)+" arrives", func() bool {
		return slices.ContainsFunc(requestsOf(f.fake, "sendMessage"), func(r faketelegram.Request) bool {
			return r.Status == http.StatusOK && strings.Contains(string(r.Body), titleOf(alert))
		})
	})
}

// waitForBlocked waits until a server waits for a lock in a statement that
// has the text.
func (f *fleet) waitForBlocked(t *testing.T, text string) {
	t.Helper()
	waitUntil(t, "a server waits in "+text, func() bool {
		var blocked int
		f.row(t, `SELECT count(*) FROM pg_stat_activity
			WHERE datname = current_database() AND wait_event_type = 'Lock' AND query LIKE '%`+text+`%'`, &blocked)
		return blocked > 0
	})
}

// The process with the lease for the updates of the bot freezes, and somebody
// presses a button. Telegram hands the press to both processes.
func freezeReader(t *testing.T, f *fleet) time.Duration {
	t.Helper()
	servers := []*server{f.start(t, allRoles), f.start(t, allRoles)}
	f.mustSend(t, servers[0], 0)
	f.waitForPage(t, 0)
	var body struct {
		Markup struct {
			Rows [][]struct {
				Data string `json:"callback_data"`
			} `json:"inline_keyboard"`
		} `json:"reply_markup"`
	}
	if err := json.Unmarshal(requestsOf(f.fake, "sendMessage")[0].Body, &body); err != nil || len(body.Markup.Rows) == 0 {
		t.Fatalf("the page has no buttons: %v", err)
	}
	reader := -1
	waitUntil(t, "a process reads the chat", func() bool {
		reader = slices.IndexFunc(servers, func(s *server) bool {
			_, metrics := get(t, "http://"+s.internal+"/metrics")
			return strings.Contains(metrics, "excubitor_chat_lease_held 1")
		})
		return reader >= 0
	})
	servers[reader].signal(t, syscall.SIGSTOP)
	frozen := clock.NewSystem().Now()
	f.fake.Press(5000, 5000, 1, body.Markup.Rows[0][0].Data)
	waitUntil(t, "the alert is acknowledged", func() bool {
		var acknowledged int
		f.row(t, "SELECT count(*) FROM alert_group WHERE status = 'acknowledged'", &acknowledged)
		return acknowledged == 1
	})
	took := clock.NewSystem().Now().Sub(frozen)
	f.goOn(t, servers[reader], servers[1-reader])
	if answers := requestsOf(f.fake, "answerCallbackQuery"); len(answers) != 1 {
		t.Errorf("the press got %d answers, want 1", len(answers))
	}
	return took
}

// The process freezes in the transaction that creates the page, with a lock on
// the alert group.
func freezeEngine(t *testing.T, f *fleet) time.Duration {
	t.Helper()
	first := f.start(t, allRoles)
	unlock := f.lock(t, "notification", "SHARE")
	f.mustSend(t, first, 0)
	f.waitForBlocked(t, "INSERT INTO notification")
	first.signal(t, syscall.SIGSTOP)
	frozen := clock.NewSystem().Now()
	unlock()
	second := f.start(t, allRoles)
	f.waitForPage(t, 0)
	took := clock.NewSystem().Now().Sub(frozen)
	f.goOn(t, first, second)
	return took
}

// The process freezes between the claim of a message and the request to
// Telegram. The others send new messages meanwhile. This one is theirs when
// its lease ends: before that, nobody can know that it was not sent.
func freezeNotifier(t *testing.T, f *fleet) time.Duration {
	t.Helper()
	second := f.start(t, "ingest,engine")
	f.mustSend(t, second, 0)
	waitUntil(t, "there is a page", func() bool {
		var pages int
		f.row(t, "SELECT count(*) FROM notification WHERE status = 'pending'", &pages)
		return pages == 1
	})
	unlock := f.lock(t, "chat_identity", "ACCESS EXCLUSIVE")
	first := f.start(t, "notifier")
	f.waitForBlocked(t, "CancelUnwantedPage")
	first.signal(t, syscall.SIGSTOP)
	frozen := clock.NewSystem().Now()
	unlock()
	third := f.start(t, "notifier")
	f.mustSend(t, second, 1)
	f.waitForPage(t, 1)
	took := clock.NewSystem().Now().Sub(frozen)
	f.settle(t, 90*time.Second) // ADR-0006: the page arrives within 90 seconds
	f.goOn(t, first, second, third)
	return took
}

// The test of EXC-390: two processes for each role take 50 alerts a second.
// Meanwhile one process of each role is killed at a random moment, and starts
// again. The source sends an alert again until it gets a 202, as Alertmanager
// does. No alert with a 202 may be lost. A message may only arrive twice if a
// process was sending it when it was killed.
func TestKilledProcessesLoseNothing(t *testing.T) {
	t.Parallel()
	count, small := rounds(t)
	if small {
		t.Skip("it takes a minute and eight processes; the nightly workflow runs it")
	}
	const perSecond, seconds = 50, 20
	var done, accepted, lost, duplicates, inFlight atomic.Int64
	t.Cleanup(func() {
		report(t, "kill -9 on each of the 4 roles under %d alerts a second: %d of %d rounds ended, %d alerts with a 202, %d lost, %d messages in flight at a kill, %d of them arrived twice",
			perSecond, done.Load(), count, accepted.Load(), lost.Load(), inFlight.Load(), duplicates.Load())
	})
	together := make(chan struct{}, 3)
	for round := range count {
		t.Run(fmt.Sprint("round ", round+1), func(t *testing.T) {
			t.Parallel()
			together <- struct{}{}
			defer func() { <-together }()
			f := newFleet(t)
			var mu sync.Mutex
			running := map[string][]*server{}
			roles := strings.Split(allRoles, ",")
			for _, role := range roles {
				running[role] = []*server{f.start(t, role), f.start(t, role)}
			}
			ingestOf := func(number int) *server {
				mu.Lock()
				defer mu.Unlock()
				return running["ingest"][number%2]
			}

			var work sync.WaitGroup
			wall := clock.NewSystem()
			began := wall.Now()
			until := func(moment time.Duration) { _ = wall.Sleep(t.Context(), moment-wall.Now().Sub(began)) }
			for alert := range perSecond * seconds {
				work.Go(func() {
					until(time.Duration(alert) * time.Second / perSecond)
					for try := range 100 {
						if status, err := f.send(t.Context(), ingestOf(alert+try), alert); err == nil && status == http.StatusAccepted {
							return
						}
						_ = wall.Sleep(t.Context(), 200*time.Millisecond)
					}
					t.Errorf("%s never got a 202", titleOf(alert))
				})
			}
			mayRepeat := map[string]bool{}
			for _, role := range roles {
				victim, moment := rand.IntN(2), time.Second+rand.N((seconds-2)*time.Second) //nolint:gosec // no secret
				work.Go(func() {
					until(moment)
					killed := running[role][victim] // only this goroutine changes it
					killed.signal(t, syscall.SIGKILL)
					<-killed.logged // it is gone
					t.Logf("killed %s %d after %v", role, victim+1, moment)
					var claimed []string
					if role == "notifier" {
						claimed = f.sending(t)
					}
					next := f.start(t, role)
					mu.Lock()
					running[role][victim] = next
					mu.Unlock()
					if role != "notifier" {
						return
					}
					// The other notifier has finished its messages by then. What
					// is left belonged to the killed one.
					_ = wall.Sleep(t.Context(), 10*time.Second)
					left := f.sending(t)
					for _, message := range claimed {
						if slices.Contains(left, message) {
							mayRepeat[message] = true
						}
					}
					inFlight.Add(int64(len(mayRepeat)))
				})
			}
			work.Wait()
			f.settle(t, 3*time.Minute)
			for _, role := range roles {
				for _, s := range running[role] {
					s.terminate(t)
				}
			}

			h := f.history(t)
			done.Add(1)
			accepted.Add(int64(h.accepted))
			lost.Add(int64(len(h.lost)))
			duplicates.Add(int64(len(h.duplicates)))
			if len(h.lost) != 0 || h.accepted != perSecond*seconds {
				t.Errorf("%d alerts got a 202, want %d; lost %q", h.accepted, perSecond*seconds, h.lost)
			}
			for _, message := range h.duplicates {
				if !mayRepeat[message] {
					t.Errorf("%q arrived twice, and no killed process was sending it", message)
				}
				mayRepeat[message] = false // once is enough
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
