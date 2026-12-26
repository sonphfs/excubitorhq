// SPDX-License-Identifier: Apache-2.0

package chat

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http/httptest"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sonphfs/excubitorhq/internal/clock"
	"github.com/sonphfs/excubitorhq/internal/notify/telegram"
	"github.com/sonphfs/excubitorhq/internal/notify/telegram/faketelegram"
	"github.com/sonphfs/excubitorhq/internal/platform/db/dbtest"
	"github.com/sonphfs/excubitorhq/internal/platform/outbound"
	"github.com/sonphfs/excubitorhq/internal/store"
)

var start = time.Date(2027, 1, 4, 9, 0, 0, 0, time.UTC)

const token = "7:made-up"

func newStore(t *testing.T) *store.Store {
	t.Helper()
	s := store.New(dbtest.Open(t, dbtest.New(t)))
	if err := s.EnsureDefault(t.Context(), "generic", start); err != nil {
		t.Fatal(err)
	}
	return s
}

// record keeps the texts of all messages that any reader has handled.
type record struct {
	mu     sync.Mutex
	texts  []string
	stored int // how many of them are committed
}

func (r *record) handle(_ context.Context, _ *store.Store, u telegram.Update) (func(context.Context) error, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.texts = append(r.texts, u.Message.Text)
	return func(context.Context) error {
		r.mu.Lock()
		defer r.mu.Unlock()
		r.stored++
		return nil
	}, nil
}

func (r *record) committed() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.stored
}

func (r *record) all() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.texts)
}

func newPoller(t *testing.T, s *store.Store, c clock.Clock, source Source, r *record) *Poller {
	t.Helper()
	p := &Poller{Source: source, Store: s, Clock: c, Logger: slog.New(slog.NewTextHandler(t.Output(), nil)), OrganizationID: store.Default.OrganizationID, BotID: telegram.BotID(token), Handle: r.handle}
	p.start()
	return p
}

// EXC-213: two replicas, no getUpdates error, no update handled twice.
//
// AC-B6-09.
func TestTwoReadersHandleEachUpdateOnce(t *testing.T) {
	t.Parallel()
	s, system := newStore(t), clock.NewSystem()
	fake := faketelegram.New(system)
	server := httptest.NewServer(fake)
	t.Cleanup(server.Close)
	var got record
	run := func() (stop func()) {
		ctx, cancel := context.WithCancel(t.Context())
		done := make(chan struct{})
		p := newPoller(t, s, system, telegram.New(server.URL, token, outbound.Policy{Loopback: true}), &got)
		go func() { defer close(done); _ = p.Run(ctx) }()
		return func() { cancel(); <-done }
	}
	stops := []func(){run(), run()}
	defer func() {
		for _, stop := range stops {
			stop()
		}
	}()
	// A reader that is stopped before the commit leaves the update to the
	// other one, which rightly handles it again. So wait for the commit.
	wait := func(count int) {
		t.Helper()
		ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
		defer cancel()
		for got.committed() < count {
			if system.Sleep(ctx, 5*time.Millisecond) != nil {
				t.Fatalf("%d messages are handled, want %d", got.committed(), count)
			}
		}
	}

	var want []string
	write := func(count int) {
		for range count {
			want = append(want, fmt.Sprint("message ", len(want)))
			fake.Write(5, "ann", want[len(want)-1])
		}
	}
	write(50)
	wait(50)
	// Whichever of them reads: the other goes on without waiting for the
	// end of the lease.
	for i := range stops {
		stops[i]()
		write(5)
		stops[i] = run()
		wait(len(want))
	}
	if texts := got.all(); !slices.Equal(texts, want) {
		t.Errorf("handled %q, want %q", texts, want)
	}
	for _, r := range fake.Requests() {
		t.Errorf("%s answered %d", r.Method, r.Status)
	}
}

type source func(next int64) ([]telegram.Update, error)

func (s source) Updates(_ context.Context, next int64) ([]telegram.Update, error) { return s(next) }

func updates(ids ...int64) (all []telegram.Update) {
	for _, id := range ids {
		all = append(all, telegram.Update{ID: id, Message: &telegram.Message{Text: fmt.Sprint(id)}})
	}
	return all
}

func TestAReaderThatDisappears(t *testing.T) {
	t.Parallel()
	s, c := newStore(t), clock.NewFake(start)
	var got record
	var asked []int64
	answer := func(ids ...int64) source {
		return func(next int64) ([]telegram.Update, error) {
			asked = append(asked, next)
			return updates(ids...), nil
		}
	}
	tick := func(p *Poller) {
		t.Helper()
		if err := p.tick(t.Context(), c.Now()); err != nil {
			t.Fatal(err)
		}
	}
	second := newPoller(t, s, c, answer(12), &got)
	// The first one loses the lease while it waits for Telegram, as if its
	// machine had slept.
	first := newPoller(t, s, c, source(func(next int64) ([]telegram.Update, error) {
		asked = append(asked, next)
		if next == 0 {
			return updates(10, 11), nil
		}
		c.Advance(leaseTime)
		tick(second)
		return updates(13), nil // is not done, but not for this one to do
	}), &got)

	tick(first)
	c.Advance(leaseTime - time.Second)
	tick(second) // too early
	if err := first.tick(t.Context(), c.Now()); err != nil && !errors.Is(err, errLeaseLost) {
		t.Fatal(err)
	}
	if want := []string{"10", "11", "12"}; !slices.Equal(got.all(), want) {
		t.Errorf("handled %q, want %q", got.all(), want)
	}
	if want := []int64{0, 12, 12}; !slices.Equal(asked, want) {
		t.Errorf("asked for %d, want %d", asked, want)
	}

	// Telegram can count from a lower number after a quiet week.
	c.Advance(8 * 24 * time.Hour)
	third := newPoller(t, s, c, answer(3), &got)
	tick(third)
	tick(third) // gets number 3 once more, which must change nothing
	if last := got.all(); len(last) != 4 || last[3] != "3" || asked[len(asked)-2] != 0 {
		t.Errorf("after a quiet week: handled %q, asked for %d", last, asked)
	}
}

func TestAnUpdateThatFailsIsTriedAgain(t *testing.T) {
	t.Parallel()
	s, c := newStore(t), clock.NewFake(start)
	var got record
	p := newPoller(t, s, c, source(func(next int64) ([]telegram.Update, error) { return updates(max(next, 10)), nil }), &got)
	handle, broken := p.Handle, errors.New("broken")
	p.Handle = func(context.Context, *store.Store, telegram.Update) (func(context.Context) error, error) {
		return nil, broken
	}
	if err := p.tick(t.Context(), start); !errors.Is(err, broken) {
		t.Fatalf("error %v", err)
	}
	// An answer that does not arrive changes nothing: the work is done.
	p.Handle = func(ctx context.Context, tx *store.Store, u telegram.Update) (func(context.Context) error, error) {
		_, _ = handle(ctx, tx, u)
		return func(context.Context) error { return broken }, nil
	}
	for range 2 {
		if err := p.tick(t.Context(), start); err != nil {
			t.Fatal(err)
		}
	}
	if want := []string{"10", "11"}; !slices.Equal(got.all(), want) {
		t.Errorf("handled %q, want %q", got.all(), want)
	}
}

// EXC-361: the reader loses the database, but not Telegram, while it waits
// for updates.
func TestAReaderWithoutDatabaseLosesTheLease(t *testing.T) {
	t.Parallel()
	databaseURL, c := dbtest.New(t), clock.NewFake(start)
	link, throughLink := dbtest.NewLink(t, databaseURL)
	pool := dbtest.Open(t, databaseURL)
	s := store.New(pool)
	if err := s.EnsureDefault(t.Context(), "generic", start); err != nil {
		t.Fatal(err)
	}
	var got record
	waiting := make(chan struct{})
	first := newPoller(t, store.New(dbtest.Open(t, throughLink)), c, nil, &got)
	first.Source = waitingSource(func(ctx context.Context) ([]telegram.Update, error) {
		close(waiting)
		<-ctx.Done()
		return updates(10), nil // arrives all the same
	})
	second := newPoller(t, s, c, source(func(next int64) ([]telegram.Update, error) { return updates(max(next, 10)), nil }), &got)
	var held [2]atomic.Bool
	first.Held, second.Held = held[0].Store, held[1].Store
	take := func() {
		t.Helper()
		if err := second.tick(t.Context(), c.Now()); err != nil {
			t.Fatal(err)
		}
	}

	ended := make(chan error)
	go func() { ended <- first.tick(t.Context(), start) }()
	<-waiting
	// While the database is there, one long wait for updates keeps the lease.
	expires := func() (at time.Time) {
		t.Helper()
		if err := pool.QueryRow(t.Context(), "SELECT lease_expires_at FROM chat_update_lease").Scan(&at); err != nil {
			t.Fatal(err)
		}
		return at
	}
	for range 2 * leaseTime / renewInterval {
		before := expires()
		c.BlockUntil(2)
		c.Advance(renewInterval)
		for !expires().After(before) {
			if clock.NewSystem().Sleep(t.Context(), time.Millisecond) != nil {
				t.Fatal("the lease is not extended")
			}
		}
	}
	take()
	if !held[0].Load() || held[1].Load() || len(got.all()) != 0 {
		t.Fatalf("the first reader has the lease: %t, the second: %t; handled %q", held[0].Load(), held[1].Load(), got.all())
	}

	link.Cut()
	c.Advance(leaseTime)
	if err := <-ended; !errors.Is(err, errLeaseLost) {
		t.Errorf("the first reader ends with %v", err)
	}
	take()
	link.Restore()
	if held[0].Load() || !held[1].Load() {
		t.Errorf("the first reader has the lease: %t, the second: %t", held[0].Load(), held[1].Load())
	}
	// The first reader finds the second at work. Until then it may use up
	// connections that were cut, as Run does by trying again.
	for err := first.tick(t.Context(), c.Now()); err != nil; err = first.tick(t.Context(), c.Now()) {
		if clock.NewSystem().Sleep(t.Context(), time.Millisecond) != nil {
			t.Fatal(err)
		}
	}
	take()
	if want := []string{"10", "11"}; !slices.Equal(got.all(), want) {
		t.Errorf("handled %q, want %q", got.all(), want)
	}
}

type waitingSource func(ctx context.Context) ([]telegram.Update, error)

func (s waitingSource) Updates(ctx context.Context, _ int64) ([]telegram.Update, error) {
	return s(ctx)
}
