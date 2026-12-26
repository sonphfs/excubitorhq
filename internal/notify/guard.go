// SPDX-License-Identifier: Apache-2.0

package notify

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/sonphfs/excubitorhq/internal/clock"
)

const (
	// guardAfter failures in a row, a provider is left alone for guardPause.
	guardAfter = 5
	guardPause = 10 * time.Second
	// probeWait is for the messages that come while one tries the provider.
	probeWait = time.Second
)

// guarded is a circuit breaker.
type guarded struct {
	channel Channel
	clock   clock.Clock
	report  func(open bool, reason string)

	mu       sync.Mutex
	failures int       // in a row
	until    time.Time // the end of the pause; zero while the provider works
	probing  bool      // a message tries the provider after a pause
}

// Guarded returns a channel that stops asking a provider that has failed
// several times in a row, so that its messages do not all wait for a timeout.
// After a pause one message tries it again. Those held back are no attempts.
// Report hears when the pauses begin and when they are over.
//
// Put it around Limited. It belongs to one process.
func Guarded(channel Channel, c clock.Clock, report func(open bool, reason string)) Channel {
	return &guarded{channel: channel, clock: c, report: report}
}

func (g *guarded) Send(ctx context.Context, m Message) (string, error) {
	wait, probe := g.enter()
	if wait > 0 {
		return "", &SendError{Reason: "held back: the provider has failed several times in a row", RetryAfter: wait, Held: true}
	}
	id, err := g.channel.Send(ctx, m)
	g.leave(err, probe)
	return id, err
}

func (g *guarded) enter() (wait time.Duration, probe bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.until.IsZero() {
		return 0, false
	}
	if left := g.until.Sub(g.clock.Now()); left > 0 {
		return left, false
	}
	if g.probing {
		return probeWait, false
	}
	g.probing = true
	return 0, true
}

func (g *guarded) leave(err error, probe bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if probe {
		g.probing = false
	}
	if errors.Is(err, context.Canceled) || err != nil && Advice(err).Held {
		return // the provider was not asked
	}
	switch OutcomeOf(err) {
	case TimedOut, TemporaryFailure:
		g.failures++
		if !probe && (g.failures < guardAfter || !g.until.IsZero()) {
			return
		}
		began := g.until.IsZero()
		g.until = g.clock.Now().Add(guardPause)
		if began {
			g.report(true, Advice(err).Reason)
		}
	default: // it answers, even if it refuses this message
		g.failures = 0
		if !g.until.IsZero() {
			g.until = time.Time{}
			g.report(false, "")
		}
	}
}
