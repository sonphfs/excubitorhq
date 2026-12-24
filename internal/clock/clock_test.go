// SPDX-License-Identifier: Apache-2.0

package clock

import (
	"context"
	"errors"
	"testing"
	"time"
)

var (
	_ Clock = (*Real)(nil)
	_ Clock = (*Fake)(nil)
)

var start = time.Date(2027, 1, 4, 9, 0, 0, 0, time.UTC)

func TestRealFollowsItsSource(t *testing.T) {
	c, err := New(t.Context(), func(context.Context) (time.Time, error) { return start, nil })
	if err != nil {
		t.Fatal(err)
	}

	got := c.Now()

	if got.Before(start) || got.After(start.Add(time.Minute)) {
		t.Fatalf("Now() = %v, want shortly after %v", got, start)
	}
	if later := c.Now(); later.Before(got) {
		t.Fatalf("Now() went back from %v to %v", got, later)
	}
}

func TestRealKeepsTheLastReadingWhenTheSourceFails(t *testing.T) {
	errDown := errors.New("source is down")
	var fail bool
	c, err := New(t.Context(), func(context.Context) (time.Time, error) {
		if fail {
			return time.Time{}, errDown
		}
		return start, nil
	})
	if err != nil {
		t.Fatal(err)
	}

	fail = true
	if _, err := c.Sync(t.Context()); !errors.Is(err, errDown) {
		t.Fatalf("Sync() error = %v, want %v", err, errDown)
	}
	if got := c.Now(); got.Before(start) || got.After(start.Add(time.Minute)) {
		t.Fatalf("Now() = %v after a failed Sync, want shortly after %v", got, start)
	}
}

func TestNewFailsWhenTheSourceFails(t *testing.T) {
	errDown := errors.New("source is down")
	_, err := New(t.Context(), func(context.Context) (time.Time, error) { return time.Time{}, errDown })
	if !errors.Is(err, errDown) {
		t.Fatalf("New() error = %v, want %v", err, errDown)
	}
}

func TestSystemClockIsInUTC(t *testing.T) {
	c := NewSystem()
	if loc := c.Now().Location(); loc != time.UTC {
		t.Fatalf("Now() is in %v, want UTC", loc)
	}
	got, err := c.Sync(t.Context())
	if err != nil || got.Location() != time.UTC {
		t.Fatalf("Sync() = %v, %v, want a time in UTC", got, err)
	}
}

func TestSleepReturnsWhenTheContextEnds(t *testing.T) {
	clocks := map[string]Clock{"real": NewSystem(), "fake": NewFake(start)}
	for name, c := range clocks {
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			done := make(chan error, 1)
			go func() { done <- c.Sleep(ctx, time.Hour) }()
			cancel()
			if err := <-done; !errors.Is(err, context.Canceled) {
				t.Fatalf("Sleep() = %v, want %v", err, context.Canceled)
			}
		})
	}
}

// The sample test that EXC-116 asks for: 30 minutes pass in well under a
// second of real time.
func TestFakeAdvancesThirtyMinutesWithoutWaiting(t *testing.T) {
	realStart := time.Now()
	c := NewFake(start)
	woke := make(chan time.Time)
	go func() {
		if err := c.Sleep(context.Background(), 30*time.Minute); err != nil {
			t.Error(err)
		}
		woke <- c.Now()
	}()

	c.BlockUntil(1)
	c.Advance(29 * time.Minute)
	select {
	case <-woke:
		t.Fatal("the sleeper woke one minute early")
	default:
	}
	c.Advance(time.Minute)

	if got, want := <-woke, start.Add(30*time.Minute); !got.Equal(want) {
		t.Fatalf("woke at %v, want %v", got, want)
	}
	if took := time.Since(realStart); took >= time.Second {
		t.Fatalf("the test took %v, want under 1 second", took)
	}
}

func TestFakeTicker(t *testing.T) {
	c := NewFake(start)
	ticker := c.NewTicker(time.Second)

	for i := 1; i <= 3; i++ {
		c.Advance(time.Second)
		want := start.Add(time.Duration(i) * time.Second)
		if got := <-ticker.C(); !got.Equal(want) {
			t.Fatalf("tick %d = %v, want %v", i, got, want)
		}
	}

	// A receiver that does not keep up gets one tick, not five.
	c.Advance(5 * time.Second)
	<-ticker.C()
	select {
	case got := <-ticker.C():
		t.Fatalf("got a queued tick %v, want it dropped", got)
	default:
	}

	ticker.Stop()
	c.Advance(time.Minute)
	select {
	case got := <-ticker.C():
		t.Fatalf("got tick %v after Stop", got)
	default:
	}
}

func TestRealSleepAndTicker(t *testing.T) {
	c := NewSystem()
	before := c.Now()
	if err := c.Sleep(t.Context(), 2*time.Millisecond); err != nil {
		t.Fatal(err)
	}
	if waited := c.Now().Sub(before); waited < 2*time.Millisecond {
		t.Fatalf("Sleep returned after %v, want at least 2ms", waited)
	}
	if err := c.Sleep(t.Context(), 0); err != nil {
		t.Fatalf("Sleep(0) = %v, want nil", err)
	}

	ticker := c.NewTicker(time.Millisecond)
	defer ticker.Stop()
	select {
	case <-ticker.C():
	case <-time.After(10 * time.Second):
		t.Fatal("no tick within 10 seconds")
	}
}
