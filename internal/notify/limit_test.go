// SPDX-License-Identifier: Apache-2.0

package notify_test

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/sonphfs/excubitorhq/internal/clock"
	"github.com/sonphfs/excubitorhq/internal/notify"
	"github.com/sonphfs/excubitorhq/internal/notify/notifytest"
)

var start = time.Date(2027, 1, 4, 9, 0, 0, 0, time.UTC)

func to(recipient string) notify.Message {
	return notify.Message{Recipient: recipient, Content: notify.Plain("x")}
}

func TestALimitSpacesTheMessages(t *testing.T) {
	fake := clock.NewFake(start)
	recorder := notifytest.New(fake)
	channel := notify.Limited(recorder, fake, notify.Limit{Every: 100 * time.Millisecond})
	const messages = 5
	var all sync.WaitGroup
	for i := range messages {
		all.Go(func() {
			if _, err := channel.Send(t.Context(), to(fmt.Sprint(i))); err != nil {
				t.Error(err)
			}
		})
	}
	for waiting := messages - 1; waiting > 0; waiting-- {
		fake.BlockUntil(waiting)
		fake.Advance(100 * time.Millisecond)
		for len(recorder.Sent()) < messages-waiting+1 { // the one whose turn it is
			if err := clock.NewSystem().Sleep(t.Context(), time.Millisecond); err != nil {
				t.Fatal(err)
			}
		}
	}
	all.Wait()
	for i, sent := range recorder.Sent() {
		if want := time.Duration(i) * 100 * time.Millisecond; sent.At.Sub(start) != want {
			t.Errorf("message %d after %v, want %v", i, sent.At.Sub(start), want)
		}
	}
}

func TestOneRecipientDoesNotHoldBackAnother(t *testing.T) {
	fake := clock.NewFake(start)
	recorder := notifytest.New(fake)
	channel := notify.Limited(recorder, fake, notify.Limit{EveryRecipient: 10 * time.Second})
	send := func(recipient string) *notify.SendError {
		t.Helper()
		_, err := channel.Send(t.Context(), to(recipient))
		if err == nil {
			return nil
		}
		return notify.Advice(err)
	}
	if err := send("a"); err != nil {
		t.Fatal(err)
	}
	fake.Advance(4 * time.Second)
	if err := send("a"); err == nil || err.RetryAfter != 6*time.Second || err.Permanent {
		t.Errorf("the second one: %+v", err)
	}
	if err := send("b"); err != nil {
		t.Error("somebody else:", err)
	}
	fake.Advance(6 * time.Second)
	if err := send("a"); err != nil {
		t.Error("after the wait:", err)
	}
	if got := len(recorder.Sent()); got != 3 {
		t.Errorf("%d calls of the channel, want 3", got)
	}
}

func TestAProviderThatAsksToWait(t *testing.T) {
	fake := clock.NewFake(start)
	recorder := notifytest.New(fake)
	channel := notify.Limited(recorder, fake, notify.Limit{})
	recorder.FailNext(&notify.SendError{Reason: "slow down", RetryAfter: 30 * time.Second})
	for range 3 { // the second and third do not reach the provider
		if _, err := channel.Send(t.Context(), to("a")); err == nil || notify.Advice(err).RetryAfter != 30*time.Second {
			t.Errorf("%v", err)
		}
	}
	if _, err := channel.Send(t.Context(), to("b")); err != nil {
		t.Error("somebody else:", err)
	}
	fake.Advance(30 * time.Second)
	if _, err := channel.Send(t.Context(), to("a")); err != nil {
		t.Error("after the wait:", err)
	}
	if got := len(recorder.Sent()); got != 3 {
		t.Errorf("%d calls of the channel, want 3", got)
	}
}

func TestAWaitEndsWithItsContext(t *testing.T) {
	fake := clock.NewFake(start)
	recorder := notifytest.New(fake)
	channel := notify.Limited(recorder, fake, notify.Limit{Every: time.Second})
	if _, err := channel.Send(t.Context(), to("a")); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := channel.Send(ctx, to("a")); !errors.Is(err, context.Canceled) || len(recorder.Sent()) != 1 {
		t.Errorf("%v, %d calls", err, len(recorder.Sent()))
	}
}

func TestManyRecipients(t *testing.T) {
	fake := clock.NewFake(start)
	recorder := notifytest.New(fake)
	channel := notify.Limited(recorder, fake, notify.Limit{EveryRecipient: 5 * time.Second})
	for i := range 3000 {
		if _, err := channel.Send(t.Context(), to(fmt.Sprint(i))); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := channel.Send(t.Context(), to("0")); err == nil {
		t.Error("it forgot a recipient that has to wait")
	}
}
