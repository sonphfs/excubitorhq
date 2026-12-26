// SPDX-License-Identifier: Apache-2.0

package store_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/sonphfs/excubitorhq/internal/store"
)

var timerKinds = []string{"snooze_expiry", "hold_end"}

// newGroup makes an alert fire and returns the ID of its group.
func newGroup(t *testing.T, s *store.Store, pool *pgxpool.Pool, fingerprint string) string {
	t.Helper()
	insert(t, s, fingerprint)
	if _, err := s.ProcessInbox(t.Context(), org, start, 10, func(e store.Event) store.Decision {
		d := toChat(e)
		d.Alert = &store.Alert{Title: "x", Severity: "critical", Status: "firing", Fingerprint: fingerprint}
		return d
	}); err != nil {
		t.Fatal(err)
	}
	var id string
	if err := pool.QueryRow(t.Context(), "SELECT id FROM alert_group WHERE fingerprint = $1", fingerprint).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func scheduleTimer(t *testing.T, s *store.Store, groupID, kind string, after time.Duration) {
	t.Helper()
	if err := s.ScheduleTimer(t.Context(), org, store.Timer{AlertGroupID: groupID, Kind: kind, DueAt: start.Add(after)}, start); err != nil {
		t.Fatal(err)
	}
}

func dueTimers(t *testing.T, s *store.Store, after time.Duration) []store.Timer {
	t.Helper()
	due, err := s.DueTimers(t.Context(), org, start.Add(after), timerKinds, store.Timer{}, 100)
	if err != nil {
		t.Fatal(err)
	}
	return due
}

func execute(t *testing.T, s *store.Store, timer store.Timer) bool {
	t.Helper()
	executed, err := s.ExecuteTimer(t.Context(), org, timer, start.Add(time.Hour), func(*store.Store) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	return executed
}

func TestDueTimersComeInOrder(t *testing.T) {
	t.Parallel()
	s, pool := setup(t)
	group := newGroup(t, s, pool, "a")
	scheduleTimer(t, s, group, "hold_end", 2*time.Second)
	scheduleTimer(t, s, group, "snooze_expiry", time.Second)
	scheduleTimer(t, s, group, "silence_expiry", time.Second) // a kind of a newer server
	for range 3 {
		scheduleTimer(t, s, group, "hold_end", 3*time.Second) // the ID decides
	}
	scheduleTimer(t, s, group, "hold_end", 3*time.Second+time.Microsecond)

	if due := dueTimers(t, s, time.Second-time.Microsecond); len(due) != 0 {
		t.Errorf("too early: %v", due)
	}
	all := dueTimers(t, s, 3*time.Second)
	if len(all) != 5 || all[0].Kind != "snooze_expiry" || !all[1].DueAt.Equal(start.Add(2*time.Second)) || all[0].AlertGroupID != group {
		t.Fatalf("%v", all)
	}
	var pages []store.Timer
	for after := (store.Timer{}); ; after = pages[len(pages)-1] {
		page, err := s.DueTimers(t.Context(), org, start.Add(3*time.Second), timerKinds, after, 2)
		if err != nil {
			t.Fatal(err)
		}
		if len(page) == 0 {
			break
		}
		pages = append(pages, page...)
	}
	if !slices.Equal(pages, all) {
		t.Errorf("in pages: %v\nat once: %v", pages, all)
	}
	other, err := s.DueTimers(t.Context(), uuid.NewString(), start.Add(time.Hour), timerKinds, store.Timer{}, 10)
	if err != nil || len(other) != 0 {
		t.Errorf("another organization sees %v, %v", other, err)
	}
	if none, err := s.DueTimers(t.Context(), org, start.Add(time.Hour), nil, store.Timer{}, 10); err != nil || len(none) != 0 {
		t.Errorf("without a kind: %v, %v", none, err)
	}
}

func TestATimerAndItsWorkAreOneChange(t *testing.T) {
	t.Parallel()
	s, pool := setup(t)
	group := newGroup(t, s, pool, "a")
	scheduleTimer(t, s, group, "hold_end", 0)
	timer := dueTimers(t, s, 0)[0]
	next := func(tx *store.Store) error {
		return tx.ScheduleTimer(t.Context(), org, store.Timer{AlertGroupID: group, Kind: "snooze_expiry", DueAt: start}, start)
	}
	// ErrNoRows must not pass for a timer that is gone.
	for _, problem := range []error{errors.New("broken"), pgx.ErrNoRows} {
		executed, err := s.ExecuteTimer(t.Context(), org, timer, start, func(tx *store.Store) error { return errors.Join(next(tx), problem) })
		if executed || !errors.Is(err, problem) {
			t.Errorf("executed %t, %v", executed, err)
		}
		if due := dueTimers(t, s, 0); len(due) != 1 || due[0] != timer {
			t.Errorf("after a failure: %v", due)
		}
	}
	now := start.Add(5 * time.Second)
	if executed, err := s.ExecuteTimer(t.Context(), org, timer, now, next); !executed || err != nil {
		t.Errorf("executed %t, %v", executed, err)
	}
	if due := dueTimers(t, s, 0); len(due) != 1 || due[0].Kind != "snooze_expiry" {
		t.Errorf("after the work: %v", due)
	}
	if execute(t, s, timer) {
		t.Error("executed twice")
	}
	var executedAt time.Time
	if err := pool.QueryRow(t.Context(), "SELECT executed_at FROM alert_group_timer WHERE id = $1", timer.ID).Scan(&executedAt); err != nil || !executedAt.Equal(now) {
		t.Errorf("executed at %v, %v", executedAt, err)
	}
	if executed, err := s.ExecuteTimer(t.Context(), uuid.NewString(), dueTimers(t, s, 0)[0], now, next); executed || err != nil {
		t.Errorf("for another organization: %t, %v", executed, err)
	}
}

// E15: somebody acknowledges an alert at the moment when its timer falls due.
// Either the timer comes first or it never runs, and nobody waits in a
// circle.
func TestCancelAgainstExecute(t *testing.T) {
	t.Parallel()
	s, pool := setup(t)
	group, other := newGroup(t, s, pool, "a"), newGroup(t, s, pool, "b")
	scheduleTimer(t, s, group, "hold_end", 0)
	scheduleTimer(t, s, other, "snooze_expiry", 0)
	due := dueTimers(t, s, 0)
	slices.SortFunc(due, func(a, b store.Timer) int { return strings.Compare(a.Kind, b.Kind) }) // hold_end first

	// The person is first. The engine does not wait.
	tx, err := pool.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(t.Context())) }()
	const acknowledge = "UPDATE alert_group SET status = 'acknowledged' WHERE id = $1"
	if _, err := tx.Exec(t.Context(), acknowledge, group); err != nil {
		t.Fatal(err)
	}
	if execute(t, s, due[0]) {
		t.Error("a timer of a group in use was executed")
	}
	if _, err := tx.Exec(t.Context(), "DELETE FROM alert_group_timer WHERE alert_group_id = $1 AND executed_at IS NULL", group); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(t.Context()); err != nil {
		t.Fatal(err)
	}
	if execute(t, s, due[0]) {
		t.Error("a cancelled timer was executed")
	}

	// The engine is first. The person waits, and then cancels what the timer
	// has scheduled.
	done := make(chan error, 1)
	executed, err := s.ExecuteTimer(t.Context(), org, due[1], start, func(tx *store.Store) error {
		go func() {
			done <- pgx.BeginFunc(t.Context(), pool, func(tx pgx.Tx) error {
				if _, err := tx.Exec(t.Context(), acknowledge, other); err != nil {
					return err
				}
				_, err := tx.Exec(t.Context(), "DELETE FROM alert_group_timer WHERE alert_group_id = $1 AND executed_at IS NULL", other)
				return err
			})
		}()
		waitForLock(t, pool)
		return tx.ScheduleTimer(t.Context(), org, store.Timer{AlertGroupID: other, Kind: "hold_end", DueAt: start}, start)
	})
	if !executed || err != nil {
		t.Errorf("executed %t, %v", executed, err)
	}
	if err := <-done; err != nil {
		t.Error(err)
	}
	if left := dueTimers(t, s, time.Hour); len(left) != 0 {
		t.Errorf("left: %v", left)
	}
}

// waitForLock returns when a connection to this database waits for a lock.
func waitForLock(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	for range 1000 {
		var waiting bool
		if err := pool.QueryRow(t.Context(), `SELECT EXISTS (SELECT FROM pg_stat_activity
			WHERE datname = current_database() AND wait_event_type = 'Lock'), pg_sleep(0.005)::text`).Scan(&waiting, new(string)); err != nil {
			t.Error(err)
			return
		}
		if waiting {
			return
		}
	}
	t.Error("nobody waits for a lock")
}

func TestCancelTimers(t *testing.T) {
	t.Parallel()
	s, pool := setup(t)
	group, other := newGroup(t, s, pool, "a"), newGroup(t, s, pool, "b")
	scheduleTimer(t, s, group, "hold_end", 0)
	if !execute(t, s, dueTimers(t, s, 0)[0]) {
		t.Fatal("not executed")
	}
	for i := range 3 {
		scheduleTimer(t, s, group, "hold_end", time.Duration(i)*time.Hour)
	}
	scheduleTimer(t, s, other, "hold_end", 0)
	for _, organization := range []string{uuid.NewString(), org} {
		if err := s.CancelTimers(t.Context(), organization, group); err != nil {
			t.Fatal(err)
		}
		want := "group 4, other 1"
		if organization == org {
			want = "group 1, other 1" // the executed one is history
		}
		var inGroup, inOther int
		if err := pool.QueryRow(t.Context(), `SELECT count(*) FILTER (WHERE alert_group_id = $1), count(*) FILTER (WHERE alert_group_id = $2)
			FROM alert_group_timer`, group, other).Scan(&inGroup, &inOther); err != nil {
			t.Fatal(err)
		}
		if got := fmt.Sprintf("group %d, other %d", inGroup, inOther); got != want {
			t.Errorf("%s, want %s", got, want)
		}
	}
}

func TestATimerNeedsAGroupAndAKnownKind(t *testing.T) {
	t.Parallel()
	s, pool := setup(t)
	for _, timer := range []store.Timer{
		{AlertGroupID: uuid.NewString(), Kind: "hold_end", DueAt: start},
		{AlertGroupID: newGroup(t, s, pool, "a"), Kind: "coffee", DueAt: start},
	} {
		if err := s.ScheduleTimer(t.Context(), org, timer, start); err == nil {
			t.Errorf("%+v was accepted", timer)
		}
	}
}
