// SPDX-License-Identifier: Apache-2.0

package clock

import (
	"context"
	"sync"
	"time"
)

// Fake is a Clock for tests. Its time moves only when Advance is called.
type Fake struct {
	mu      sync.Mutex
	changed *sync.Cond // signalled when a waiter is added or removed
	now     time.Time
	waiters map[*waiter]struct{}
	seq     uint64
}

// waiter is one pending Sleep or one running ticker.
type waiter struct {
	due    time.Time
	seq    uint64        // order of creation, breaks ties between equal due times
	period time.Duration // zero for a Sleep
	ch     chan time.Time
}

// NewFake returns a fake clock that shows start.
func NewFake(start time.Time) *Fake {
	f := &Fake{now: start.UTC(), waiters: make(map[*waiter]struct{})}
	f.changed = sync.NewCond(&f.mu)
	return f
}

// Sync implements Clock. It returns the same value as Now.
func (f *Fake) Sync(ctx context.Context) (time.Time, error) {
	if err := ctx.Err(); err != nil {
		return time.Time{}, err
	}
	return f.Now(), nil
}

// Now implements Clock.
func (f *Fake) Now() time.Time {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.now
}

// Sleep implements Clock. It returns when Advance has moved the clock by d.
func (f *Fake) Sleep(ctx context.Context, d time.Duration) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if d <= 0 {
		return nil
	}
	w := f.add(d, 0)
	select {
	case <-w.ch:
		return nil
	case <-ctx.Done():
		f.remove(w)
		return ctx.Err()
	}
}

// NewTicker implements Clock.
func (f *Fake) NewTicker(d time.Duration) Ticker {
	if d <= 0 {
		panic("clock: non-positive interval for NewTicker")
	}
	return &fakeTicker{clock: f, w: f.add(d, d)}
}

// Advance moves the clock forward by d and fires every sleep and tick that
// falls due on the way, in time order. It panics if d is negative.
func (f *Fake) Advance(d time.Duration) {
	if d < 0 {
		panic("clock: cannot advance by a negative duration")
	}
	f.mu.Lock()
	defer f.mu.Unlock()

	target := f.now.Add(d)
	for {
		w := f.next(target)
		if w == nil {
			break
		}
		f.now = w.due
		select {
		case w.ch <- w.due:
		default: // a slow ticker receiver loses the tick
		}
		if w.period > 0 {
			w.due = w.due.Add(w.period)
		} else {
			delete(f.waiters, w)
		}
	}
	f.now = target
	f.changed.Broadcast()
}

// BlockUntil returns when at least n sleeps and tickers are waiting on the
// clock. A test calls it before Advance, so that the code under test has
// reached its wait.
func (f *Fake) BlockUntil(n int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for len(f.waiters) < n {
		f.changed.Wait()
	}
}

// Waiting returns how many sleeps and tickers are waiting on the clock.
func (f *Fake) Waiting() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.waiters)
}

func (f *Fake) add(d, period time.Duration) *waiter {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.seq++
	w := &waiter{due: f.now.Add(d), seq: f.seq, period: period, ch: make(chan time.Time, 1)}
	f.waiters[w] = struct{}{}
	f.changed.Broadcast()
	return w
}

func (f *Fake) remove(w *waiter) {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.waiters, w)
	f.changed.Broadcast()
}

// next returns the waiter that falls due first, at target or before it.
func (f *Fake) next(target time.Time) *waiter {
	var first *waiter
	for w := range f.waiters {
		if w.due.After(target) {
			continue
		}
		if first == nil || w.due.Before(first.due) || (w.due.Equal(first.due) && w.seq < first.seq) {
			first = w
		}
	}
	return first
}

type fakeTicker struct {
	clock *Fake
	w     *waiter
}

func (t *fakeTicker) C() <-chan time.Time { return t.w.ch }
func (t *fakeTicker) Stop()               { t.clock.remove(t.w) }
