// SPDX-License-Identifier: Apache-2.0

package apptest

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sonphfs/excubitorhq/internal/clock"
	"github.com/sonphfs/excubitorhq/internal/platform/db/dbtest"
	"github.com/sonphfs/excubitorhq/internal/store"
)

// The tests in this file run whole escalations with the injected clock on a
// real database (backlog task EXC-385).

// lag is how late a page may be: a second until the engine takes the alert or
// the timer, and one until the notifier sees the page.
const lag = 3 * time.Second

// timeline returns the messages to each recipient in the order of time, as
// "ann 5m0s". A delay up to lag is left out.
func (c *Cluster) timeline() string {
	type message struct {
		at time.Duration
		to string
	}
	var all []message
	for _, r := range c.Replicas {
		for _, sent := range r.Channel.Sent() {
			at := sent.At.Sub(Start)
			if whole := at.Truncate(time.Minute); at-whole <= lag {
				at = whole
			}
			all = append(all, message{at, sent.Recipient})
		}
	}
	slices.SortFunc(all, func(a, b message) int { return int(a.at - b.at) })
	texts := make([]string, len(all))
	for i, m := range all {
		texts[i] = fmt.Sprint(m.to, " ", m.at)
	}
	return strings.Join(texts, ", ")
}

func (c *Cluster) pass(t *testing.T, d time.Duration) {
	t.Helper()
	for range d / time.Second {
		c.Tick(t, time.Second)
	}
}

// The first criterion of EXC-385: a quarter of an hour takes less than 10
// seconds.
//
// Requirement B4.
func TestAPolicyOfFifteenMinutes(t *testing.T) {
	c := New(t, 1)
	c.StepWait = 5 * time.Minute
	c.Escalate(t, 0, "ann", "bob", "dan")
	wall := clock.NewSystem()
	began := wall.Now()
	c.Alert(t, "the disk is full")
	c.pass(t, 16*time.Minute)
	took := wall.Now().Sub(began)
	if got, want := c.timeline(), "ann 0s, bob 5m0s, dan 10m0s, "+ChatID+" 15m0s"; got != want { // the chat hears that nobody has acknowledged
		t.Errorf("messages %s\nwant %s", got, want)
	}
	t.Logf("16 minutes took %v", took)
	if took > 10*time.Second && !dbtest.AllThroughPgBouncer() { // the limit is for a direct connection
		t.Errorf("it took %v, want less than 10 seconds", took)
	}
}

// The second criterion: no replica runs for a while between two steps. The
// timer is in the database, so a new process goes on where the old one was.
func TestTimersSurviveARestart(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		kill bool
		down time.Duration // from minute 2
		want string
	}{
		"a restart":                  {false, time.Minute, "ann 0s, bob 5m0s, " + ChatID + " 10m0s"},
		"a crash":                    {true, time.Minute, "ann 0s, bob 5m0s, " + ChatID + " 10m0s"},
		"a step falls due meanwhile": {true, 4 * time.Minute, "ann 0s, bob 6m0s, " + ChatID + " 11m0s"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c := New(t, 2)
			c.StepWait = 5 * time.Minute
			c.Escalate(t, 0, "ann", "bob")
			c.Alert(t, "the disk is full")
			c.pass(t, 2*time.Minute)
			for _, r := range c.Replicas {
				if tt.kill {
					r.Kill(nil)
				} else {
					r.Stop()
				}
			}
			c.Clock.Advance(tt.down)
			c.AddReplica(t)
			c.Settle(t)
			c.pass(t, 12*time.Minute-tt.down)
			if got := c.timeline(); got != tt.want {
				t.Errorf("messages %s\nwant %s", got, tt.want)
			}
			if got := c.Statuses(t); got != "sent 3" {
				t.Errorf("notifications: %s, want sent 3", got)
			}
		})
	}
}

// E38, EXC-360: PostgreSQL stops for 10 minutes. Each group that still fires
// pages each person once afterwards, although three steps have fallen due.
func TestOnePageForEachPersonAfterAnOutage(t *testing.T) {
	t.Parallel()
	c := NewConnected(t, 2, ThroughLink)
	c.StepWait = 3 * time.Minute
	users := c.Escalate(t, 0, "ann", "bob", "ann", "dan")
	for _, title := range []string{"disk", "memory", "acknowledged"} {
		c.Alert(t, title)
	}
	c.pass(t, time.Minute)
	group := c.text(t, "SELECT id::text FROM alert_group WHERE title = 'acknowledged'")
	if _, err := c.Store.Acknowledge(t.Context(), store.Default.OrganizationID, group, users[0], c.Clock.Now()); err != nil {
		t.Fatal(err)
	}
	c.Alert(t, "accepted just before")
	sent := func() string {
		count := map[string]int{}
		for _, r := range c.Replicas {
			for _, sent := range r.Channel.Sent() {
				count[sent.Recipient+" "+sent.Content.Title]++
			}
		}
		return fmt.Sprint(count)
	}
	if got, want := sent(), "map[ann acknowledged:1 ann disk:1 ann memory:1]"; got != want {
		t.Fatalf("before the outage %s, want %s", got, want)
	}

	c.Link.Cut()
	c.Clock.Advance(10 * time.Minute)
	c.Link.Restore()
	c.Settle(t)
	c.pass(t, 10*time.Second)
	want := "map[ann accepted just before:1 ann acknowledged:1 ann disk:2 ann memory:2 bob disk:1 bob memory:1 dan disk:1 dan memory:1]"
	if got := sent(); got != want {
		t.Errorf("after the outage %s\nwant %s", got, want)
	}
	if got, want := c.text(t, `SELECT string_agg(g.title || ' ' || e.kind || ' ' || e.step_position, ', ' ORDER BY g.title, e.id)
		FROM alert_group_event AS e JOIN alert_group AS g ON g.id = e.alert_group_id WHERE e.kind = 'step_merged'`),
		"disk step_merged 2, disk step_merged 3, memory step_merged 2, memory step_merged 3"; got != want {
		t.Errorf("event log %s, want %s", got, want)
	}

	// The last step gets its whole time, and then the run is over.
	c.pass(t, 2*time.Minute)
	if got := sent(); got != want {
		t.Errorf("two minutes later %s\nwant %s", got, want)
	}
	c.pass(t, time.Minute)
	if got := c.text(t, "SELECT string_agg(title, ', ' ORDER BY title) FROM alert_group WHERE unclaimed_at IS NOT NULL"); got != "disk, memory" {
		t.Errorf("unclaimed groups: %s", got)
	}
}
