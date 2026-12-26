// SPDX-License-Identifier: Apache-2.0

package notifytest

import (
	"context"
	"errors"
	"reflect"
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
	message := notify.Message{Recipient: "42", Content: notify.Plain("x")}

	if _, err := c.Send(t.Context(), message); !errors.Is(err, broken) {
		t.Errorf("first call: %v", err)
	}
	if id, err := c.Send(t.Context(), message); err != nil || id != "2" {
		t.Errorf("second call: %q, %v", id, err)
	}
	if got := c.Sent(); len(got) != 2 || !reflect.DeepEqual(got[1], Sent{message, start}) {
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

func TestTheFakeKeepsTheContract(t *testing.T) {
	Contract(t, func(*testing.T) Provider {
		c := New(clock.NewSystem())
		var release func()
		failed := map[int]bool{} // the calls that did not deliver
		return Provider{
			Channel: channelFunc(func(ctx context.Context, m notify.Message) (string, error) {
				id, err := c.Send(ctx, m)
				if release != nil { // the provider is back
					release()
					release = nil
				}
				return id, err
			}), Recipient: "42",
			Delivered: func() (all []Delivered) {
				for i, sent := range c.Sent() {
					if !failed[i] {
						all = append(all, Delivered{sent.Recipient, sent.Content.Text()})
					}
				}
				return all
			},
			Fail: func(f Failure) {
				failed[len(c.Sent())] = true
				switch f {
				case Unavailable:
					c.FailNext(errors.New("status 503"))
				case Refused:
					c.FailNext(&notify.SendError{Reason: "no such chat", Permanent: true})
				case Throttled:
					c.FailNext(&notify.SendError{Reason: "slow down", RetryAfter: ThrottledFor})
				case Silent:
					release = c.Hold()
				}
			},
		}
	})
}

type channelFunc func(context.Context, notify.Message) (string, error)

func (f channelFunc) Send(ctx context.Context, m notify.Message) (string, error) { return f(ctx, m) }
