// SPDX-License-Identifier: Apache-2.0

package breakglass_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sonphfs/excubitorhq/internal/app/breakglass"
	"github.com/sonphfs/excubitorhq/internal/clock"
	"github.com/sonphfs/excubitorhq/internal/notify"
	"github.com/sonphfs/excubitorhq/internal/notify/notifytest"
	"github.com/sonphfs/excubitorhq/internal/notify/telegram"
	"github.com/sonphfs/excubitorhq/internal/notify/telegram/faketelegram"
	"github.com/sonphfs/excubitorhq/internal/platform/db"
	"github.com/sonphfs/excubitorhq/internal/platform/db/dbtest"
	"github.com/sonphfs/excubitorhq/internal/platform/outbound"
)

var start = time.Date(2027, 1, 4, 9, 0, 0, 0, time.UTC)

// watched is a Watch whose time a test moves.
type watched struct {
	clock *clock.Fake
	mu    sync.Mutex
	down  bool
	slow  bool // a failing check takes all of its time
	log   bytes.Buffer
}

func (w *watched) set(down bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.down = down
}

func (w *watched) check(ctx context.Context) error {
	w.mu.Lock()
	down, slow := w.down, w.slow
	w.mu.Unlock()
	if !down {
		return nil
	}
	if slow {
		_ = w.clock.Sleep(ctx, 5*time.Second)
	}
	return errors.New("connection refused")
}

func watch(t *testing.T, channel notify.Channel) *watched {
	t.Helper()
	w := &watched{clock: clock.NewFake(start), slow: true}
	run(t, &breakglass.Watch{Check: w.check, Channel: channel, Recipient: "42", Server: "one", Clock: w.clock, Logger: slog.New(slog.NewTextHandler(&w.log, nil))})
	w.clock.BlockUntil(1)
	return w
}

func run(t *testing.T, w *breakglass.Watch) {
	t.Helper()
	ctx, stop := context.WithCancel(t.Context())
	ended := make(chan error, 1)
	go func() { ended <- w.Run(ctx) }()
	t.Cleanup(func() {
		stop()
		if err := <-ended; !errors.Is(err, context.Canceled) {
			t.Errorf("Run: %v", err)
		}
	})
}

func (w *watched) pass(d time.Duration) {
	for range int(d / time.Second) {
		w.clock.Advance(time.Second)
		w.clock.BlockUntil(1)
	}
}

func heads(sent []notifytest.Sent) string {
	var all []string
	for _, s := range sent {
		all = append(all, s.Content.Head)
	}
	return strings.Join(all, ", ")
}

func TestAnOutageIsReportedOnceAndItsEnd(t *testing.T) {
	t.Parallel()
	for second := range 10 { // the outage can begin at any time between two checks
		channel := notifytest.New(clock.NewFake(start))
		w := watch(t, channel)
		w.pass(20*time.Second + time.Duration(second)*time.Second)

		w.set(true)
		w.pass(49 * time.Second)
		if got := heads(channel.Sent()); got != "" {
			t.Fatalf("too early: %s", got)
		}
		w.pass(31 * time.Second) // 80 in all, which leaves 10 for a second try
		if got := heads(channel.Sent()); got != "Paging is down" {
			t.Fatalf("an outage from second %d, after 80 seconds: %q", second, got)
		}
		w.pass(time.Hour)
		w.set(false)
		w.pass(10 * time.Second)
		if got := heads(channel.Sent()); got != "Paging is down, Paging works again" {
			t.Fatalf("after the outage: %q", got)
		}
		w.pass(time.Hour)
		if got := channel.Sent(); len(got) != 2 {
			t.Errorf("messages without an outage: %s", heads(got))
		}
	}
}

func TestAShortOutageIsNotReported(t *testing.T) {
	t.Parallel()
	channel := notifytest.New(clock.NewFake(start))
	w := watch(t, channel)
	for range 5 {
		w.set(true)
		w.pass(45 * time.Second)
		w.set(false)
		w.pass(10 * time.Second)
	}
	if got := heads(channel.Sent()); got != "" {
		t.Errorf("messages: %s", got)
	}
}

func TestAFailedMessageIsSentAgain(t *testing.T) {
	t.Parallel()
	channel := notifytest.New(clock.NewFake(start))
	w := watch(t, channel)
	failure := errors.New("no network")
	channel.FailNext(failure, failure)
	w.set(true)
	w.pass(100 * time.Second)
	if got := heads(channel.Sent()); got != "Paging is down, Paging is down, Paging is down" {
		t.Errorf("tries, of which two fail: %q", got)
	}
	channel.FailNext(failure)
	w.set(false)
	w.pass(time.Minute)
	if got := heads(channel.Sent()[3:]); got != "Paging works again, Paging works again" {
		t.Errorf("tries after the outage, of which one fails: %q", got)
	}
}

func TestWithoutAChannelTheLogTells(t *testing.T) {
	t.Parallel()
	w := watch(t, nil)
	w.pass(30 * time.Minute)
	const missing = "the break-glass channel is not set up"
	if log := w.log.String(); strings.Count(log, missing) != 1 {
		t.Errorf("at the start:\n%s", log)
	}
	w.set(true)
	w.pass(2 * time.Hour)
	w.set(false)
	w.pass(20 * time.Second)
	log := w.log.String()
	if strings.Count(log, missing) != 3 || strings.Count(log, "paging is down: the database cannot be used") != 1 || strings.Count(log, "can be used again") != 1 {
		t.Errorf("after an outage:\n%s", log)
	}
}

// AC-N13-01 and AC-N13-02 with a real database and the Telegram adapter. Only
// the wait between two checks is not real.
func TestAnOutageOfPostgreSQL(t *testing.T) {
	t.Parallel()
	link, url := dbtest.NewLink(t, dbtest.New(t))
	health := &db.Health{URL: url, Options: db.Options{Name: "test", MaxConns: 1, StatementTimeout: time.Second}}
	t.Cleanup(health.Close) // after the end of the watch, which starts later
	fake := faketelegram.New(clock.NewSystem())
	server := httptest.NewServer(fake)
	defer server.Close()
	c := clock.NewFake(start)
	run(t, &breakglass.Watch{
		Check:   health.Check,
		Channel: telegram.New(server.URL, "1:made-up", outbound.Policy{Loopback: true}), Recipient: "42",
		Server: "excubitor-1", Clock: c, Logger: slog.New(slog.DiscardHandler),
	})
	texts := func() (all []string) {
		for _, r := range fake.Requests() {
			all = append(all, r.Shown.Text)
		}
		return all
	}
	c.BlockUntil(1)
	link.Cut()
	for _, wait := range []time.Duration{10 * time.Second, 50 * time.Second} { // each check takes 5 seconds more
		c.Advance(wait)
		c.BlockUntil(1)
	}
	if got := texts(); len(got) != 1 || !strings.Contains(got[0], "Paging is down") || !strings.Contains(got[0], "excubitor-1") || !strings.Contains(got[0], "2027-01-04 09:00:00 UTC") {
		t.Fatalf("70 seconds after the start of the outage: %q", got)
	}
	link.Restore()
	for range 2 {
		c.Advance(10 * time.Second)
		c.BlockUntil(1)
	}
	if got := texts(); len(got) != 2 || !strings.Contains(got[1], "Paging works again") {
		t.Errorf("after the outage: %q", got)
	}
}
