// SPDX-License-Identifier: Apache-2.0

package notify_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/sonphfs/excubitorhq/internal/clock"
	"github.com/sonphfs/excubitorhq/internal/notify"
)

type slowChannel struct {
	clock *clock.Fake
	err   error
}

func (c *slowChannel) Send(context.Context, notify.Message) (string, error) {
	c.clock.Advance(300 * time.Millisecond)
	return "7", c.err
}

func TestObserved(t *testing.T) {
	fake := clock.NewFake(time.Date(2027, 1, 4, 9, 0, 0, 0, time.UTC))
	inner := &slowChannel{clock: fake}
	var got []string
	channel := notify.Observed(inner, fake, func(o notify.Outcome, took time.Duration) { got = append(got, fmt.Sprint(o, " ", took)) })
	for _, err := range []error{
		nil,
		&notify.SendError{Reason: "slow down", RetryAfter: time.Second},
		&notify.SendError{Reason: "no answer", Timeout: true},
		fmt.Errorf("send: %w", context.DeadlineExceeded),
		errors.New("no connection"),
		&notify.SendError{Reason: "blocked", Permanent: true},
	} {
		inner.err = err
		if id, sent := channel.Send(t.Context(), notify.Message{}); id != "7" || !errors.Is(sent, err) {
			t.Errorf("the channel answers %s, %v instead of %v", id, sent, err)
		}
	}
	_, _ = channel.Send(t.Context(), notify.Message{Replaces: "7"})
	want := []string{"accepted 300ms", "rate_limited 300ms", "timeout 300ms", "timeout 300ms", "temporary_failure 300ms", "permanent_failure 300ms"}
	if !slices.Equal(got, want) {
		t.Errorf("reported %q, want %q", got, want)
	}
}
