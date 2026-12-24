// SPDX-License-Identifier: Apache-2.0

package apptest

import (
	"fmt"
	"testing"
	"time"

	"github.com/sonphfs/excubitorhq/internal/notify"
)

// ADR-0006 promises no duplicate while nothing fails.
func TestTwoReplicasSendEachAlertOnce(t *testing.T) {
	t.Parallel()
	sendEachAlertOnce(t, New(t, 2))
}

// The same without any state in a connection (backlog task EXC-150).
func TestTwoReplicasBehindPgBouncer(t *testing.T) {
	t.Parallel()
	sendEachAlertOnce(t, NewConnected(t, 2, ThroughPgBouncer))
}

// The clock stands still here, so no loop polls again.
func TestHintsWakeTheLoops(t *testing.T) {
	t.Parallel()
	c := NewConnected(t, 2, WithHints)
	const alerts = 50
	for i := range alerts {
		c.Alert(t, fmt.Sprint("alert ", i))
	}
	deadline := time.Now().Add(20 * time.Second) //nolint:forbidigo // the limit for the real database
	for want := fmt.Sprint("sent ", alerts); c.Statuses(t) != want; {
		if time.Now().After(deadline) { //nolint:forbidigo // as above
			t.Fatalf("notifications: %s, want %s", c.Statuses(t), want)
		}
	}
	if sent := c.Sent(); len(sent) != alerts {
		t.Errorf("%d different messages, want %d", len(sent), alerts)
	}
}

func sendEachAlertOnce(t *testing.T, c *Cluster) {
	t.Helper()
	const alerts = 200
	for i := range alerts {
		c.Alert(t, fmt.Sprint("alert ", i))
	}
	c.Tick(t, time.Second) // the engines take the events
	c.Tick(t, time.Second) // the notifiers send what is left

	sent := c.Sent()
	if len(sent) != alerts {
		t.Errorf("%d different messages, want %d", len(sent), alerts)
	}
	for text, times := range sent {
		if times != 1 {
			t.Errorf("sent %d times: %q", times, text)
		}
	}
	if got, want := c.Statuses(t), fmt.Sprint("sent ", alerts); got != want {
		t.Errorf("notifications: %s, want %s", got, want)
	}
}

// A replica that hangs in a send must not keep the page to itself, and must
// not overwrite the result of the one that took over.
func TestAnotherReplicaTakesOverAfterTheLease(t *testing.T) {
	t.Parallel()
	c := New(t, 2)
	var release []func()
	for _, r := range c.Replicas {
		release = append(release, r.Channel.Hold())
	}
	c.Alert(t, "Disk is full")
	c.Tick(t, time.Second) // an engine takes the event
	if len(c.Sent()) == 0 {
		c.Tick(t, time.Second) // a notifier takes the notification
	}
	first, second := 0, 1
	if len(c.Replicas[1].Channel.Sent()) == 1 {
		first, second = 1, 0
	}
	release[second]()

	c.Tick(t, 59*time.Second)
	if n := len(c.Replicas[second].Channel.Sent()); n != 0 {
		t.Fatalf("taken over before the lease ended: %d sends", n)
	}
	c.Tick(t, time.Second)
	if n := len(c.Replicas[second].Channel.Sent()); n != 1 {
		t.Fatalf("%d sends after the lease ended, want 1", n)
	}
	if got := c.Statuses(t); got != "sent 1" {
		t.Errorf("notifications: %s, want sent 1", got)
	}

	release[first]()
	c.Settle(t)
	c.Tick(t, time.Minute)
	if got := c.Statuses(t); got != "sent 1" || c.Sent()["FIRING\nDisk is full\n\nReceived: 2027-01-04 09:00:00 UTC"] != 2 {
		t.Errorf("notifications: %s, sent: %v; want one row and the one duplicate of ADR-0006", got, c.Sent())
	}
}

func TestAStoppedReplicaLeavesTheWorkToTheOther(t *testing.T) {
	t.Parallel()
	c := New(t, 2)
	c.Replicas[0].Stop()
	c.Replicas[1].Channel.FailNext(&notify.SendError{Reason: "busy", RetryAfter: 30 * time.Second})
	c.Alert(t, "Disk is full")
	for range 32 {
		c.Tick(t, time.Second)
	}
	sent := c.Replicas[1].Channel.Sent()
	if len(sent) != 2 || len(c.Replicas[0].Channel.Sent()) != 0 {
		t.Fatalf("sent %+v, want two tries of the second replica", sent)
	}
	if wait := sent[1].At.Sub(sent[0].At); wait != 30*time.Second {
		t.Errorf("tried again after %v, want the 30s that the provider asked for", wait)
	}
}
