// SPDX-License-Identifier: Apache-2.0

package apptest

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sonphfs/excubitorhq/internal/notify"
	"github.com/sonphfs/excubitorhq/internal/notify/telegram"
	"github.com/sonphfs/excubitorhq/internal/schedule"
	"github.com/sonphfs/excubitorhq/internal/store"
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

	c.Tick(t, 19*time.Second)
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
	if got := c.Statuses(t); got != "sent 1" || c.Sent()["FIRING critical\nDisk is full\n\nReceived: 2027-01-04 09:00:00 UTC"] != 2 {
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

// Two engines record the shifts of a schedule, each shift once.
func TestReplicasRecordEveryShiftOnce(t *testing.T) {
	t.Parallel()
	c := New(t, 2)
	ctx, organization := t.Context(), store.Default.OrganizationID
	team, err := c.Store.CreateTeam(ctx, organization, "Core", Start)
	if err != nil {
		t.Fatal(err)
	}
	user, err := c.Store.CreateUser(ctx, organization, store.User{Email: "ann@example.com", Name: "Ann", Role: "user", TimeZone: "UTC"}, Start)
	if err != nil {
		t.Fatal(err)
	}
	for i := range 5 {
		_, err := c.Store.CreateSchedule(ctx, organization, store.Schedule{
			TeamID: team.ID, Name: fmt.Sprint("schedule ", i), TimeZone: "UTC",
			Rotation: schedule.Layer{
				Frequency: schedule.Daily, StartsOn: schedule.Date{Year: 2027, Month: 1, Day: 4},
				HandoverTime: schedule.TimeOfDay{Hour: 9}, Participants: []string{user.ID},
			},
		}, Start)
		if err != nil {
			t.Fatal(err)
		}
	}
	for range 3 {
		c.Tick(t, 24*time.Hour)
		c.Tick(t, time.Second)
	}
	if got := c.count(t, "SELECT count(*) FROM oncall_shift_log WHERE ends_at - starts_at = interval '24 hours'"); got != 15 {
		t.Errorf("%d shifts of 24 hours in the log, want 3 for each of 5 schedules", got)
	}
}

// The whole way of an escalation: each person gets one page, also from the
// replica that is left, and nobody after an acknowledgement.
func TestAnEscalationSurvivesAReplica(t *testing.T) {
	t.Parallel()
	c := New(t, 2)
	users := c.Escalate(t, 1, "ann", "bob")
	c.Alert(t, "the disk is full")
	pages := func() string {
		var all []string
		for _, r := range c.Replicas {
			for _, sent := range r.Channel.Sent() {
				all = append(all, fmt.Sprint(sent.At.Sub(Start).Truncate(time.Minute).Minutes(), " ", sent.Recipient))
				if !strings.HasPrefix(sent.Content.Text(), "FIRING critical\nthe disk is full\n\n") || !strings.Contains(sent.Content.Text(), "\n\nTeam: Core\nStarted: 2027-01-04 09:00:00 UTC\nEvents: 1\nEscalation: step ") {
					t.Errorf("text %q", sent.Content.Text())
				}
			}
		}
		slices.Sort(all)
		return strings.Join(all, ", ")
	}
	run := func(seconds int) {
		for range seconds {
			c.Tick(t, time.Second)
		}
	}
	run(30)
	c.Replicas[0].Stop()
	run(110) // until 2:20, in the second loop
	if got := pages(); got != "0 ann, 1 bob, 2 ann" {
		t.Errorf("pages: %s", got)
	}
	var group string
	for _, r := range c.Replicas {
		for _, sent := range r.Channel.Sent() {
			waited := sent.At.Sub(Start).Truncate(time.Minute)
			if got := strings.Contains(sent.Content.Text(), "\n\nNot acknowledged for "+notify.Duration(waited)+".\n\n"); got != (waited > 0) {
				t.Errorf("%v after the start: %q", waited, sent.Content.Text())
			}
			_, group, _ = strings.Cut(sent.Content.Text(), "Alert group: ")
		}
	}
	if done, err := c.Store.Acknowledge(t.Context(), store.Default.OrganizationID, group, users[1], c.Clock.Now()); err != nil || !done {
		t.Fatal(done, err)
	}
	run(120)
	if got := pages(); got != "0 ann, 1 bob, 2 ann" {
		t.Errorf("pages after the acknowledgement: %s", got)
	}
}

// The first criterion of EXC-195: a page that could not go out waits for its
// next try, and somebody acknowledges in the meantime.
func TestAnAcknowledgementBeforeTheSend(t *testing.T) {
	t.Parallel()
	c := New(t, 1)
	users := c.Escalate(t, 0, "ann", "bob")
	c.Replicas[0].Channel.FailNext(errors.New("no network"))
	c.Alert(t, "the disk is full")
	c.Tick(t, time.Second)
	c.Tick(t, time.Second)
	sent := c.Replicas[0].Channel.Sent()
	if len(sent) != 1 || c.Statuses(t) != "pending 1" {
		t.Fatalf("%+v, %s", sent, c.Statuses(t))
	}
	_, group, _ := strings.Cut(sent[0].Content.Text(), "Alert group: ")
	if done, err := c.Store.Acknowledge(t.Context(), store.Default.OrganizationID, group, users[0], c.Clock.Now()); err != nil || !done {
		t.Fatal(done, err)
	}
	for range 100 {
		c.Tick(t, time.Second)
	}
	if got := len(c.Replicas[0].Channel.Sent()); got != 1 || c.Statuses(t) != "cancelled 1" {
		t.Errorf("%d calls of the provider, %s", got, c.Statuses(t))
	}
}

// sentTo returns the times of the messages to a chat, from all replicas.
func (c *Cluster) sentTo(recipient string) []time.Duration {
	var all []time.Duration
	for _, r := range c.Replicas {
		for _, sent := range r.Channel.Sent() {
			if sent.Recipient == recipient {
				all = append(all, sent.At.Sub(Start))
			}
		}
	}
	slices.Sort(all)
	return all
}

// A storm in one chat keeps to the limit of the provider, also with two
// replicas, and does not hold up a page to somebody else.
func TestAStormInOneChat(t *testing.T) {
	t.Parallel()
	c := New(t, 2)
	c.SetPace(telegram.Pace("-100"))
	const alerts = 24
	for i := range alerts {
		c.Alert(t, fmt.Sprint("alert ", i))
	}
	c.Tick(t, time.Second)
	c.Tick(t, time.Second)
	c.Escalate(t, 0, "ann")
	c.Alert(t, "a page")
	for range 90 {
		c.Tick(t, time.Second)
	}
	got := c.sentTo(ChatID)
	for i := range got {
		if i >= 20 && got[i]-got[i-20] < time.Minute {
			t.Errorf("more than 20 messages in a minute: %v", got)
			break
		}
	}
	for text, times := range c.Sent() {
		if times != 1 {
			t.Errorf("%q was sent %d times", text, times)
		}
	}
	if len(got) < alerts || got[4] > 3*time.Second || got[alerts-1] > 85*time.Second {
		t.Errorf("%d messages after %v, want %d, the first five at once", len(got), got, alerts)
	}
	if page := c.sentTo("ann"); len(page) != 1 || page[0] > 5*time.Second {
		t.Errorf("the page went out after %v", page)
	}
}

// AC-B6-08: no replica writes to a chat while the provider asks to wait.
func TestAChatThatHasToRest(t *testing.T) {
	t.Parallel()
	c := New(t, 2)
	for _, r := range c.Replicas {
		r.Channel.FailNext(&notify.SendError{Reason: "busy", RetryAfter: 20 * time.Second})
	}
	for i := range 3 {
		c.Alert(t, fmt.Sprint("alert ", i))
	}
	for range 60 {
		c.Tick(t, time.Second)
	}
	got := c.sentTo(ChatID)
	if len(got) < 4 || got[1]-got[0] < 20*time.Second {
		t.Errorf("sent after %v, want a rest of 20 s after the first", got)
	}
	if status := c.Statuses(t); status != "sent 3" {
		t.Errorf("notifications: %s, want sent 3", status)
	}
}
