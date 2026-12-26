// SPDX-License-Identifier: Apache-2.0

package apptest

import (
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/sonphfs/excubitorhq/internal/notify"
	"github.com/sonphfs/excubitorhq/internal/notify/notifytest"
)

// AC-B6-14, the acceptance test of EXC-359: the first channel of a person
// answers 500 or 429, or does not answer.
func TestTheNextChannelGetsThePage(t *testing.T) {
	t.Parallel()
	for name, answer := range map[string]error{
		"500":       errors.New("status 500"),
		"429":       &notify.SendError{Reason: "status 429", RetryAfter: 5 * time.Second},
		"no answer": &notify.SendError{Reason: "no answer in time", Timeout: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c := New(t, 2)
			ann := c.Escalate(t, 0, "ann")[0]
			c.AddAccount(t, ann, "ann's other phone")
			c.AddEmail(t, ann, "ann@example.com")
			for _, r := range c.Replicas {
				r.Channel.FailFor("ann", answer)
			}
			c.Alert(t, "Disk is full")
			for range 55 { // before the second step
				c.Tick(t, time.Second)
			}
			got := c.accepted(func(r *Replica) *notifytest.Channel { return r.Channel })
			if len(got) != 1 || len(got["ann's other phone"]) != 1 {
				t.Errorf("the next channel got %v, want one page", got)
			}
			mails := c.accepted(func(r *Replica) *notifytest.Channel { return r.Email })
			if len(mails) != 1 || len(mails["ann@example.com"]) != 1 {
				t.Errorf("the mail server got %v, want one mail", mails)
			}
			// Three tries within 30 seconds are enough. One without an answer
			// could arrive twice, so the page is not tried again.
			tries, want := 0, 3
			if name == "no answer" {
				want = 1
			}
			for _, r := range c.Replicas {
				for _, sent := range r.Channel.Sent() {
					if sent.Recipient == "ann" {
						tries++
						if at := sent.At.Sub(Start); at > 30*time.Second {
							t.Errorf("a try after %v", at)
						}
					}
				}
			}
			if tries != want {
				t.Errorf("%d tries of the broken channel, want %d", tries, want)
			}
			if got := c.Statuses(t); got != "failed 1, sent 2" {
				t.Errorf("notifications: %s", got)
			}
		})
	}
}

// Nothing else reaches the person, so the page waits for the provider, also
// for longer than the usual tries. An email is no page.
func TestAPageOutlivesALongOutage(t *testing.T) {
	t.Parallel()
	c := New(t, 1)
	r := c.Replicas[0]
	c.AddEmail(t, c.Escalate(t, 0, "ann")[0], "ann@example.com")
	down := errors.New("status 502")
	r.Channel.FailFor("ann", down)
	c.Alert(t, "Disk is full")
	for range 50 {
		c.Tick(t, time.Second)
	}
	if got := c.Statuses(t); got != "pending 1, sent 1" {
		t.Errorf("notifications during the outage: %s", got)
	}
	tries := len(r.Channel.Sent())
	r.Channel.FailFor("ann", nil)
	for range 16 { // the longest wait of a page, and one poll
		c.Tick(t, time.Second)
	}
	if got := c.accepted(func(r *Replica) *notifytest.Channel { return r.Channel }); len(got["ann"]) != 1 {
		t.Errorf("accepted %v after %d tries, want the page to ann once", got, tries)
	}
}

// A provider that hangs must not hold up the messages of another one, however
// many wait for it.
func TestAChannelThatHangsDoesNotHoldUpTheOthers(t *testing.T) {
	t.Parallel()
	c := New(t, 1)
	c.AddEmail(t, c.Escalate(t, 0, "ann")[0], "ann@example.com")
	release := c.Replicas[0].Channel.Hold()
	defer release()
	const alerts = 25 // more than one batch
	for i := range alerts {
		c.Alert(t, fmt.Sprint("Disk is full ", i))
	}
	for range 5 {
		c.Tick(t, time.Second)
	}
	if got := len(c.Replicas[0].Email.Sent()); got != alerts {
		t.Errorf("%d mails while the other provider hangs, want %d", got, alerts)
	}
}

// accepted returns when each recipient got messages on a channel of any
// replica. The chat of the server is left out.
func (c *Cluster) accepted(of func(*Replica) *notifytest.Channel) map[string][]time.Duration {
	got := map[string][]time.Duration{}
	for _, r := range c.Replicas {
		for _, sent := range of(r).Accepted() {
			if sent.Recipient != ChatID {
				got[sent.Recipient] = append(got[sent.Recipient], sent.At.Sub(Start))
			}
		}
	}
	return got
}
