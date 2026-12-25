// SPDX-License-Identifier: Apache-2.0

package db_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/sonphfs/excubitorhq/internal/platform/db"
	"github.com/sonphfs/excubitorhq/internal/platform/db/dbtest"
)

const insertEvent = `INSERT INTO alert_event (organization_id, integration_id, received_at, payload_size, payload_hash, raw_payload)
	VALUES (gen_random_uuid(), gen_random_uuid(), $1, 2, sha256('{}'), '{}')`

func maintain(t *testing.T, pool *pgxpool.Pool, now time.Time) *db.Partitions {
	t.Helper()
	state, err := db.MaintainPartitions(t.Context(), pool, now, 90)
	if err != nil {
		t.Fatal(err)
	}
	return state
}

func countPartitions(t *testing.T, pool *pgxpool.Pool) (count int, first, last string) {
	t.Helper()
	if err := pool.QueryRow(t.Context(), `SELECT count(*), min(inhrelid::regclass::text), max(inhrelid::regclass::text)
		FROM pg_inherits WHERE inhparent = 'alert_event'::regclass`).Scan(&count, &first, &last); err != nil {
		t.Fatal(err)
	}
	return count, first, last
}

// The acceptance test of EXC-159.
func TestAHundredDaysOfPartitions(t *testing.T) {
	t.Parallel()
	pool := dbtest.Pool(t)
	first := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	dropped := 0
	for day := range 100 {
		now := first.AddDate(0, 0, day).Add(10 * time.Hour)
		if day == 99 {
			now = now.Add(14*time.Hour - time.Second) // the last second of the day
		}
		state := maintain(t, pool, now)
		if state.TomorrowMissing || len(state.Overdue) != 0 {
			t.Fatalf("day %d: %+v", day, state)
		}
		dropped += len(state.Dropped)
		if _, err := pool.Exec(t.Context(), insertEvent, now); err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(t.Context(), "UPDATE alert_event SET processed_at = $1, outcome = 'applied' WHERE processed_at IS NULL", now); err != nil {
			t.Fatal(err)
		}
	}
	// The last day is 10 April. The kept days are those that ended less than
	// 90 days before, and that is 10 January and later.
	count, oldest, newest := countPartitions(t, pool)
	if count != 91+7 || oldest != "alert_event_p20270110" || newest != "alert_event_p20270417" || dropped != 9 {
		t.Errorf("%d partitions from %s to %s, %d dropped", count, oldest, newest, dropped)
	}
	var events int
	if err := pool.QueryRow(t.Context(), "SELECT count(*) FROM alert_event").Scan(&events); err != nil || events != 91 {
		t.Errorf("%d events, %v; want 91", events, err)
	}
}

func TestAnUnprocessedEventKeepsItsPartition(t *testing.T) {
	t.Parallel()
	pool := dbtest.Pool(t)
	now := time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)
	maintain(t, pool, now)
	if _, err := pool.Exec(t.Context(), insertEvent, now); err != nil {
		t.Fatal(err)
	}
	later := now.AddDate(0, 0, 200)
	state := maintain(t, pool, later)
	if !slices.Equal(state.Overdue, []string{"alert_event_p20270101"}) || len(state.Dropped) != 7 || state.TomorrowMissing {
		t.Errorf("%+v", state)
	}
	if _, err := pool.Exec(t.Context(), "UPDATE alert_event SET processed_at = $1, outcome = 'applied'", later); err != nil {
		t.Fatal(err)
	}
	if state = maintain(t, pool, later); !slices.Equal(state.Dropped, []string{"alert_event_p20270101"}) || len(state.Overdue) != 0 {
		t.Errorf("after the event was processed: %+v", state)
	}
}

func TestAPartitionOfAnotherNameIsNotDropped(t *testing.T) {
	t.Parallel()
	pool := dbtest.Pool(t)
	if _, err := pool.Exec(t.Context(), "CREATE TABLE archive PARTITION OF alert_event FOR VALUES FROM ('2020-01-01Z') TO ('2021-01-01Z')"); err != nil {
		t.Fatal(err)
	}
	if state := maintain(t, pool, time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)); len(state.Dropped)+len(state.Overdue) != 0 {
		t.Errorf("%+v", state)
	}
}

func TestPartitionsWhileTheTableIsInUse(t *testing.T) {
	t.Parallel()
	pool := dbtest.Pool(t)
	now := time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)
	maintain(t, pool, now)
	later := now.AddDate(0, 0, 200)

	// A long transaction that has written an event.
	tx, err := pool.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(t.Context())) }()
	if _, err := tx.Exec(t.Context(), insertEvent, now.AddDate(0, 0, 1)); err != nil {
		t.Fatal(err)
	}
	state, err := db.MaintainPartitions(t.Context(), pool, later, 90)
	// New partitions do not wait for it. A drop gives up, so that new alerts
	// do not queue up behind it.
	if e, ok := errors.AsType[*pgconn.PgError](err); !ok || e.Code != "55P03" { // lock_not_available
		t.Errorf("error %v, want a lock timeout", err)
	}
	if state == nil || state.TomorrowMissing || len(state.Overdue) != 8 || len(state.Dropped) != 0 {
		t.Errorf("%+v", state)
	}
	if err := tx.Rollback(t.Context()); err != nil {
		t.Fatal(err)
	}
	if state = maintain(t, pool, later); len(state.Dropped) != 8 {
		t.Errorf("after the transaction: %+v", state)
	}
}

func TestTwoReplicasMaintainPartitionsAtOnce(t *testing.T) {
	t.Parallel()
	pool := dbtest.Pool(t)
	now := time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)
	for _, at := range []time.Time{now, now.AddDate(0, 0, 200)} {
		results := make(chan error, 4)
		for range cap(results) {
			go func() {
				state, err := db.MaintainPartitions(t.Context(), pool, at, 90)
				if err == nil && (state.TomorrowMissing || len(state.Overdue) > 0) {
					err = errors.New("wrong state: " + strings.Join(state.Overdue, " "))
				}
				results <- err
			}()
		}
		for range cap(results) {
			if err := <-results; err != nil {
				t.Error(err)
			}
		}
	}
	if count, first, _ := countPartitions(t, pool); count != 8 || first != "alert_event_p20270720" {
		t.Errorf("%d partitions from %s", count, first)
	}
}

// A partition has what its parent has, or a query on it would be slow.
func TestAPartitionHasTheIndexesOfTheTable(t *testing.T) {
	t.Parallel()
	pool := dbtest.Pool(t)
	maintain(t, pool, time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC))
	count := func(table string) (indexes, checks, notNull int) {
		if err := pool.QueryRow(t.Context(), `SELECT (SELECT count(*) FROM pg_index WHERE indrelid = $1::text::regclass AND indisvalid),
			(SELECT count(*) FROM pg_constraint WHERE conrelid = $1::text::regclass AND contype = 'c'),
			(SELECT count(*) FROM pg_attribute WHERE attrelid = $1::text::regclass AND attnum > 0 AND attnotnull)`, table).Scan(&indexes, &checks, &notNull); err != nil {
			t.Fatal(err)
		}
		return indexes, checks, notNull
	}
	indexes, checks, notNull := count("alert_event")
	if i, c, n := count("alert_event_p20270101"); i != indexes || c != checks || n != notNull || i < 4 || c < 4 {
		t.Errorf("%d indexes, %d checks and %d NOT NULL columns; the table has %d, %d and %d", i, c, n, indexes, checks, notNull)
	}
}
