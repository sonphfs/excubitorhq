// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/sonphfs/excubitorhq/internal/clock"
	"github.com/sonphfs/excubitorhq/internal/escalation"
	"github.com/sonphfs/excubitorhq/internal/platform/db/dbtest"
	"github.com/sonphfs/excubitorhq/internal/store"
)

// The acceptance test of EXC-358: while 100,000 events wait for the engine,
// and as many messages for the chat of the server, people are paged as usual.
func TestABacklogDoesNotDelayPages(t *testing.T) {
	t.Parallel()
	const events, limit = 100_000, 10 * time.Second
	fake, telegramURL := startTelegram(t)
	databaseURL := dbtest.New(t)
	pool := dbtest.Open(t, databaseURL)
	t.Cleanup(func() { // after the server: dbtest reads every row then, and the program has not touched these
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		for _, sql := range []string{"DELETE FROM alert_event WHERE processed_at IS NULL", "DELETE FROM notification WHERE alert_event_id < 0 AND attempt_count = 0"} {
			if _, err := pool.Exec(ctx, sql); err != nil {
				t.Error(err)
			}
		}
	})
	server := startServer(t, databaseURL, telegramURL, "ingest,engine,notifier")
	s, system, org := store.New(pool), clock.NewSystem(), store.Default.OrganizationID
	now := system.Now()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(t.Context(), sql, args...); err != nil {
			t.Fatal(err)
		}
	}

	user, err := s.CreateUser(t.Context(), org, store.User{Email: "ann@example.com", Name: "Ann", Role: "user", TimeZone: "UTC"}, now)
	if err != nil {
		t.Fatal(err)
	}
	link(t, s, user.ID, "5")
	team, err := s.CreateTeam(t.Context(), org, "Core", now)
	if err != nil {
		t.Fatal(err)
	}
	steps := make([]escalation.Step, 5)
	for i := range steps {
		steps[i] = escalation.Step{Kind: escalation.User, TargetID: user.ID, Wait: time.Hour}
	}
	policy, err := s.CreatePolicy(t.Context(), org, store.Policy{TeamID: team.ID, Name: "P", Policy: escalation.Policy{Steps: steps}}, now)
	if err != nil {
		t.Fatal(err)
	}
	exec("UPDATE integration SET escalation_policy_id = $1", policy.ID)
	pages := func() (count int) {
		for _, r := range requestsOf(fake, "sendMessage") {
			if strings.Contains(string(r.Body), `"chat_id":"5"`) {
				count++
			}
		}
		return count
	}
	server.sendAlert(t, `{"title":"Disk is full"}`)
	waitUntil(t, "the first page arrives", func() bool { return pages() == 1 })

	exec("UPDATE integration SET escalation_policy_id = NULL")
	exec(`INSERT INTO alert_event (organization_id, integration_id, received_at, payload_size, payload_hash, raw_payload)
		SELECT i.organization_id, i.id, now(), length(p.text), sha256(p.text::bytea), p.text::bytea
		FROM integration AS i, generate_series(1, $1::integer) AS n, LATERAL (SELECT '{"title":"Backlog ' || n || '"}' AS text) AS p`, events)
	// What the backlog becomes later, all at once.
	exec(`INSERT INTO notification (organization_id, id, alert_event_id, alert_event_received_at, channel, recipient, message, next_attempt_at, created_at)
		SELECT o.id, gen_random_uuid(), -n, now(), 'telegram', '42', 'Backlog', now(), now()
		FROM organization AS o, generate_series(1, $1::integer) AS n`, events)
	for page := 2; page <= len(steps); page++ {
		due := system.Now()
		exec("UPDATE alert_group_timer SET due_at = now() WHERE kind = 'escalation_step' AND executed_at IS NULL")
		waitUntil(t, "the next page arrives", func() bool { return pages() == page })
		took := system.Now().Sub(due)
		var left, waiting int
		if err := pool.QueryRow(t.Context(), `SELECT (SELECT count(*) FROM alert_event WHERE processed_at IS NULL),
			(SELECT count(*) FROM notification WHERE status = 'pending')`).Scan(&left, &waiting); err != nil {
			t.Fatal(err)
		}
		t.Logf("page %d took %v, with %d events and %d messages waiting", page, took, left, waiting)
		if took > limit {
			t.Errorf("page %d took %v, want %v at most", page, took, limit)
		}
		if left < events/2 {
			t.Errorf("only %d events were waiting, so this shows nothing", left)
		}
	}
}
