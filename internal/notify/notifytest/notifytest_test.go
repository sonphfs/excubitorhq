// SPDX-License-Identifier: Apache-2.0

package notifytest

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/sonphfs/excubitorhq/internal/clock"
	"github.com/sonphfs/excubitorhq/internal/notify"
)

func TestChannel(t *testing.T) {
	start := time.Date(2027, 1, 4, 9, 0, 0, 0, time.UTC)
	c := New(clock.NewFake(start))
	broken := errors.New("broken")
	c.FailNext(broken)
	message := notify.Message{Recipient: "42", Text: "x"}

	if _, err := c.Send(t.Context(), message); !errors.Is(err, broken) {
		t.Errorf("first call: %v", err)
	}
	if id, err := c.Send(t.Context(), message); err != nil || id != "2" {
		t.Errorf("second call: %q, %v", id, err)
	}
	if got := c.Sent(); len(got) != 2 || got[1] != (Sent{message, start}) {
		t.Errorf("sent = %+v", got)
	}
}

func TestHold(t *testing.T) {
	c := New(clock.NewSystem())
	release := c.Hold()
	done := make(chan error, 1)
	go func() {
		_, err := c.Send(t.Context(), notify.Message{})
		done <- err
	}()
	for c.Held() == 0 {
		if err := clock.NewSystem().Sleep(t.Context(), time.Millisecond); err != nil {
			t.Fatal(err)
		}
	}
	if len(done) > 0 {
		t.Fatal("the call returned while it was held")
	}
	release()
	release() // harmless
	if err := <-done; err != nil {
		t.Error(err)
	}

	c.Hold()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := c.Send(ctx, notify.Message{}); !errors.Is(err, context.Canceled) {
		t.Errorf("held call after the end of its context: %v", err)
	}
	if n := c.Held(); n != 0 {
		t.Errorf("%d calls held, want 0", n)
	}
}
