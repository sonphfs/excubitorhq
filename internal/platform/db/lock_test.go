// SPDX-License-Identifier: Apache-2.0

package db_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/sonphfs/excubitorhq/internal/clock"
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

// EXC-361: the network of a replica is cut in the middle of its work, and
// PostgreSQL hears nothing of it.
func TestAReplicaWithoutNetworkLosesItsLock(t *testing.T) {
	t.Parallel()
	databaseURL := dbtest.New(t)
	link, throughLink := dbtest.NewLink(t, databaseURL)
	cut, err := db.Open(t.Context(), throughLink, db.Options{Name: "cut", MaxConns: 1, StatementTimeout: 30 * time.Second, TransactionPause: 300 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(cut.Close)
	other := dbtest.Open(t, databaseURL)
	took := func() bool {
		alone, err := db.Alone(t.Context(), other, "work", func(pgx.Tx) error { return nil })
		if err != nil {
			t.Fatal(err)
		}
		return alone
	}
	if _, err := cut.Exec(t.Context(), "CREATE TABLE done (by text)"); err != nil {
		t.Fatal(err)
	}
	_, err = db.Alone(t.Context(), cut, "work", func(tx pgx.Tx) error {
		if _, err := tx.Exec(t.Context(), "INSERT INTO done VALUES ('the first')"); err != nil {
			return err
		}
		if took() {
			t.Error("two replicas have the lock")
		}
		link.Cut()
		system := clock.NewSystem()
		ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
		defer cancel()
		for !took() {
			if system.Sleep(ctx, 20*time.Millisecond) != nil {
				t.Fatal("nobody else gets the lock")
			}
		}
		link.Restore()
		return nil
	})
	if err == nil {
		t.Error("the replica believes that its work is stored")
	}
	var count int
	if err := other.QueryRow(t.Context(), "SELECT count(*) FROM done").Scan(&count); err != nil || count != 0 {
		t.Errorf("%d rows of the replica that was cut off, %v", count, err)
	}
	if _, err := cut.Exec(t.Context(), "SELECT 1"); err != nil {
		t.Errorf("the replica does not come back: %v", err)
	}
}
