// SPDX-License-Identifier: Apache-2.0

package notifier

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sonphfs/excubitorhq/internal/app"
	"github.com/sonphfs/excubitorhq/internal/clock"
	"github.com/sonphfs/excubitorhq/internal/notify"
	"github.com/sonphfs/excubitorhq/internal/platform/obs"
	"github.com/sonphfs/excubitorhq/internal/store"
)

var start = time.Date(2027, 1, 4, 9, 0, 0, 0, time.UTC)

type result struct {
	status string
	at     time.Time
	detail string
}

type fakeOutbox struct {
	mu      sync.Mutex
	waiting []store.Notification
	results map[string]result
	lost    bool
	// unwanted is the ID of a page that nobody needs.
	unwanted string
	// closed holds the recipients of messages without buttons.
	closed []string
	// releases is the last one of each recipient.
	releases map[string]store.Release
	// seen says that the person got the page on another account.
	seen bool
	// covered says that the page has arrived in another way.
	covered bool
	// attempts is what the last retry has stored.
	attempts int
	// log has the tries to send, and unlogged makes it fail.
	log      []string
	unlogged bool
}

func (o *fakeOutbox) LogAttempt(_ context.Context, _ string, n store.Notification, a store.Attempt) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.unlogged {
		return errors.New("no database")
	}
	o.log = append(o.log, fmt.Sprintf("%s %d %s %q", n.ID, n.Attempt, a.Outcome, a.Error))
	return nil
}

func (o *fakeOutbox) ClaimNotifications(_ context.Context, _, _ string, _ time.Time, _ time.Duration, limit int32) ([]store.Notification, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	n := min(int(limit), len(o.waiting))
	claimed := o.waiting[:n]
	o.waiting = o.waiting[n:]
	return claimed, nil
}

func (o *fakeOutbox) record(ctx context.Context, id string, r result) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if o.lost {
		return store.ErrLeaseLost
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	o.results[id] = r
	return nil
}

func (o *fakeOutbox) CancelUnwanted(ctx context.Context, _ string, n store.Notification) (store.Unwanted, error) {
	if n.ID == o.unwanted {
		return store.NotFiring, ctx.Err()
	}
	return store.Wanted, ctx.Err()
}

func (o *fakeOutbox) DescribeGroup(_ context.Context, _, id string) (store.GroupDescription, error) {
	if id == "broken" {
		return store.GroupDescription{}, errors.New("no database")
	}
	return store.GroupDescription{Status: id}, nil
}

func (o *fakeOutbox) Buttons(context.Context, string, string) ([]store.Button, error) {
	return []store.Button{{Token: make([]byte, 16), Action: store.DoAcknowledge}}, nil
}

func (o *fakeOutbox) ReleaseSlot(_ context.Context, _ string, slot store.Slot, now time.Time, r store.Release) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.releases == nil {
		o.releases = map[string]store.Release{}
	}
	o.releases[slot.Recipient] = r
	return nil
}

func (o *fakeOutbox) ClaimEdit(context.Context, string, time.Time, time.Duration) (store.Edit, error) {
	return store.Edit{}, store.ErrNotFound
}

func (o *fakeOutbox) FinishEdit(ctx context.Context, _ string, e store.Edit, closed bool) error {
	return o.record(ctx, e.ID, result{detail: fmt.Sprint("closed ", closed)})
}

func (o *fakeOutbox) MarkSent(ctx context.Context, _ string, n store.Notification, now time.Time, id string) (bool, error) {
	if n.Closed {
		o.closed = append(o.closed, n.Recipient)
	}
	return !o.seen, o.record(ctx, n.ID, result{"sent", now, id})
}

func (o *fakeOutbox) MarkRetry(ctx context.Context, _ string, n store.Notification, next time.Time, reason string) error {
	o.attempts = n.Attempt
	return o.record(ctx, n.ID, result{"retry", next, reason})
}

func (o *fakeOutbox) MarkCovered(ctx context.Context, _ string, n store.Notification, now time.Time, enough int) (bool, error) {
	if !o.covered || n.Attempt <= enough {
		return false, ctx.Err()
	}
	return true, o.record(ctx, n.ID, result{status: "covered", at: now})
}

func (o *fakeOutbox) MarkFailed(ctx context.Context, _ string, n store.Notification, now time.Time, reason string) error {
	return o.record(ctx, n.ID, result{"failed", now, reason})
}

type channelFunc func(ctx context.Context, m notify.Message) (string, error)

func (f channelFunc) Send(ctx context.Context, m notify.Message) (string, error) { return f(ctx, m) }

func newNotifier(o *fakeOutbox, c clock.Clock, send channelFunc) *Notifier {
	o.results = map[string]result{}
	return &Notifier{Outbox: o, Clock: c, Logger: slog.New(slog.DiscardHandler), Channels: map[string]notify.Channel{"telegram": send}}
}

func TestResultsAreRecorded(t *testing.T) {
	answers := map[string]error{
		"ok":      nil,
		"limited": &notify.SendError{Reason: "slow down", RetryAfter: time.Minute},
		"down":    errors.New("no connection"),
		"blocked": &notify.SendError{Reason: "blocked", Permanent: true},
	}
	o := &fakeOutbox{}
	for name := range answers {
		o.waiting = append(o.waiting, store.Notification{Slot: store.Slot{Channel: "telegram", Recipient: name}, ID: name, Attempt: 3})
	}
	o.waiting = append(o.waiting, store.Notification{Slot: store.Slot{Channel: "pigeon"}, ID: "pigeon", Attempt: 1})
	n := newNotifier(o, clock.NewFake(start), func(_ context.Context, m notify.Message) (string, error) {
		return "id", answers[m.Recipient]
	})
	for _, item := range o.waiting {
		if err := n.send(t.Context(), item); err != nil {
			t.Fatal(err)
		}
	}
	want := map[string]result{
		"ok":      {"sent", start, "id"},
		"limited": {"retry", start.Add(time.Minute), "slow down"},
		"down":    {"retry", start.Add(8 * time.Second), "no connection"},
		"blocked": {"failed", start, "blocked"},
		"pigeon":  {"retry", start.Add(2 * time.Second), "the channel is not configured in this process"},
	}
	for name, w := range want {
		if got := o.results[name]; got != w {
			t.Errorf("%s: %+v, want %+v", name, got, w)
		}
	}
	logged := []string{
		`blocked 3 permanent_failure "blocked"`, `down 3 temporary_failure "no connection"`, `limited 3 rate_limited "slow down"`,
		`ok 3 accepted ""`, `pigeon 1 temporary_failure "the channel is not configured in this process"`,
	}
	if slices.Sort(o.log); !slices.Equal(o.log, logged) {
		t.Errorf("log of sends %q, want %q", o.log, logged)
	}

	o.lost = true
	if err := n.send(t.Context(), store.Notification{Slot: store.Slot{Channel: "telegram", Recipient: "ok"}, ID: "late"}); err != nil {
		t.Errorf("a lost lease stopped the notifier: %v", err)
	}
	if len(o.log) != 6 {
		t.Errorf("a send without its lease is missing in the log: %q", o.log)
	}
	o.lost, o.unlogged = false, true
	if err := n.send(t.Context(), store.Notification{Slot: store.Slot{Channel: "telegram", Recipient: "ok"}, ID: "unlogged"}); err != nil || o.results["unlogged"].status != "sent" {
		t.Errorf("a log that fails kept the result back: %v, %+v", err, o.results["unlogged"])
	}
}

// The times of docs/observability.md: only a page that an alert caused has
// them, once for the first attempt and once for the first acceptance.
func TestMeasuredTimes(t *testing.T) {
	const attempt, accepted = "excubitor_notification_first_attempt_delay_seconds", "excubitor_notification_accepted_delay_seconds"
	held := &notify.SendError{Reason: "held back", RetryAfter: 5 * time.Second, Held: true}
	for _, tt := range []struct {
		name               string
		item               store.Notification
		seen               bool
		answer             error
		attempts, accepted string // the sums, or empty for no observation
	}{
		{name: "first", item: store.Notification{Attempt: 1, CausedAt: start.Add(-3 * time.Second)}, attempts: "3", accepted: "5"},
		{name: "second account", item: store.Notification{Attempt: 1, CausedAt: start.Add(-3 * time.Second)}, seen: true, attempts: "3"},
		{name: "refused", item: store.Notification{Attempt: 1, CausedAt: start.Add(-3 * time.Second)}, answer: errors.New("down"), attempts: "3"},
		{name: "second try", item: store.Notification{Attempt: 2, CausedAt: start.Add(-3 * time.Second)}, accepted: "5"},
		{name: "of a later step", item: store.Notification{Attempt: 1}},
		{name: "held back", item: store.Notification{Attempt: 1, CausedAt: start.Add(-3 * time.Second)}, answer: held},
		{name: "taken over", item: store.Notification{Attempt: 2, TakenOver: true}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			c, metrics := clock.NewFake(start), obs.NewMetrics()
			o := &fakeOutbox{seen: tt.seen}
			n := newNotifier(o, c, func(context.Context, notify.Message) (string, error) {
				c.Advance(2 * time.Second)
				return "1", tt.answer
			})
			n.Metrics = metrics.Notifier()
			tt.item.ID, tt.item.Slot = "a", store.Slot{Channel: "telegram"}
			if err := n.send(t.Context(), tt.item); err != nil {
				t.Fatal(err)
			}
			got := scrape(metrics)
			want := []string{attempt + `_count{channel="telegram"} 0`, accepted + "_count 0", "excubitor_notifier_lease_expired_total 0"}
			if tt.attempts != "" {
				want[0] = attempt + `_sum{channel="telegram"} ` + tt.attempts
			}
			if tt.accepted != "" {
				want[1] = accepted + "_sum " + tt.accepted
			}
			if tt.item.TakenOver {
				want[2] = "excubitor_notifier_lease_expired_total 1"
			}
			for _, line := range want {
				if !strings.Contains(got, line+"\n") {
					t.Errorf("no line %s in\n%s", line, got)
				}
			}
			// Held back by the limit of this process: the provider has seen
			// no attempt, so the next one is the first again.
			if errors.Is(tt.answer, held) && (o.attempts != 0 || len(o.log) != 0) {
				t.Errorf("%d attempts are stored and %q logged, want none", o.attempts, o.log)
			}
		})
	}
}

func scrape(m *obs.Metrics) string {
	w := httptest.NewRecorder()
	m.Handler().ServeHTTP(w, httptest.NewRequest("GET", "/metrics", nil))
	return w.Body.String()
}

// A stop signal must not cut a send in half: the message would go out twice.
func TestStopWaitsForTheSendThatHasBegun(t *testing.T) {
	ctx, stop := context.WithCancel(t.Context())
	o := &fakeOutbox{waiting: []store.Notification{{Slot: store.Slot{Channel: "telegram"}, ID: "a"}}}
	n := newNotifier(o, clock.NewFake(start), func(ctx context.Context, _ notify.Message) (string, error) {
		stop()
		return "id", ctx.Err()
	})
	if err := n.Run(ctx); !errors.Is(err, context.Canceled) {
		t.Errorf("Run returned %v", err)
	}
	if o.results["a"].status != "sent" {
		t.Errorf("result = %+v, want sent", o.results["a"])
	}
}

// oneByOne gives out the messages of Telegram, one for each question.
type oneByOne struct{ *fakeOutbox }

func (o oneByOne) ClaimNotifications(ctx context.Context, org, channel string, now time.Time, lease time.Duration, _ int32) ([]store.Notification, error) {
	if channel != "telegram" {
		return nil, nil
	}
	return o.fakeOutbox.ClaimNotifications(ctx, org, channel, now, lease, 1)
}

// While one channel works through a long outbox, the others have nothing to
// do. That must not make the role look as if it did not work.
func TestTheRoleIsReadyWithALongOutbox(t *testing.T) {
	second, done := make(chan struct{}), make(chan struct{})
	c := clock.NewFake(start)
	o := &fakeOutbox{waiting: []store.Notification{{ID: "a", Attempt: 1}, {ID: "b", Attempt: 1}}}
	for i := range o.waiting {
		o.waiting[i].Slot = store.Slot{Channel: "telegram", Recipient: o.waiting[i].ID}
	}
	n := newNotifier(o, c, func(_ context.Context, m notify.Message) (string, error) {
		if m.Recipient == "b" {
			close(second)
			<-done
		}
		return "id", nil
	})
	health := app.NewHealth([]app.Role{app.Notifier})
	n.Outbox, n.Channels["email"], n.Status = oneByOne{o}, nil, health.Role(app.Notifier)
	ctx, stop := context.WithCancel(t.Context())
	var running sync.WaitGroup
	running.Go(func() { _ = n.Run(ctx) })
	defer func() { stop(); close(done); running.Wait() }()

	<-second
	c.BlockUntil(2) // the edits and the other channel
	c.Advance(pollInterval)
	c.BlockUntil(2)
	answer := httptest.NewRecorder()
	health.Ready(answer, httptest.NewRequestWithContext(t.Context(), "GET", "/readyz", nil))
	if answer.Code != 200 {
		t.Errorf("status %d, %s", answer.Code, answer.Body)
	}
}

func TestRetryWaitGrowsToALimit(t *testing.T) {
	for attempt, want := range map[int]time.Duration{1: 2 * time.Second, 2: 4 * time.Second, 5: 32 * time.Second, 9: 5 * time.Minute, 1000: 5 * time.Minute} {
		if got := retryWait(attempt); got != want {
			t.Errorf("attempt %d: %v, want %v", attempt, got, want)
		}
	}
}

// EXC-359: when does another channel make further tries needless?
func TestAPageThatHasArrivedInAnotherWay(t *testing.T) {
	for _, tt := range []struct {
		name    string
		page    bool
		attempt int
		covered bool
		answer  error
		want    result
	}{
		{"it has not", true, 4, false, errors.New("down"), result{"retry", start.Add(maxPageWait), "down"}},
		{"three tries are not over", true, 3, true, errors.New("down"), result{"retry", start.Add(8 * time.Second), "down"}},
		{"three tries are over", true, 4, true, nil, result{status: "covered", at: start}},
		{"no page", false, 5, true, errors.New("down"), result{"retry", start.Add(32 * time.Second), "down"}},
		{"held back", true, 3, true, &notify.SendError{Reason: "held", Held: true, RetryAfter: time.Second}, result{"retry", start.Add(time.Second), "held"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			o, sent := &fakeOutbox{covered: tt.covered}, 0
			n := newNotifier(o, clock.NewFake(start), func(context.Context, notify.Message) (string, error) { sent++; return "", tt.answer })
			item := store.Notification{Slot: store.Slot{Channel: "telegram", Recipient: "42"}, ID: "a", IsPage: tt.page, Attempt: tt.attempt}
			if err := n.send(t.Context(), item); err != nil {
				t.Fatal(err)
			}
			if got := o.results["a"]; got != tt.want {
				t.Errorf("%+v, want %+v", got, tt.want)
			}
			if gone := tt.want.status == "covered"; gone != (sent == 0) {
				t.Errorf("sent %d times", sent)
			}
			if _, ok := o.releases["42"]; !ok {
				t.Error("the queue of the chat was not released")
			}
		})
	}
}

// A process that was frozen after the claim must not send what another one
// has sent meanwhile (ADR-0006).
func TestASendNeedsEnoughOfItsLease(t *testing.T) {
	c, sent := clock.NewFake(start), 0
	o := &fakeOutbox{}
	n := newNotifier(o, c, func(context.Context, notify.Message) (string, error) { sent++; return "1", nil })
	item := store.Notification{Slot: store.Slot{Channel: "telegram"}, ID: "a", Until: start.Add(lease)}
	c.Advance(lease - lastStart + time.Second)
	if err := n.send(t.Context(), item); err != nil || sent != 0 || len(o.results) != 0 {
		t.Errorf("%v, sent %d times, recorded %v", err, sent, o.results)
	}
	item.Until = c.Now().Add(lease)
	if err := n.send(t.Context(), item); err != nil || sent != 1 {
		t.Errorf("%v, sent %d times", err, sent)
	}
}

func TestAnUnwantedPageIsNotSent(t *testing.T) {
	outbox := &fakeOutbox{waiting: []store.Notification{{Slot: store.Slot{Channel: "telegram"}, ID: "a"}, {Slot: store.Slot{Channel: "telegram"}, ID: "b"}}, results: map[string]result{}, unwanted: "a"}
	n := newNotifier(outbox, clock.NewFake(start), func(context.Context, notify.Message) (string, error) { return "1", nil })
	metrics := obs.NewMetrics()
	n.Metrics = metrics.Notifier()
	for _, item := range outbox.waiting {
		if err := n.send(t.Context(), item); err != nil {
			t.Fatal(err)
		}
	}
	if len(outbox.results) != 1 || outbox.results["b"].status != "sent" {
		t.Errorf("results %+v", outbox.results)
	}
	if got := scrape(metrics); !strings.Contains(got, `excubitor_notifier_skipped_total{reason="not_firing"} 1`+"\n") {
		t.Errorf("not counted:\n%s", got)
	}
}

// Buttons help, but a page must not wait for them.
func TestButtonsFitTheAlertGroup(t *testing.T) {
	buttons := map[string]int{}
	o := &fakeOutbox{}
	n := newNotifier(o, clock.NewFake(start), func(_ context.Context, m notify.Message) (string, error) {
		buttons[m.Recipient] = len(m.Buttons)
		return "id", nil
	})
	for _, group := range []string{"", "broken", "firing", "resolved"} {
		if err := n.send(t.Context(), store.Notification{Slot: store.Slot{Channel: "telegram", Recipient: group}, ID: "a", GroupID: group}); err != nil {
			t.Fatal(err)
		}
	}
	if len(buttons) != 4 || buttons["resolved"] != 0 || buttons[""] != 0 || buttons["broken"] != 0 || buttons["firing"] != 1 {
		t.Errorf("rows of buttons: %v", buttons)
	}
	// The news that an alert is resolved stays true, so it is never changed.
	if len(o.closed) != 1 || o.closed[0] != "resolved" {
		t.Errorf("closed messages: %q, want only that of the resolved group", o.closed)
	}
}

func TestAnEditThatFails(t *testing.T) {
	answers := map[string]error{"down": errors.New("no connection"), "gone": &notify.SendError{Reason: "no such message", Permanent: true}}
	o := &fakeOutbox{}
	n := newNotifier(o, clock.NewFake(start), func(_ context.Context, m notify.Message) (string, error) {
		return m.Replaces, answers[m.Replaces]
	})
	for id := range answers {
		if err := n.edit(t.Context(), store.Edit{Slot: store.Slot{Channel: "telegram"}, ID: id, ProviderMessageID: id, GroupID: "a"}); err != nil {
			t.Fatal(err)
		}
	}
	if _, finished := o.results["down"]; finished || o.results["gone"].detail != "closed true" {
		t.Errorf("results: %v; want one more try for down, and none for gone", o.results)
	}
}

// AC-B6-08: a chat that the provider wants to have a rest gets one, and every
// message counts for the pace of its chat.
func TestASendReleasesTheQueue(t *testing.T) {
	pace := func(recipient string) notify.Pace {
		if recipient == "group" {
			return notify.Pace{Every: 4 * time.Second, Burst: 5}
		}
		return notify.Pace{Every: time.Second}
	}
	o := &fakeOutbox{unwanted: "unwanted"}
	n := newNotifier(o, clock.NewFake(start), func(_ context.Context, m notify.Message) (string, error) {
		if m.Recipient == "busy" || m.Recipient == "busy edit" {
			return "", &notify.SendError{Reason: "slow down", RetryAfter: 30 * time.Second}
		}
		return "1", nil
	})
	n.Paces = map[string]func(string) notify.Pace{"telegram": pace}
	for _, name := range []string{"group", "person", "busy", "unwanted"} {
		if err := n.send(t.Context(), store.Notification{Slot: store.Slot{Channel: "telegram", Recipient: name}, ID: name}); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"edit", "busy edit"} {
		if err := n.edit(t.Context(), store.Edit{Slot: store.Slot{Channel: "telegram", Recipient: name}, GroupID: "firing"}); err != nil {
			t.Fatal(err)
		}
	}
	paused := start.Add(30 * time.Second)
	want := map[string]store.Release{
		"group": {Cost: 4 * time.Second, Slack: 16 * time.Second}, "person": {Cost: time.Second}, "unwanted": {},
		"busy": {Cost: time.Second, PausedUntil: paused}, "edit": {Cost: time.Second}, "busy edit": {Cost: time.Second, PausedUntil: paused},
	}
	if !maps.Equal(o.releases, want) {
		t.Errorf("releases\n%v\nwant\n%v", o.releases, want)
	}
}
