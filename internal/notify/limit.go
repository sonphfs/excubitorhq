// SPDX-License-Identifier: Apache-2.0

package notify

import (
	"context"
	"sync"
	"time"

	"github.com/sonphfs/excubitorhq/internal/clock"
)

// Limit is how fast a provider takes messages from one process. Zero means
// no limit.
type Limit struct {
	Every          time.Duration // between two messages
	EveryRecipient time.Duration // between two messages to the same recipient
}

const (
	// maxHold is how long a limited channel holds a message back. A message
	// that would wait longer goes back to the outbox, so that it is not in
	// the way of the others.
	maxHold = time.Second
	// maxRecipients is when the limiter forgets those that need no wait.
	maxRecipients = 1000
)

type limited struct {
	channel Channel
	clock   clock.Clock
	limit   Limit

	mu         sync.Mutex
	next       time.Time            // when the next message may go
	recipients map[string]time.Time // the same for each recipient
}

// Limited returns a channel that keeps to a limit. It also leaves a recipient
// alone for as long as the provider asks with SendError.RetryAfter.
func Limited(channel Channel, c clock.Clock, limit Limit) Channel {
	return &limited{channel: channel, clock: c, limit: limit, recipients: map[string]time.Time{}}
}

func (l *limited) Send(ctx context.Context, m Message) (string, error) {
	if err := l.wait(ctx, m.Recipient); err != nil {
		return "", err
	}
	id, err := l.channel.Send(ctx, m)
	if err != nil {
		if pause := Advice(err).RetryAfter; pause > 0 {
			l.mu.Lock()
			defer l.mu.Unlock()
			l.recipients[m.Recipient] = later(l.recipients[m.Recipient], l.clock.Now().Add(pause))
		}
	}
	return id, err
}

// wait returns when the message may go, or an error if that takes too long.
func (l *limited) wait(ctx context.Context, recipient string) error {
	deadline := l.clock.Now().Add(maxHold)
	for {
		l.mu.Lock()
		now := l.clock.Now()
		// A recipient that has to wait does not use up the turn of others.
		turn, mine := l.recipients[recipient], false
		if !turn.After(now) {
			turn = later(l.next, now)
			mine = !turn.After(deadline)
		}
		if mine {
			l.next = turn.Add(l.limit.Every)
			l.recipients[recipient] = turn.Add(l.limit.EveryRecipient)
			l.forget(now)
		}
		l.mu.Unlock()
		if turn.After(deadline) {
			return &SendError{Reason: "held back to keep to the rate limit", RetryAfter: turn.Sub(now)}
		}
		if turn.After(now) {
			if err := l.clock.Sleep(ctx, turn.Sub(now)); err != nil {
				return err
			}
		}
		if mine {
			return nil
		}
	}
}

func (l *limited) forget(now time.Time) {
	if len(l.recipients) <= maxRecipients {
		return
	}
	for recipient, next := range l.recipients {
		if !next.After(now) {
			delete(l.recipients, recipient)
		}
	}
}

func later(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}
