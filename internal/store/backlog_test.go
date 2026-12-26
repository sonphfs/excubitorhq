// SPDX-License-Identifier: Apache-2.0

package store_test

import (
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
