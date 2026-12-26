// SPDX-License-Identifier: Apache-2.0

package notifytest

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sonphfs/excubitorhq/internal/clock"
	"github.com/sonphfs/excubitorhq/internal/notify"
)

// Failure is a way in which a provider does not take a message.
type Failure int

// The failures that every channel has to tell apart.
const (
	Unavailable Failure = iota // for a while, such as an answer 503
	Refused                    // for good, such as a recipient that does not exist
	Throttled                  // too many messages; wait for ThrottledFor
	Silent                     // the provider takes the connection and never answers
)

// ThrottledFor is the wait that a Throttled provider asks for.
const ThrottledFor = 7 * time.Second

// Provider is a channel together with the imitation of its provider.
type Provider struct {
	Channel   notify.Channel
	Recipient string
	// Secret is what the channel signs in with. No error may show it. Empty
	// if there is none.
	Secret string
	// Delivered returns the messages that the provider has accepted.
	Delivered func() []Delivered
	// Fail makes the provider treat the next message this way.
	Fail func(Failure)
}

// Delivered is a message as a person sees it.
type Delivered struct {
	Recipient string
	Text      string // without markup
}

// Contract checks what the notifier expects of every channel (backlog task
// EXC-194). New makes a channel with a provider of its own for each test.
func Contract(t *testing.T, create func(t *testing.T) Provider) {
	t.Helper()
	run := func(name string, test func(t *testing.T, p Provider)) {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			test(t, create(t))
		})
	}

	run("a message arrives as it is", func(t *testing.T, p Provider) {
		const text = "FIRING critical\n<b>Disk</b> & *more* _x_ [a](b) \\ {{.}} %s\n\nĠ 日本 🔥"
		id, err := p.Channel.Send(t.Context(), notify.Message{Recipient: p.Recipient, Content: notify.Plain(text)})
		if err != nil || id == "" {
			t.Fatalf("id %q, error %v", id, err)
		}
		if got := p.Delivered(); len(got) != 1 || got[0].Recipient != p.Recipient || got[0].Text != text {
			t.Errorf("delivered %+v, want %q", got, text)
		}
	})

	run("a long text is cut, not refused", func(t *testing.T, p Provider) {
		if _, err := p.Channel.Send(t.Context(), notify.Message{Recipient: p.Recipient, Content: notify.Plain("FIRING critical\n" + strings.Repeat("🔥 long ", 20_000) + strings.Repeat("\n🔥 lines", 20_000))}); err != nil {
			t.Fatal(err)
		}
		if got := p.Delivered(); len(got) != 1 || !strings.HasPrefix(got[0].Text, "FIRING critical\n") {
			t.Error("the start of the text did not arrive")
		}
	})

	run("messages at the same time", func(t *testing.T, p Provider) {
		const messages = 10 // as many as the notifier sends at once
		var mu sync.Mutex
		ids := map[string]bool{}
		var all sync.WaitGroup
		for i := range messages {
			all.Go(func() {
				id, err := p.Channel.Send(t.Context(), notify.Message{Recipient: p.Recipient, Content: notify.Plain(fmt.Sprint("message ", i))})
				if err != nil {
					t.Error(err)
				}
				mu.Lock()
				defer mu.Unlock()
				ids[id] = true
			})
		}
		all.Wait()
		texts := map[string]bool{}
		for _, m := range p.Delivered() {
			texts[m.Text] = true
		}
		if len(ids) != messages || len(texts) != messages {
			t.Errorf("%d different identifiers and %d different texts, want %d", len(ids), len(texts), messages)
		}
	})

	for name, tt := range map[string]struct {
		failure   Failure
		permanent bool
		wait      time.Duration
	}{
		"an outage may be tried again":   {Unavailable, false, 0},
		"a refusal is for good":          {Refused, true, 0},
		"a limit says how long it holds": {Throttled, false, ThrottledFor},
		"a provider that never answers":  {Silent, false, 0},
	} {
		run(name, func(t *testing.T, p Provider) {
			p.Fail(tt.failure)
			ctx := t.Context()
			if tt.failure == Silent {
				var cancel context.CancelFunc
				ctx, cancel = context.WithTimeout(ctx, 100*time.Millisecond)
				defer cancel()
			}
			began := clock.NewSystem().Now()
			_, err := p.Channel.Send(ctx, notify.Message{Recipient: p.Recipient, Content: notify.Plain("x")})
			if err == nil {
				t.Fatal("no error")
			}
			if took := clock.NewSystem().Now().Sub(began); took > 5*time.Second {
				t.Errorf("it returned %v after its context ended", took)
			}
			if advice := notify.Advice(err); advice.Permanent != tt.permanent || advice.RetryAfter != tt.wait {
				t.Errorf("advice %+v, want permanent %t and a wait of %v", advice, tt.permanent, tt.wait)
			}
			if p.Secret != "" && strings.Contains(fmt.Sprintf("%v %+v %#v", err, err, err), p.Secret) {
				t.Error("the error shows the secret")
			}
			// The channel works on.
			if _, err := p.Channel.Send(t.Context(), notify.Message{Recipient: p.Recipient, Content: notify.Plain("next")}); err != nil {
				t.Error("the next message:", err)
			}
		})
	}
}
