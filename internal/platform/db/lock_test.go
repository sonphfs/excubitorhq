// SPDX-License-Identifier: Apache-2.0

package db_test

import (
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/sonphfs/excubitorhq/internal/platform/db"
	"github.com/sonphfs/excubitorhq/internal/platform/db/dbtest"
)

func TestOneReplicaWorksAlone(t *testing.T) {
	testAlone(t, dbtest.Pool(t))
}

func TestOneReplicaWorksAloneThroughPgBouncer(t *testing.T) {
	pool, err := db.Open(t.Context(), dbtest.ThroughPgBouncer(t, dbtest.New(t)),
		db.Options{Name: "test", MaxConns: 4, StatementTimeout: 30 * time.Second, PollOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	testAlone(t, pool)
}

func testAlone(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	try := func(name string) bool {
		t.Helper()
		called := false
		alone, err := db.Alone(t.Context(), pool, name, func(pgx.Tx) error { called = true; return nil })
		if err != nil || alone != called {
			t.Fatalf("alone %t, called %t, %v", alone, called, err)
		}
		return alone
	}
	var pid int
	alone, err := db.Alone(t.Context(), pool, "work", func(tx pgx.Tx) error {
		if try("work") || !try("other work") {
			t.Error("the lock does not follow the name")
		}
		if err := tx.QueryRow(t.Context(), "SELECT pg_backend_pid()").Scan(&pid); err != nil {
			return err
		}
		// The replica dies.
		if _, err := pool.Exec(t.Context(), "SELECT pg_terminate_backend($1, 5000)", pid); err != nil {
			t.Error(err)
		}
		if !try("work") {
			t.Error("the lock outlives its owner")
		}
		return nil
	})
	if !alone || err == nil {
		t.Errorf("alone %t, %v; want an error", alone, err)
	}
	if !try("work") {
		t.Error("the lock is not free")
	}
}

// A replica that finds another one at work reports no problem.
func TestAPartitionIsLeftToTheReplicaAtWork(t *testing.T) {
	t.Parallel()
	pool := dbtest.Pool(t)
	now := time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)
	maintain(t, pool, now)
	later := now.AddDate(0, 0, 200)
	alone, err := db.Alone(t.Context(), pool, "alert_event_p20270103", func(pgx.Tx) error {
		if state := maintain(t, pool, later); len(state.Dropped) != 7 || len(state.Overdue) != 0 {
			t.Errorf("%+v", state)
		}
		return nil
	})
	if !alone || err != nil {
		t.Errorf("alone %t, %v", alone, err)
	}
	if state := maintain(t, pool, later); !slices.Equal(state.Dropped, []string{"alert_event_p20270103"}) {
		t.Errorf("%+v", state)
	}
}
