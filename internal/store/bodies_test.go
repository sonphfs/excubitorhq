// SPDX-License-Identifier: Apache-2.0

package store_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/sonphfs/excubitorhq/internal/platform/db"
	"github.com/sonphfs/excubitorhq/internal/platform/db/dbtest"
	"github.com/sonphfs/excubitorhq/internal/store"
)

// storedBodies returns for each event its payload, or "=<n>" if it points to
// the n-th event.
func storedBodies(t *testing.T, pool *pgxpool.Pool) string {
	t.Helper()
	var all string
	if err := pool.QueryRow(t.Context(), `WITH e AS (SELECT row_number() OVER (ORDER BY id) AS n, * FROM alert_event)
		SELECT string_agg(coalesce(convert_from(e.raw_payload, 'UTF8'), '=' || coalesce(b.n::text, 'nothing')), ' ' ORDER BY e.n)
		FROM e LEFT JOIN e AS b ON b.id = e.body_event_id`).Scan(&all); err != nil {
		t.Fatal(err)
	}
	return all
}

func testRepeats(t *testing.T, s *store.Store, pool *pgxpool.Pool) {
	t.Helper()
	day := 24 * time.Hour
	midnight := start.Truncate(day).Add(day)
	insertAt(t, s, start, "a")
	insertAt(t, s, start.Add(time.Minute), "b")
	insertAt(t, s, midnight.Add(-time.Microsecond), "a")
	insertAt(t, s, midnight, "a") // another partition
	insertAt(t, s, midnight.Add(time.Second), "a")
	insertAt(t, s, start, "a") // a replica that is late
	if got := storedBodies(t, pool); got != "a b =1 a =4 =1" {
		t.Errorf("stored %q", got)
	}
	var payloads []string
	for range 2 { // batches of three: a body can be in an earlier one
		if _, err := s.ProcessInbox(t.Context(), org, start, 3, func(e store.Event) store.Decision {
			payloads = append(payloads, string(e.Payload))
			return toChat(e)
		}); err != nil {
			t.Fatal(err)
		}
	}
	if got := strings.Join(payloads, " "); got != "a b a a a a" {
		t.Errorf("the engine saw %q", got)
	}
	// Known and new payloads in one batch, around midnight.
	var batch []store.NewEvent
	for i, payload := range []string{"a", "c", "b", "a", "b", "", ""} {
		receivedAt := start
		if i >= 3 {
			receivedAt = midnight
		}
		batch = append(batch, store.NewEvent{IntegrationID: store.Default.ID, ReceivedAt: receivedAt, Payload: []byte(payload)})
	}
	ids, err := s.InsertEvents(t.Context(), org, batch)
	if err != nil {
		t.Fatal(err)
	}
	for i := 1; i < len(ids); i++ {
		if ids[i] <= ids[i-1] {
			t.Errorf("IDs %v are not in the order of the events", ids)
		}
	}
	if got := storedBodies(t, pool); got != "a b =1 a =4 =1 =1 c =2 =4 b  " { // no memory within a batch
		t.Errorf("stored %q", got)
	}
}

func TestARepeatedPayloadIsStoredOnce(t *testing.T) {
	t.Parallel()
	s, pool := setup(t)
	testRepeats(t, s, pool)
}

func TestARepeatedPayloadThroughPgBouncer(t *testing.T) {
	databaseURL := dbtest.New(t)
	throughPgBouncer := dbtest.ThroughPgBouncer(t, databaseURL)
	pool, err := db.Open(t.Context(), throughPgBouncer, db.Options{Name: "test", MaxConns: 2, StatementTimeout: 30 * time.Second, PollOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	direct := dbtest.Open(t, databaseURL)
	setupOn(t, direct)
	testRepeats(t, store.New(pool), direct)
}

func TestAPayloadIsNotSharedBetweenIntegrations(t *testing.T) {
	t.Parallel()
	s, pool := setup(t)
	insertAt(t, s, start, "a")
	for _, e := range []struct{ organization, integration string }{{org, uuid.NewString()}, {uuid.NewString(), store.Default.ID}} {
		if _, err := s.InsertEvents(t.Context(), e.organization, []store.NewEvent{{IntegrationID: e.integration, ReceivedAt: start, Payload: []byte("a")}}); err != nil {
			t.Fatal(err)
		}
	}
	if got := storedBodies(t, pool); got != "a a a" {
		t.Errorf("stored %q", got)
	}
}

// After a failover to a standby that was behind, the server remembers a row
// that is gone, or whose ID belongs to another event now.
func TestAForgottenBodyIsStoredAgain(t *testing.T) {
	t.Parallel()
	for name, change := range map[string]string{
		"the row is gone":              "DELETE FROM alert_event",
		"the row holds something else": "UPDATE alert_event SET raw_payload = 'b', payload_hash = sha256('b')",
		"the row points elsewhere":     "UPDATE alert_event SET raw_payload = NULL, body_event_id = 0",
	} {
		s, pool := setup(t)
		insertAt(t, s, start, "a")
		if _, err := pool.Exec(t.Context(), change); err != nil {
			t.Fatal(err)
		}
		insertAt(t, s, start, "a")
		insertAt(t, s, start, "a")
		if got := storedBodies(t, pool); !strings.HasPrefix(got[strings.Index(got, "a"):], "a =") {
			t.Errorf("%s: stored %q", name, got)
		}
	}
}

func TestAnUnmappableRepeatShowsItsPayload(t *testing.T) {
	t.Parallel()
	s, _ := setup(t)
	insert(t, s, "broken")
	id := insert(t, s, "broken")
	if _, err := s.ProcessInbox(t.Context(), org, start, 10, func(e store.Event) store.Decision {
		d := toChat(e)
		d.MappingError = "no title"
		return d
	}); err != nil {
		t.Fatal(err)
	}
	if e, err := s.UnmappableEvent(t.Context(), org, store.Default.ID, id); err != nil || string(e.Payload) != "broken" {
		t.Errorf("payload %q, %v", e.Payload, err)
	}
}

// The memory of payloads has a limit, and passing it loses nothing.
func TestManyDifferentPayloads(t *testing.T) {
	t.Parallel()
	s, pool := setup(t)
	insertAt(t, s, start, "a")
	for i := range 20 {
		events := make([]store.NewEvent, 500)
		for j := range events {
			events[j] = store.NewEvent{IntegrationID: store.Default.ID, ReceivedAt: start, Payload: fmt.Append(nil, i, " ", j)}
		}
		if _, err := s.InsertEvents(t.Context(), org, events); err != nil {
			t.Fatal(err)
		}
	}
	insertAt(t, s, start, "a")
	insertAt(t, s, start, "a")
	var copies, repeats int
	if err := pool.QueryRow(t.Context(), `SELECT count(*) FILTER (WHERE raw_payload = 'a'), count(*) FILTER (WHERE body_event_id IS NOT NULL) FROM alert_event`).
		Scan(&copies, &repeats); err != nil || copies != 2 || repeats != 1 {
		t.Errorf("%d copies and %d repeats, %v; want 2 and 1", copies, repeats, err)
	}
}
