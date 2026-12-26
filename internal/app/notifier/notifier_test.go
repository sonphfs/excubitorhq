// SPDX-License-Identifier: Apache-2.0

package notifier

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/sonphfs/excubitorhq/internal/clock"
	"github.com/sonphfs/excubitorhq/internal/notify"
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
}

func (o *fakeOutbox) ClaimNotifications(_ context.Context, _ string, _ time.Time, _ time.Duration, limit int32) ([]store.Notification, error) {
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

func (o *fakeOutbox) CancelUnwanted(ctx context.Context, _ string, n store.Notification) (bool, error) {
	return n.ID == o.unwanted, ctx.Err()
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

func (o *fakeOutbox) ClaimEdits(context.Context, string, time.Time, time.Duration, int32) ([]store.Edit, error) {
	return nil, nil
}

func (o *fakeOutbox) FinishEdit(ctx context.Context, _ string, e store.Edit, closed bool) error {
	return o.record(ctx, e.ID, result{detail: fmt.Sprint("closed ", closed)})
}

func (o *fakeOutbox) MarkSent(ctx context.Context, _ string, n store.Notification, now time.Time, id string) error {
	if n.Closed {
		o.closed = append(o.closed, n.Recipient)
	}
	return o.record(ctx, n.ID, result{"sent", now, id})
}

func (o *fakeOutbox) MarkRetry(ctx context.Context, _ string, n store.Notification, next time.Time, reason string) error {
	return o.record(ctx, n.ID, result{"retry", next, reason})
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
		o.waiting = append(o.waiting, store.Notification{ID: name, Recipient: name, Channel: "telegram", Attempt: 3})
	}
	o.waiting = append(o.waiting, store.Notification{ID: "pigeon", Channel: "pigeon", Attempt: 1})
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
	o.lost = true
	if err := n.send(t.Context(), store.Notification{Recipient: "ok", Channel: "telegram"}); err != nil {
		t.Errorf("a lost lease stopped the notifier: %v", err)
	}
}

// A stop signal must not cut a send in half: the message would go out twice.
func TestStopWaitsForTheSendThatHasBegun(t *testing.T) {
	ctx, stop := context.WithCancel(t.Context())
	o := &fakeOutbox{waiting: []store.Notification{{ID: "a", Channel: "telegram"}}}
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

func TestRetryWaitGrowsToALimit(t *testing.T) {
	for attempt, want := range map[int]time.Duration{1: 2 * time.Second, 2: 4 * time.Second, 5: 32 * time.Second, 9: 5 * time.Minute, 1000: 5 * time.Minute} {
		if got := retryWait(attempt); got != want {
			t.Errorf("attempt %d: %v, want %v", attempt, got, want)
		}
	}
}

func TestAnUnwantedPageIsNotSent(t *testing.T) {
	outbox := &fakeOutbox{waiting: []store.Notification{{ID: "a", Channel: "telegram"}, {ID: "b", Channel: "telegram"}}, results: map[string]result{}, unwanted: "a"}
	n := newNotifier(outbox, clock.NewFake(start), func(context.Context, notify.Message) (string, error) { return "1", nil })
	for _, item := range outbox.waiting {
		if err := n.send(t.Context(), item); err != nil {
			t.Fatal(err)
		}
	}
	if len(outbox.results) != 1 || outbox.results["b"].status != "sent" {
		t.Errorf("results %+v", outbox.results)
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
		if err := n.send(t.Context(), store.Notification{ID: "a", Channel: "telegram", Recipient: group, GroupID: group}); err != nil {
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
		if err := n.edit(t.Context(), store.Edit{ID: id, Channel: "telegram", ProviderMessageID: id, GroupID: "a"}); err != nil {
			t.Fatal(err)
		}
	}
	if _, finished := o.results["down"]; finished || o.results["gone"].detail != "closed true" {
		t.Errorf("results: %v; want one more try for down, and none for gone", o.results)
	}
}
