// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sonphfs/excubitorhq/internal/app/engine"
	"github.com/sonphfs/excubitorhq/internal/clock"
	"github.com/sonphfs/excubitorhq/internal/platform/db"
	"github.com/sonphfs/excubitorhq/internal/platform/db/dbtest"
	"github.com/sonphfs/excubitorhq/internal/platform/obs"
	"github.com/sonphfs/excubitorhq/internal/store"
)

var (
	start = time.Date(2027, 1, 4, 9, 0, 0, 0, time.UTC)
	org   = store.Default.OrganizationID
)

// emptyInbox has no events, or blocks until its context ends.
type emptyInbox struct{ busy bool }

func (i emptyInbox) ProcessInbox(ctx context.Context, _ string, _ time.Time, _ int32, _ func(store.Event) store.Decision) (int, error) {
	if i.busy {
		<-ctx.Done()
	}
	return 0, ctx.Err()
}

type replica struct {
	engine  engine.Engine
	metrics *obs.Metrics
	log     *bytes.Buffer // read it after stop
	stop    func()
}

func startReplica(t *testing.T, fake *clock.Fake, s *store.Store, inbox engine.Inbox, handlers map[string]engine.TimerHandler) *replica {
	t.Helper()
	r := &replica{log: &bytes.Buffer{}, metrics: obs.NewMetrics()}
	r.engine = engine.Engine{
		Inbox: inbox, Timers: s, Clock: fake, Logger: slog.New(slog.NewTextHandler(r.log, nil)), OrganizationID: org,
		MaintainPartitions: func(context.Context, time.Time) error { return nil },
		RecordShifts:       func(context.Context, string, time.Time) (bool, error) { return false, nil },
		WarnOfGaps:         func(context.Context, string, time.Time, store.Voice) (bool, error) { return false, nil },
		TimerHandlers:      handlers,
		Metrics:            r.metrics.Engine(),
	}
	ctx, cancel := context.WithCancel(t.Context())
	var running sync.WaitGroup
	running.Go(func() { _ = r.engine.Run(ctx) })
	r.stop = func() { cancel(); running.Wait() }
	t.Cleanup(r.stop)
	return r
}

func (r *replica) scrape() string {
	w := httptest.NewRecorder()
	r.metrics.Handler().ServeHTTP(w, httptest.NewRequest("GET", "/metrics", nil))
	return w.Body.String()
}

// timers creates one group with a timer for each kind, due after a second
// and in this order. States counts the timers of each kind, for example
// "hold_end 1 of 2 executed".
func timers(t *testing.T, kinds ...string) (databaseURL string, s *store.Store, states func() string) {
	t.Helper()
	databaseURL = dbtest.New(t)
	pool := dbtest.Open(t, databaseURL)
	s = store.New(pool)
	if err := s.EnsureDefault(t.Context(), "generic", start); err != nil {
		t.Fatal(err)
	}
	for i, kind := range kinds {
		var group string
		if err := pool.QueryRow(t.Context(), `INSERT INTO alert_group (organization_id, id, integration_id, fingerprint, status, title, severity, labels,
			event_count, first_event_at, last_event_at, created_at, updated_at)
			VALUES ($1, gen_random_uuid(), $2, $3, 'firing', 'x', 'info', '{}', 1, $4, $4, $4, $4) RETURNING id`,
			org, store.Default.ID, fmt.Sprint(i), start).Scan(&group); err != nil {
			t.Fatal(err)
		}
		due := start.Add(time.Second + time.Duration(i)*time.Microsecond - time.Millisecond)
		if err := s.ScheduleTimer(t.Context(), org, store.Timer{AlertGroupID: group, Kind: kind, DueAt: due}, start); err != nil {
			t.Fatal(err)
		}
	}
	return databaseURL, s, func() (states string) {
		if err := pool.QueryRow(t.Context(), `SELECT coalesce(string_agg(kind || ' ' || executed || ' of ' || n || ' executed', ', ' ORDER BY kind), '')
			FROM (SELECT kind, count(*) AS n, count(executed_at) AS executed FROM alert_group_timer GROUP BY kind) AS k`).Scan(&states); err != nil {
			t.Fatal(err)
		}
		return states
	}
}

// The acceptance test of EXC-190, and E35: a replica dies in the middle of a tick.
func TestAnotherReplicaTakesTheTimerOfADeadOne(t *testing.T) {
	t.Parallel()
	databaseURL, s, states := timers(t, "acknowledgement_expiry")
	fake := clock.NewFake(start)
	followUp := func(ctx context.Context, tx *store.Store, timer store.Timer, now time.Time) error {
		return tx.ScheduleTimer(ctx, org, store.Timer{AlertGroupID: timer.AlertGroupID, Kind: "hold_end", DueAt: now.Add(time.Minute)}, now)
	}

	reached := make(chan struct{})
	doomedPool, err := db.Open(t.Context(), databaseURL, db.Options{Name: "doomed", MaxConns: 4, StatementTimeout: 30 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(doomedPool.Close)
	doomed := startReplica(t, fake, store.New(doomedPool), emptyInbox{}, map[string]engine.TimerHandler{
		"acknowledgement_expiry": func(ctx context.Context, tx *store.Store, timer store.Timer, now time.Time) error {
			err := followUp(ctx, tx, timer, now)
			close(reached)
			<-ctx.Done()
			return err
		},
	})
	fake.BlockUntil(2)
	fake.Advance(time.Second)
	<-reached // it holds the timer, and its work is not committed

	other := startReplica(t, fake, s, emptyInbox{}, map[string]engine.TimerHandler{"acknowledgement_expiry": followUp})
	fake.BlockUntil(3)
	if got := states(); got != "acknowledgement_expiry 0 of 1 executed" {
		t.Errorf("while the first replica is at work: %s", got)
	}

	// Its connections break before it can roll anything back.
	if _, err := dbtest.Open(t, databaseURL).Exec(t.Context(), "SELECT pg_terminate_backend(pid, 5000) FROM pg_stat_activity WHERE application_name = 'excubitor-doomed' AND datname = current_database()"); err != nil {
		t.Fatal(err)
	}
	doomed.stop()
	fake.BlockUntil(2)
	fake.Advance(time.Second)
	fake.BlockUntil(2)
	if got := states(); got != "acknowledgement_expiry 1 of 1 executed, hold_end 0 of 1 executed" {
		t.Errorf("one cycle later: %s", got)
	}
	other.stop()
	if !strings.Contains(other.log.String(), "timer executed") || !strings.Contains(other.log.String(), "late_seconds=1.001") {
		t.Errorf("log: %s", other.log)
	}
	// Only the replica whose transaction succeeded counts the timer.
	for r, want := range map[*replica]string{
		doomed: `excubitor_timer_fired_total{kind="acknowledgement_expiry"} 0`,
		other: `excubitor_timer_lateness_seconds_sum{kind="acknowledgement_expiry"} 1.001
excubitor_timer_lateness_seconds_count{kind="acknowledgement_expiry"} 1`,
	} {
		if got := r.scrape(); !strings.Contains(got, want+"\n") || strings.Contains(got, "excubitor_timer_scan_duration_seconds_count 0\n") {
			t.Errorf("no line %s in\n%s", want, got)
		}
	}
}

func TestTwoReplicasShareTheTimers(t *testing.T) {
	t.Parallel()
	kinds := make([]string, 250) // more than two pages
	for i := range kinds {
		kinds[i] = "acknowledgement_expiry"
	}
	databaseURL, _, states := timers(t, kinds...)
	fake := clock.NewFake(start)
	for range 2 {
		startReplica(t, fake, store.New(dbtest.Open(t, databaseURL)), emptyInbox{}, map[string]engine.TimerHandler{
			"acknowledgement_expiry": func(ctx context.Context, tx *store.Store, timer store.Timer, now time.Time) error {
				return tx.ScheduleTimer(ctx, org, store.Timer{AlertGroupID: timer.AlertGroupID, Kind: "hold_end", DueAt: now.Add(time.Hour)}, now)
			},
		})
	}
	fake.BlockUntil(4)
	if got := states(); got != "acknowledgement_expiry 0 of 250 executed" {
		t.Errorf("too early: %s", got)
	}
	fake.Advance(time.Second)
	fake.BlockUntil(4)
	if got := states(); got != "acknowledgement_expiry 250 of 250 executed, hold_end 0 of 250 executed" {
		t.Errorf("%s", got)
	}
}

func TestABadTimerDoesNotStopTheOthers(t *testing.T) {
	t.Parallel()
	bad := make([]string, 120) // more than a page
	for i := range bad {
		bad[i] = "snooze_expiry"
	}
	_, s, states := timers(t, append(bad, "hold_end", "silence_expiry", "acknowledgement_expiry")...)
	fake := clock.NewFake(start)
	r := startReplica(t, fake, s, emptyInbox{busy: true}, map[string]engine.TimerHandler{ // and a busy inbox does not either
		"snooze_expiry":          func(context.Context, *store.Store, store.Timer, time.Time) error { return errors.New("broken") },
		"hold_end":               func(context.Context, *store.Store, store.Timer, time.Time) error { panic("oops") },
		"acknowledgement_expiry": func(context.Context, *store.Store, store.Timer, time.Time) error { return nil },
	})
	for range 62 {
		fake.BlockUntil(1)
		fake.Advance(time.Second)
	}
	fake.BlockUntil(1)
	want := "acknowledgement_expiry 1 of 1 executed, hold_end 0 of 1 executed, silence_expiry 0 of 1 executed, snooze_expiry 0 of 120 executed"
	if got := states(); got != want {
		t.Errorf("%s", got)
	}
	r.stop()
	// Tried in every second, logged once a minute.
	if log := r.log.String(); strings.Count(log, "error=broken") != 240 || strings.Count(log, `error="panic: oops`) != 2 || strings.Contains(log, "tick failed") {
		t.Errorf("log: %s", log)
	}
}
