// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"errors"
	"log/slog"
	"net/http/httptest"
	"testing"
	"testing/synctest"
	"time"

	"github.com/sonphfs/excubitorhq/internal/clock"
)

func ready(h *Health) (int, string) {
	w := httptest.NewRecorder()
	h.Ready(w, nil)
	return w.Code, w.Body.String()
}

func TestReadinessFollowsTheLoop(t *testing.T) {
	health := NewHealth([]Role{Engine, API})
	health.Role(API).Set(true)
	if code, body := ready(health); code != 503 || body != "not ready: engine\n" {
		t.Errorf("before the start: %d %q", code, body)
	}

	fake := clock.NewFake(time.Date(2027, 1, 4, 9, 0, 0, 0, time.UTC))
	var fail error
	ctx, stop := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() {
		done <- Loop(ctx, fake, time.Second, nil, slog.New(slog.DiscardHandler), health.Role(Engine),
			func(context.Context, time.Time) error { return fail })
	}()
	for _, step := range []struct {
		err  error
		want int
	}{{errors.New("the database is away"), 200}, {nil, 503}, {nil, 200}} {
		fake.BlockUntil(1) // the loop sleeps, so fail is not being read
		if code, _ := ready(health); code != step.want {
			t.Errorf("status %d, want %d", code, step.want)
		}
		fail = step.err
		fake.Advance(time.Second)
	}
	fake.BlockUntil(1)
	stop()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Errorf("Loop returned %v", err)
	}
	if code, _ := ready(health); code != 503 {
		t.Errorf("status %d after the stop, want 503", code)
	}

	w := httptest.NewRecorder()
	if health.Live(w, nil); w.Code != 200 {
		t.Errorf("not live: %d", w.Code)
	}
	health.Role(Notifier).Set(true) // does not run here; must not panic
}

func TestAHintStartsATick(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		fake := clock.NewFake(time.Date(2027, 1, 4, 9, 0, 0, 0, time.UTC))
		hints := make(chan struct{}, 1)
		ticks := 0
		var fail error
		ctx, stop := context.WithCancel(t.Context())
		done := make(chan error, 1)
		go func() {
			done <- Loop(ctx, fake, time.Second, hints, slog.New(slog.DiscardHandler), nil, func(context.Context, time.Time) error {
				ticks++
				return fail
			})
		}()
		expect := func(want int, when string) {
			t.Helper()
			synctest.Wait() // until the loop sleeps
			if ticks != want {
				t.Errorf("%d ticks %s, want %d", ticks, when, want)
			}
		}
		expect(1, "at the start")
		hints <- struct{}{} // the clock stands still
		expect(2, "after a hint")
		fail = errors.New("the database is away")
		hints <- struct{}{}
		expect(3, "after the second hint")
		hints <- struct{}{}
		expect(3, "after a hint during a failure")
		fail = nil
		fake.Advance(time.Second)
		expect(5, "after the interval, which finds the hint still there")
		stop()
		if err := <-done; !errors.Is(err, context.Canceled) {
			t.Errorf("Loop returned %v", err)
		}
	})
}
