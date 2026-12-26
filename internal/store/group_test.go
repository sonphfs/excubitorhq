// SPDX-License-Identifier: Apache-2.0

package store_test

import (
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/sonphfs/excubitorhq/internal/platform/db/dbtest"
	"github.com/sonphfs/excubitorhq/internal/store"
	"github.com/sonphfs/excubitorhq/internal/store/gen"
)

// insertAt stores an event "<fingerprint> <status>" of the default
// integration.
func insertAt(t *testing.T, s *store.Store, receivedAt time.Time, payload string) {
	t.Helper()
	if _, err := s.InsertEvents(t.Context(), org, []store.NewEvent{{IntegrationID: store.Default.ID, ReceivedAt: receivedAt, Payload: []byte(payload)}}); err != nil {
		t.Fatal(err)
	}
}

func toAlert(e store.Event) store.Decision {
	d := toChat(e)
	fingerprint, status, _ := strings.Cut(string(e.Payload), " ")
	severity := "critical"
	if status == "warning" || status == "info" {
		status, severity = "firing", status
	}
	d.Alert = &store.Alert{Title: "alert " + fingerprint, Severity: severity, Status: status, Fingerprint: fingerprint}
	return d
}

func process(t *testing.T, s *store.Store) {
	t.Helper()
	if _, err := s.ProcessInbox(t.Context(), org, start.Add(24*time.Hour), 1000, toAlert); err != nil {
		t.Fatal(err)
	}
}

// groups returns "<fingerprint> <status> <count>" of every group in the
// order of creation, and the messages in theirs.
func groups(t *testing.T, pool *pgxpool.Pool) (string, string) {
	t.Helper()
	var all, messages string
	if err := pool.QueryRow(t.Context(), `SELECT
		(SELECT coalesce(string_agg(concat_ws(' ', fingerprint, status, event_count), ', ' ORDER BY first_event_at, fingerprint), '') FROM alert_group),
		(SELECT coalesce(string_agg(message, ', ' ORDER BY alert_event_id), '') FROM notification)`).Scan(&all, &messages); err != nil {
		t.Fatal(err)
	}
	return all, messages
}

// The table of ADR-0007, one case per cell and per side of a limit. Of the
// escalation decision table: E27 to E29, E31 and E32.
func TestAlertGroups(t *testing.T) {
	t.Parallel()
	type event struct {
		after   time.Duration
		payload string
	}
	for name, tt := range map[string]struct {
		events             []event
		wantGroups, wantTo string
	}{
		"a new alert":                        {[]event{{0, "a firing"}}, "a firing 1", "a firing"},
		"repeats only count":                 {[]event{{0, "a firing"}, {1, "a firing"}, {2, "a firing"}}, "a firing 3", "a firing"},
		"two fingerprints":                   {[]event{{0, "a firing"}, {0, "b firing"}}, "a firing 1, b firing 1", "a firing, b firing"},
		"a resolve":                          {[]event{{0, "a firing"}, {1, "a resolved"}}, "a resolved 1", "a firing, a resolved"},
		"a resolve of another":               {[]event{{0, "a firing"}, {1, "b resolved"}}, "a firing 1", "a firing"},
		"a second resolve":                   {[]event{{0, "a firing"}, {1, "a resolved"}, {2, "a resolved"}}, "a resolved 1", "a firing, a resolved"},
		"only a resolve":                     {[]event{{0, "a resolved"}}, "", ""},
		"resolved before firing":             {[]event{{0, "a resolved"}, {1, "a firing"}}, "a firing 1", "a firing"},
		"again just within 5 minutes":        {[]event{{0, "a firing"}, {time.Hour, "a resolved"}, {time.Hour + 5*time.Minute - time.Microsecond, "a firing"}}, "a firing 2", "a firing, a resolved, a firing"},
		"again after 5 minutes":              {[]event{{0, "a firing"}, {time.Hour, "a resolved"}, {time.Hour + 5*time.Minute, "a firing"}}, "a resolved 1, a firing 1", "a firing, a resolved, a firing"},
		"again, then a repeat":               {[]event{{0, "a firing"}, {1, "a resolved"}, {2, "a firing"}, {3, "a firing"}}, "a firing 3", "a firing, a resolved, a firing"},
		"the clock of a replica runs behind": {[]event{{time.Second, "a firing"}, {2 * time.Second, "a resolved"}, {0, "a firing"}}, "a firing 2", "a firing, a resolved, a firing"},
	} {
		for mode, each := range map[string]bool{"in one batch": false, "one by one": true} {
			t.Run(name+" "+mode, func(t *testing.T) {
				t.Parallel()
				s, pool := setup(t)
				for _, e := range tt.events {
					insertAt(t, s, start.Add(e.after), e.payload)
					if each {
						process(t, s)
					}
				}
				process(t, s)
				got, messages := groups(t, pool)
				if got != tt.wantGroups || messages != tt.wantTo {
					t.Errorf("groups %q, messages %q; want %q, %q", got, messages, tt.wantGroups, tt.wantTo)
				}
				// Every event knows its group, unless there was none to close.
				var lost int
				if err := pool.QueryRow(t.Context(), `SELECT count(*) FROM alert_event AS e WHERE normalized->>'status' = 'firing'
					AND NOT EXISTS (SELECT FROM alert_group AS g WHERE g.id = e.alert_group_id AND g.fingerprint = e.normalized->>'fingerprint')`).Scan(&lost); err != nil || lost != 0 {
					t.Errorf("%d events without their group, %v", lost, err)
				}
			})
		}
	}
}

func TestAGroupShowsTheLastAlert(t *testing.T) {
	t.Parallel()
	s, pool := setup(t)
	insertAt(t, s, start, "a warning")
	insertAt(t, s, start.Add(time.Minute), "a firing") // critical
	process(t, s)
	var severity, labels string
	var first, last time.Time
	if err := pool.QueryRow(t.Context(), "SELECT severity, labels::text, first_event_at, last_event_at FROM alert_group").Scan(&severity, &labels, &first, &last); err != nil {
		t.Fatal(err)
	}
	if severity != "critical" || labels != "{}" || !first.Equal(start) || !last.Equal(start.Add(time.Minute)) {
		t.Errorf("severity %s, labels %s, first %v, last %v", severity, labels, first, last)
	}
}

// E27 and E30.
func TestAnAcknowledgedOrSnoozedGroupIsOpen(t *testing.T) {
	t.Parallel()
	for _, status := range []string{"acknowledged", "snoozed"} {
		s, pool := setup(t)
		insertAt(t, s, start, "a firing")
		process(t, s)
		if _, err := pool.Exec(t.Context(), "UPDATE alert_group SET status = $1", status); err != nil {
			t.Fatal(err)
		}
		insertAt(t, s, start.Add(time.Second), "a firing")
		process(t, s)
		if got, messages := groups(t, pool); got != "a "+status+" 2" || messages != "a firing" {
			t.Errorf("a repeat: groups %q, messages %q", got, messages)
		}
		insertAt(t, s, start.Add(2*time.Second), "a resolved")
		process(t, s)
		if got, _ := groups(t, pool); got != "a resolved 2" {
			t.Errorf("a resolve: groups %q", got)
		}
	}
}

// E08, also for what the source says.
func TestASuppressedGroupTellsNobody(t *testing.T) {
	t.Parallel()
	s, pool := setup(t)
	insertAt(t, s, start, "a firing")
	process(t, s)
	if _, err := pool.Exec(t.Context(), "UPDATE alert_group SET suppressed = true"); err != nil {
		t.Fatal(err)
	}
	for i, payload := range []string{"a resolved", "a firing"} {
		insertAt(t, s, start.Add(time.Duration(i+1)*time.Second), payload)
	}
	process(t, s)
	if got, messages := groups(t, pool); got != "a firing 2" || messages != "a firing" {
		t.Errorf("groups %q, messages %q", got, messages)
	}
}

// With an old group that was resolved a moment ago and another one open, a
// reopen would make two.
func TestAnOpenGroupIsPreferredToAReopen(t *testing.T) {
	t.Parallel()
	s, pool := setup(t)
	insertAt(t, s, start, "a firing")
	insertAt(t, s, start.Add(time.Second), "a resolved")
	insertAt(t, s, start.Add(time.Hour), "a firing")
	process(t, s)
	if _, err := pool.Exec(t.Context(), "UPDATE alert_group SET resolved_at = $1 WHERE status = 'resolved'", start.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	insertAt(t, s, start.Add(time.Hour+time.Second), "a firing")
	process(t, s)
	if got, _ := groups(t, pool); got != "a resolved 1, a firing 2" {
		t.Errorf("groups %q", got)
	}
}

func TestAFingerprintBelongsToAnIntegration(t *testing.T) {
	t.Parallel()
	s, pool := setup(t)
	other := uuid.NewString()
	if _, err := pool.Exec(t.Context(), `INSERT INTO integration (organization_id, id, name, source_type, created_at, updated_at)
		SELECT organization_id, $1, 'other', source_type, created_at, updated_at FROM integration`, other); err != nil {
		t.Fatal(err)
	}
	insertAt(t, s, start, "a firing")
	if _, err := s.InsertEvents(t.Context(), org, []store.NewEvent{{IntegrationID: other, ReceivedAt: start, Payload: []byte("a firing")}}); err != nil {
		t.Fatal(err)
	}
	process(t, s)
	process(t, s)
	if got, _ := groups(t, pool); got != "a firing 1, a firing 1" {
		t.Errorf("groups %q", got)
	}
}

// Requirement A3 (dedup), with two ingest and three engine workers at once: 1,000
// equal alerts are one group and one page.
func TestAThousandEqualAlertsAreOnePage(t *testing.T) {
	t.Parallel()
	databaseURL := dbtest.New(t)
	pool := dbtest.Open(t, databaseURL)
	s := setupOn(t, pool)
	var ingest, engines sync.WaitGroup
	stored := make(chan struct{})
	for range 2 {
		ingest.Go(func() {
			for range 50 {
				events := make([]store.NewEvent, 10)
				for i := range events {
					events[i] = store.NewEvent{IntegrationID: store.Default.ID, ReceivedAt: start, Payload: []byte("a firing")}
				}
				if _, err := s.InsertEvents(t.Context(), org, events); err != nil {
					t.Error(err)
				}
			}
		})
	}
	for range 3 {
		engines.Go(func() {
			for {
				last := false
				select {
				case <-stored:
					last = true
				default:
				}
				count, err := s.ProcessInbox(t.Context(), org, start, 37, toAlert)
				if err != nil {
					t.Error(err)
					return
				}
				if last && count == 0 {
					return
				}
			}
		})
	}
	ingest.Wait()
	close(stored)
	engines.Wait()
	process(t, s) // an engine leaves when another one holds the integration
	if got, messages := groups(t, pool); got != "a firing 1000" || messages != "a firing" {
		t.Errorf("groups %q, messages %q", got, messages)
	}
}

// The index is the guarantee: it holds without the lock on the integration.
func TestOneOpenGroupWithoutTheLock(t *testing.T) {
	t.Parallel()
	_, pool := setup(t)
	q := gen.New(pool)
	var wg sync.WaitGroup
	created := make(chan string, 50)
	for range 50 {
		wg.Go(func() {
			group, err := q.UpsertAlertGroup(t.Context(), gen.UpsertAlertGroupParams{
				OrganizationID: org, ID: uuid.NewString(), IntegrationID: store.Default.ID, Fingerprint: "a",
				Title: "x", Severity: "info", Labels: []byte("{}"), ReceivedAt: start, Now: start,
			})
			if err != nil {
				t.Error(err)
			} else if group.EventCount == 1 {
				created <- fmt.Sprint(group.ID)
			}
		})
	}
	wg.Wait()
	if got, _ := groups(t, pool); got != "a firing 50" || len(created) != 1 {
		t.Errorf("groups %q, %d created", got, len(created))
	}
}
