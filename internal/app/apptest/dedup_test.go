// SPDX-License-Identifier: Apache-2.0

package apptest

import (
	"fmt"
	"testing"
	"time"

	"github.com/sonphfs/excubitorhq/internal/store"
)

// The first criteria of requirement A3 as one story, with time that passes
// (backlog task EXC-386): 1,000 events with one fingerprint in 60 seconds are
// one group and one page. An alert that comes back within 5 minutes of its end
// reopens the group; after that it is a new one.
func TestAStormThatEndsAndComesBack(t *testing.T) {
	t.Parallel()
	c := New(t, 2)
	c.Escalate(t, 5, "ann") // pages again only after a minute
	send := func(status string, count int) {
		t.Helper()
		events := make([]store.NewEvent, count)
		for i := range events {
			events[i] = store.NewEvent{
				IntegrationID: store.Default.ID, ReceivedAt: c.Clock.Now(),
				Payload: fmt.Appendf(nil, `{"title":"the disk is full","status":%q,"labels":{"disk":"a"}}`, status),
			}
		}
		if _, err := c.Store.InsertEvents(t.Context(), store.Default.OrganizationID, events); err != nil {
			t.Fatal(err)
		}
	}
	check := func(when string, groups, events int, pages string) {
		t.Helper()
		if got := c.count(t, "SELECT count(*) FROM alert_group"); got != groups {
			t.Errorf("%s: %d groups, want %d", when, got, groups)
		}
		if got := c.count(t, "SELECT event_count::int FROM alert_group ORDER BY first_event_at DESC LIMIT 1"); got != events {
			t.Errorf("%s: the counter of the last group shows %d, want %d", when, got, events)
		}
		if got := c.pages(); got != pages {
			t.Errorf("%s: pages to %q, want %q", when, got, pages)
		}
	}
	for range 50 { // 20 events a second
		send("firing", 20)
		c.Tick(t, time.Second)
	}
	c.Tick(t, 5*time.Second)
	check("after the storm", 1, 1000, "ann")

	send("resolved", 1)
	c.Tick(t, 5*time.Minute-time.Millisecond)
	send("firing", 1)
	c.Tick(t, time.Second)
	c.Tick(t, time.Second)
	check("within 5 minutes", 1, 1001, "ann, ann")

	send("resolved", 1)
	c.Tick(t, 5*time.Minute)
	send("firing", 1)
	c.Tick(t, time.Second)
	c.Tick(t, time.Second)
	check("after 5 minutes", 2, 1, "ann, ann, ann")
}
