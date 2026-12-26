// SPDX-License-Identifier: Apache-2.0

package store_test

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/sonphfs/excubitorhq/internal/store"
	"github.com/sonphfs/excubitorhq/internal/store/gen"
)

// groupLog returns "<seconds after start> <kind> <from>><to> <actor>" of
// every row in its order.
func groupLog(t *testing.T, pool *pgxpool.Pool) string {
	t.Helper()
	var log string
	if err := pool.QueryRow(t.Context(), `SELECT coalesce(string_agg(concat_ws(' ', extract(epoch FROM occurred_at - $1)::int, kind,
		from_status || '>' || to_status, coalesce(actor_user_id::text, actor_kind)), ', ' ORDER BY id), '') FROM alert_group_event`, start).Scan(&log); err != nil {
		t.Fatal(err)
	}
	return log
}

// acknowledge writes to the table and the log, also what the store would
// refuse.
func acknowledge(t *testing.T, pool *pgxpool.Pool, groupID, userID string, at time.Time) {
	t.Helper()
	if _, err := pool.Exec(t.Context(), "UPDATE alert_group SET status = 'acknowledged' WHERE id = $1", groupID); err != nil {
		t.Fatal(err)
	}
	from, to := "firing", "acknowledged"
	if err := gen.New(pool).LogAlertGroupEvent(t.Context(), gen.LogAlertGroupEventParams{
		OrganizationID: org, AlertGroupID: groupID, Kind: "acknowledged", FromStatus: &from, ToStatus: &to,
		ActorKind: "user", ActorUserID: &userID, OccurredAt: at,
	}); err != nil {
		t.Fatal(err)
	}
}

func groupID(t *testing.T, pool *pgxpool.Pool) string {
	t.Helper()
	var id string
	if err := pool.QueryRow(t.Context(), "SELECT id FROM alert_group").Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

// send lets a notifier send everything that is due.
func send(t *testing.T, s *store.Store, at time.Time) {
	t.Helper()
	for all := claim(t, s, at); len(all) > 0; all = claim(t, s, at) {
		for _, n := range all {
			if _, err := s.MarkSent(t.Context(), org, n, at, "1"); err != nil {
				t.Fatal(err)
			}
		}
		release(t, s, at, store.Release{}, all...)
	}
}

func processAt(t *testing.T, s *store.Store, at time.Time, payload string) {
	t.Helper()
	insertAt(t, s, at, payload)
	if _, err := s.ProcessInbox(t.Context(), org, at, 10, toAlert); err != nil {
		t.Fatal(err)
	}
}

// The acceptance criteria AC-N18-01 and AC-N18-02.
func TestTheLogOfAGroup(t *testing.T) {
	t.Parallel()
	s, pool := setup(t)
	ann := uuid.NewString()
	after := func(seconds int) time.Time { return start.Add(time.Duration(seconds) * time.Second) }

	processAt(t, s, after(0), "a firing")
	id := groupID(t, pool)
	send(t, s, after(3))
	processAt(t, s, after(10), "a firing") // a repeat changes nothing
	if got, err := s.Responses(t.Context(), org, id); err != nil || len(got) != 0 {
		t.Errorf("before the acknowledgement: %v, %v", got, err)
	}
	acknowledge(t, pool, id, ann, after(63))
	processAt(t, s, after(100), "a resolved")
	send(t, s, after(101)) // that it is over is no page
	processAt(t, s, after(200), "a firing")
	send(t, s, after(205))
	acknowledge(t, pool, id, ann, after(215))
	acknowledge(t, pool, id, ann, after(230)) // only the first one counts

	want := strings.Join([]string{
		"0 created source", "3 notified system", "63 acknowledged firing>acknowledged " + ann, "100 resolved acknowledged>resolved source",
		"200 reopened resolved>firing source", "205 notified system",
		"215 acknowledged firing>acknowledged " + ann, "230 acknowledged firing>acknowledged " + ann,
	}, ", ")
	if got := groupLog(t, pool); got != want {
		t.Errorf("log\n%s, want\n%s", got, want)
	}
	got, err := s.Responses(t.Context(), org, id)
	if err != nil || !slices.Equal(got, []store.Response{{NotifiedAt: after(3), AcknowledgedAt: after(63)}, {NotifiedAt: after(205), AcknowledgedAt: after(215)}}) {
		t.Errorf("responses %v, %v", got, err)
	}
	if other, err := s.Responses(t.Context(), uuid.NewString(), id); err != nil || len(other) != 0 {
		t.Errorf("another organization sees %v, %v", other, err)
	}
}

func TestOnlyTheFirstPageIsLogged(t *testing.T) {
	t.Parallel()
	s, pool := setup(t)
	processAt(t, s, start, "a firing")
	// A second page of the same group, as an escalation makes them.
	if _, err := pool.Exec(t.Context(), `INSERT INTO notification
		(organization_id, id, alert_event_id, alert_event_received_at, alert_group_id, channel, recipient, message, next_attempt_at, created_at)
		SELECT organization_id, gen_random_uuid(), alert_event_id, alert_event_received_at, alert_group_id, channel, '43', message, next_attempt_at, created_at
		FROM notification`); err != nil {
		t.Fatal(err)
	}
	pages := claim(t, s, start)
	if len(pages) != 2 {
		t.Fatalf("%d pages, want 2", len(pages))
	}
	for i, page := range pages {
		if _, err := s.MarkSent(t.Context(), org, page, start.Add(time.Duration(i+1)*time.Second), "1"); err != nil {
			t.Fatal(err)
		}
	}
	if got, want := groupLog(t, pool), "0 created source, 1 notified system"; got != want {
		t.Errorf("log %q, want %q", got, want)
	}
	if _, err := s.MarkSent(t.Context(), org, pages[0], start, "1"); err == nil || !strings.Contains(err.Error(), "lease") {
		t.Errorf("sent twice: %v", err)
	}
}

// Nobody was paged if the page failed, even when the end of the alert is told.
func TestTheEndOfAnAlertIsNoPage(t *testing.T) {
	t.Parallel()
	s, pool := setup(t)
	processAt(t, s, start, "a firing")
	if err := s.MarkFailed(t.Context(), org, claim(t, s, start)[0], start, "blocked"); err != nil {
		t.Fatal(err)
	}
	processAt(t, s, start.Add(time.Second), "a resolved")
	send(t, s, start.Add(2*time.Second))
	if got, want := groupLog(t, pool), "0 created source, 1 resolved firing>resolved source"; got != want {
		t.Errorf("log %q, want %q", got, want)
	}
}

func TestAnUnreadablePayloadHasNoLog(t *testing.T) {
	t.Parallel()
	s, pool := setup(t)
	insert(t, s, "x")
	if _, err := s.ProcessInbox(t.Context(), org, start, 1, toChat); err != nil {
		t.Fatal(err)
	}
	send(t, s, start)
	if got := groupLog(t, pool); got != "" {
		t.Errorf("log %q", got)
	}
}

func TestTheLogOfAGroupIsAppendOnly(t *testing.T) {
	t.Parallel()
	s, pool := setup(t)
	processAt(t, s, start, "a firing")
	for _, sql := range []string{"UPDATE alert_group_event SET kind = 'resolved'", "DELETE FROM alert_group_event", "TRUNCATE alert_group_event"} {
		if _, err := pool.Exec(t.Context(), sql); err == nil || !strings.Contains(err.Error(), "append-only") {
			t.Errorf("%s: %v, want a refusal", sql, err)
		}
	}
	if got := groupLog(t, pool); got != "0 created source" {
		t.Errorf("log %q", got)
	}
}
