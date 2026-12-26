// SPDX-License-Identifier: Apache-2.0

package notify_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/sonphfs/excubitorhq/internal/clock"
	"github.com/sonphfs/excubitorhq/internal/notify"
)

func TestAProviderThatFailsIsLeftAlone(t *testing.T) {
	t.Parallel()
	var (
		c        = clock.NewFake(time.Date(2027, 1, 4, 9, 0, 0, 0, time.UTC))
		answer   error
		asked    int
		during   func()
		reported []bool
	)
	const after, pause, probe = 5, 10 * time.Second, time.Second
	g := notify.Guarded(channelFunc(func(context.Context, notify.Message) (string, error) {
		asked++
		if during != nil {
			during()
		}
		return "1", answer
	}), c, func(open bool, _ string) { reported = append(reported, open) })
	var last error
	send := func(count int) {
		for range count {
			_, last = g.Send(t.Context(), notify.Message{})
		}
	}
	expect := func(step string, wantAsked int, wantReported ...bool) {
		t.Helper()
		if asked != wantAsked || len(reported) != len(wantReported) || len(reported) > 0 && reported[len(reported)-1] != wantReported[len(wantReported)-1] {
			t.Fatalf("%s: asked %d times, want %d; reported %v, want %v", step, asked, wantAsked, reported, wantReported)
		}
	}

	down := errors.New("down")
	answer = down
	send(after - 1)
	// Each of these is an answer: the provider works.
	for _, answer = range []error{nil, &notify.SendError{Permanent: true}, &notify.SendError{RetryAfter: time.Minute}} {
		send(1)
		answer, asked = down, 0
		send(after - 1)
	}
	expect("short failures", after-1)
	answer = &notify.SendError{Held: true, RetryAfter: time.Second} // says nothing about it
	send(3)
	answer = &notify.SendError{Timeout: true}
	send(1)
	expect("a row of failures", after+3, true)

	answer = nil
	send(1)
	if advice := notify.Advice(last); !advice.Held || advice.RetryAfter != pause {
		t.Errorf("in the pause: %+v", advice)
	}
	c.Advance(pause - time.Second)
	send(1)
	expect("in the pause", after+3, true)

	// One message tries the provider, and the others wait for it.
	c.Advance(time.Second)
	answer = down
	during = func() {
		during = nil
		send(1)
		if advice := notify.Advice(last); !advice.Held || advice.RetryAfter != probe {
			t.Errorf("during the probe: %+v", advice)
		}
	}
	send(2) // the second is held back again
	expect("a probe that fails", after+4, true)
	c.Advance(pause)
	answer = &notify.SendError{Held: true, RetryAfter: time.Second}
	send(1)
	answer = nil
	send(3)
	expect("the provider is back", after+8, true, false)
	answer = down
	send(after)
	expect("the next outage", 2*after+8, true, false, true)
}

type channelFunc func(ctx context.Context, m notify.Message) (string, error)

func (f channelFunc) Send(ctx context.Context, m notify.Message) (string, error) { return f(ctx, m) }
