// SPDX-License-Identifier: Apache-2.0

package store_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sonphfs/excubitorhq/internal/platform/db"
	"github.com/sonphfs/excubitorhq/internal/platform/db/dbtest"
	"github.com/sonphfs/excubitorhq/internal/store"
)

func TestBacklogs(t *testing.T) {
	t.Parallel()
	pool := dbtest.Pool(t)
	s, org := store.New(pool), store.Default.OrganizationID
	at := time.Date(2027, 1, 4, 9, 0, 0, 0, time.UTC)
	if err := db.EnsurePartitions(t.Context(), pool, at); err != nil {
		t.Fatal(err)
	}
	if err := s.EnsureDefault(t.Context(), "generic", at); err != nil {
		t.Fatal(err)
	}
	now := at.Add(time.Minute)
	outbox := func(want store.Backlog) {
		t.Helper()
		if got, err := s.OutboxBacklog(t.Context(), org, now); err != nil || got != want {
			t.Errorf("outbox %+v, %v; want %+v", got, err, want)
		}
	}
	outbox(store.Backlog{})
	check := func(inbox, timers store.Backlog) {
		t.Helper()
		got, err := s.InboxBacklog(t.Context(), org, now)
		if err != nil || got != inbox {
			t.Errorf("inbox %+v, %v; want %+v", got, err, inbox)
		}
		if got, err = s.TimerBacklog(t.Context(), org, now); err != nil || got != timers {
			t.Errorf("timers %+v, %v; want %+v", got, err, timers)
		}
	}
	check(store.Backlog{}, store.Backlog{})

	// Two events wait. The engine takes both, and makes a group of each.
	events := []store.NewEvent{
		{IntegrationID: store.Default.ID, ReceivedAt: at.Add(20 * time.Second), Payload: []byte("b")},
		{IntegrationID: store.Default.ID, ReceivedAt: at.Add(15 * time.Second), Payload: []byte("a")},
	}
	if _, err := s.InsertEvents(t.Context(), org, events); err != nil {
		t.Fatal(err)
	}
	check(store.Backlog{Rows: 2, Oldest: 45 * time.Second}, store.Backlog{})
	if _, err := s.ProcessInbox(t.Context(), org, now, 10, func(e store.Event) store.Decision {
		return store.Decision{
			Alert: &store.Alert{Title: "x", Severity: "info", Status: "firing", Fingerprint: string(e.Payload)},
			Voice: store.Voice{Channel: "telegram", Recipient: "42"},
		}
	}); err != nil {
		t.Fatal(err)
	}
	check(store.Backlog{}, store.Backlog{})

	// Both messages go to one chat, so only one is being sent.
	now = now.Add(time.Minute)
	outbox(store.Backlog{Rows: 2, Oldest: time.Minute})
	claimed := claim(t, s, now)
	outbox(store.Backlog{Rows: 1, Taken: 1, Oldest: time.Minute})
	if _, err := s.MarkSent(t.Context(), org, claimed[0], now, "1"); err != nil {
		t.Fatal(err)
	}
	outbox(store.Backlog{Rows: 1, Oldest: time.Minute})

	// One timer is late, one is not due yet, and one is executed.
	if _, err := pool.Exec(t.Context(), `
		INSERT INTO alert_group_timer (organization_id, id, alert_group_id, kind, due_at, executed_at, created_at)
		SELECT g.organization_id, gen_random_uuid(), g.id, 'hold_end', v.due_at, v.executed_at, $1
		FROM (SELECT organization_id, id FROM alert_group LIMIT 1) AS g,
			(VALUES ($1::timestamptz - interval '3 seconds', NULL::timestamptz), ($1 + interval '1 second', NULL), ($1 - interval '9 seconds', $1)) AS v (due_at, executed_at)`,
		now); err != nil {
		t.Fatal(err)
	}
	check(store.Backlog{}, store.Backlog{Rows: 1, Oldest: 3 * time.Second})
}

// CausedAt starts the clock of two service level indicators, so it must be
// there for a page that an alert causes, and only for that.
func TestPagesRememberTheAlert(t *testing.T) {
	t.Parallel()
	o := newOffice(t, 0, "eve", "ann", "bob") // eve cannot be paged, so ann is paged at once
	o.link(t, "ann", "ann2")
	created := 0
	o.ReportCreated(func(channel string, count int) {
		if channel != "telegram" {
			t.Errorf("created for %s", channel)
		}
		created += count
	})
	// caused returns the recipients that are due, with the minute of the alert.
	caused := func(at float64) (all []string) {
		t.Helper()
		for _, n := range claim(t, o.Store, minute(at)) {
			text := n.Recipient
			if !n.CausedAt.IsZero() {
				text += fmt.Sprint(" ", n.CausedAt.Sub(start).Minutes())
			}
			first, err := o.MarkSent(t.Context(), org, n, minute(at), "1")
			if err != nil {
				t.Fatal(err)
			}
			if first {
				text += " first"
			}
			all = append(all, text)
			release(t, o.Store, minute(at), store.Release{}, n)
		}
		slices.Sort(all)
		return all
	}
	expect := func(got []string, want ...string) {
		t.Helper()
		if !slices.Equal(got, want) {
			t.Errorf("got %q, want %q", got, want)
		}
	}

	o.receive(t, 0.5, "a firing")
	got := caused(1)
	if len(got) == 3 && got[0] == "ann 0.5" { // either account can be the first
		got[0], got[1] = "ann 0.5 first", "ann2 0.5"
	}
	expect(got, "ann 0.5 first", "ann2 0.5", "shared first")
	if created != 3 {
		t.Errorf("%d notifications were reported, want 3", created)
	}
	o.pass(t, 1, 3)
	expect(caused(3), "bob first") // a later step
	o.receive(t, 3.25, "a resolved")
	expect(caused(3.5), "shared first") // good news
	o.receive(t, 4, "a firing")
	if got = caused(4); len(got) != 3 || !strings.HasPrefix(got[0], "ann 4") || !strings.HasPrefix(got[1], "ann2 4") {
		t.Errorf("after the group was opened again: %q", got)
	}

	// Without a policy the page goes to the chat of the server.
	exec(t, o.pool, "UPDATE integration SET escalation_policy_id = NULL")
	o.receive(t, 5, "b firing")
	expect(caused(5), "server 5 first")

	// What is rolled back is not reported.
	before := created
	insertAt(t, o.Store, minute(6), "c firing")
	exec(t, o.pool, "ALTER TABLE alert_event ADD CONSTRAINT broken CHECK (processed_at IS NULL) NOT VALID")
	if _, err := o.ProcessInbox(t.Context(), org, minute(6), 10, toPolicy); err == nil || created != before {
		t.Errorf("error %v, and %d notifications reported that do not exist", err, created-before)
	}
}
