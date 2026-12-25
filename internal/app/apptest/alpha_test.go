// SPDX-License-Identifier: Apache-2.0

package apptest

import (
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// The tests in this file are the two-replica suite of the alpha (backlog
// task EXC-197).

func TestAThousandEventsAreOnePage(t *testing.T) {
	t.Parallel()
	c := New(t, 2)
	c.Escalate(t, 0, "ann")
	const events, senders = 1000, 20
	var sending sync.WaitGroup
	for sender := range senders {
		sending.Go(func() {
			for range events / senders {
				if err := c.Replicas[sender%2].Alert(t.Context(), "the disk is full", Start); err != nil {
					t.Error(err)
					return
				}
			}
		})
	}
	// The engines and notifiers of both work while the events come in.
	done := make(chan struct{})
	go func() { sending.Wait(); close(done) }()
	for sent := false; !sent; {
		select {
		case <-done:
			sent = true
		default:
		}
		c.Tick(t, 10*time.Millisecond)
	}
	for range 5 {
		c.Tick(t, time.Second)
	}
	if got := c.count(t, "SELECT count(*) FROM alert_group"); got != 1 {
		t.Errorf("%d alert groups, want 1", got)
	}
	if got := c.count(t, "SELECT sum(event_count)::int FROM alert_group"); got != events {
		t.Errorf("the counter shows %d events, want %d", got, events)
	}
	if got := c.pages(); got != "ann" {
		t.Errorf("pages to %q, want one to ann", got)
	}
}

// The next step comes at its time, whichever replica dies.
func TestAKillDuringAnEscalation(t *testing.T) {
	t.Parallel()
	for victim := range 2 {
		t.Run(fmt.Sprint("replica ", victim+1), func(t *testing.T) {
			t.Parallel()
			c := New(t, 2)
			c.Escalate(t, 0, "ann", "bob")
			c.Alert(t, "the disk is full")
			for range 30 {
				c.Tick(t, time.Second)
			}
			c.Replicas[victim].Kill(nil)
			for range 60 {
				c.Tick(t, time.Second)
			}
			if got := c.pages(); got != "ann, bob" {
				t.Fatalf("pages to %q, want ann and bob", got)
			}
			// At most a second until the engine takes the alert, one until
			// it sees the timer, and one until the notifier sees the page.
			sent := c.Replicas[1-victim].Channel.Sent()
			if at := sent[len(sent)-1].At.Sub(Start); at < time.Minute || at > 63*time.Second {
				t.Errorf("the second step after %v, want 60 to 63 seconds", at)
			}
		})
	}
}

// The provider has the message, but the notifier dies before it can write
// that down. The page must arrive, here for the second time (ADR-0006).
func TestAKillDuringASend(t *testing.T) {
	t.Parallel()
	c := New(t, 2)
	c.Escalate(t, 0, "ann")
	release := []func(){c.Replicas[0].Channel.Hold(), c.Replicas[1].Channel.Hold()}
	c.Alert(t, "the disk is full")
	for range 5 {
		if c.pages() == "" {
			c.Tick(t, time.Second)
		}
	}
	victim := slices.IndexFunc(c.Replicas, func(r *Replica) bool { return r.Channel.Held() > 0 })
	if victim < 0 {
		t.Fatal("no replica is sending")
	}
	other := c.Replicas[1-victim]
	c.Replicas[victim].Kill(release[victim])
	release[1-victim]()
	if got := c.Statuses(t); got != "sending 1" {
		t.Fatalf("notifications after the kill: %s, want sending 1", got)
	}

	for range 90 {
		c.Tick(t, time.Second)
	}
	if got := c.pages(); got != "ann, ann" {
		t.Errorf("pages to %q, want two to ann: the lost one and its repetition", got)
	}
	for _, sent := range other.Channel.Sent() {
		if sent.Recipient == "ann" && sent.At.Sub(Start) > 90*time.Second {
			t.Errorf("the page came after %v, want at most 90 seconds", sent.At.Sub(Start))
		}
	}
	// The second one tells the shared chat that nobody acknowledged.
	if got := c.Statuses(t); got != "sent 2" {
		t.Errorf("notifications: %s, want sent 2", got)
	}
}

// pages names the people that got a page, in alphabetical order. The chat of
// the server is not a person.
func (c *Cluster) pages() string {
	var all []string
	for _, r := range c.Replicas {
		for _, sent := range r.Channel.Sent() {
			if sent.Recipient != ChatID {
				all = append(all, sent.Recipient)
			}
		}
	}
	slices.Sort(all)
	return strings.Join(all, ", ")
}
