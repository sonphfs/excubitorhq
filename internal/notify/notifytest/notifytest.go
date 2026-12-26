// SPDX-License-Identifier: Apache-2.0

// Package notifytest has a notification channel for tests. It records every
// message and sends nothing (backlog task EXC-118).
package notifytest

import (
	"context"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/sonphfs/excubitorhq/internal/clock"
	"github.com/sonphfs/excubitorhq/internal/notify"
)

// Sent is one call to Send, whether it succeeded or not.
type Sent struct {
	notify.Message
	At time.Time
}

// Channel records messages. It implements notify.Channel.
type Channel struct {
	clock clock.Clock

	mu    sync.Mutex
	sent  []Sent
	edits []Sent
	errs  []error
	fails map[string]error // by recipient
	taken []Sent           // of those sent, what was accepted
	hold  chan struct{}    // closed to release the sends that wait
	held  int              // the sends that wait now
}

// New returns a channel that accepts everything and takes its times from c.
func New(c clock.Clock) *Channel { return &Channel{clock: c} }

// Send implements notify.Channel.
func (c *Channel) Send(ctx context.Context, m notify.Message) (string, error) {
	c.mu.Lock()
	if m.Replaces != "" {
		defer c.mu.Unlock()
		c.edits = append(c.edits, Sent{Message: m, At: c.clock.Now()})
		return m.Replaces, nil
	}
	c.sent = append(c.sent, Sent{Message: m, At: c.clock.Now()})
	id := strconv.Itoa(len(c.sent))
	var err error
	if len(c.errs) > 0 {
		err, c.errs = c.errs[0], c.errs[1:]
	}
	if err == nil {
		err = c.fails[m.Recipient]
	}
	hold := c.hold
	if hold != nil {
		c.held++
	}
	c.mu.Unlock()

	if hold != nil {
		select {
		case <-hold:
		case <-ctx.Done():
			c.mu.Lock()
			defer c.mu.Unlock()
			if c.hold == hold {
				c.held--
			}
			return "", ctx.Err()
		}
	}
	if err != nil {
		return "", err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.taken = append(c.taken, Sent{Message: m, At: c.clock.Now()})
	return id, nil
}

// Accepted returns the messages that did not fail, in the order of their
// acceptance.
func (c *Channel) Accepted() []Sent {
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.Clone(c.taken)
}

// FailFor makes every call for a recipient return err, until it is nil.
func (c *Channel) FailFor(recipient string, err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.fails == nil {
		c.fails = map[string]error{}
	}
	c.fails[recipient] = err
}

// Edits returns the changes of messages so far, oldest first. They always
// succeed, and are not among those of Sent.
func (c *Channel) Edits() []Sent {
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.Clone(c.edits)
}

// Sent returns the messages received so far, oldest first.
func (c *Channel) Sent() []Sent {
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.Clone(c.sent)
}

// FailNext makes the next calls return these errors, one each.
func (c *Channel) FailNext(errs ...error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.errs = append(c.errs, errs...)
}

// Hold makes every call from now on wait after it was recorded, like a
// provider that does not answer. The calls return after release.
func (c *Channel) Hold() (release func()) {
	hold := make(chan struct{})
	c.mu.Lock()
	defer c.mu.Unlock()
	c.hold = hold
	return sync.OnceFunc(func() {
		c.mu.Lock()
		defer c.mu.Unlock()
		if c.hold == hold {
			c.hold, c.held = nil, 0
		}
		close(hold)
	})
}

// Held returns how many calls wait for the release.
func (c *Channel) Held() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.held
}
