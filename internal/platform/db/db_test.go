// SPDX-License-Identifier: Apache-2.0

package db_test

import (
	"io/fs"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/sonphfs/excubitorhq/internal/platform/db"
	"github.com/sonphfs/excubitorhq/internal/platform/db/dbtest"
	"github.com/sonphfs/excubitorhq/internal/platform/queue"
	"github.com/sonphfs/excubitorhq/migrations"
)

var options = db.Options{Name: "test", MaxConns: 2, StatementTimeout: time.Second}

func TestMigrateAnEmptyDatabaseTwice(t *testing.T) {
	t.Parallel()
	url := dbtest.Empty(t)
	files, err := fs.Glob(migrations.FS, "*.sql")
	if err != nil {
		t.Fatal(err)
	}
	for run, want := range []int{len(files), 0} {
		applied, err := db.Migrate(t.Context(), url, migrations.FS)
		if err != nil {
			t.Fatal(err)
		}
		if len(applied) != want {
			t.Errorf("run %d applied %v, want %d files", run+1, applied, want)
		}
	}

	pool := dbtest.Open(t, url)
	first, err := queue.Migrate(t.Context(), pool)
	if err != nil || first == 0 {
		t.Fatalf("River: %d versions, %v; want some", first, err)
	}
	if again, err := queue.Migrate(t.Context(), pool); err != nil || again != 0 {
		t.Errorf("River again: %d versions, %v; want none", again, err)
	}
}

func TestAFailedMigrationChangesNothing(t *testing.T) {
	t.Parallel()
	url := dbtest.Empty(t)
	broken := fstest.MapFS{"00001_broken.sql": {Data: []byte(
		"-- +goose Up\nCREATE TABLE half (id int);\nCREATE TABLE nonsense (id no_such_type);\n")}}
	if _, err := db.Migrate(t.Context(), url, broken); err == nil {
		t.Fatal("a broken migration was accepted")
	}
	var exists bool
	if err := dbtest.Open(t, url).QueryRow(t.Context(), "SELECT to_regclass('half') IS NOT NULL").Scan(&exists); err != nil {
		t.Fatal(err)
	}
	if exists {
		t.Error("the first statement of the broken migration was kept")
	}
}

// Rules T4 and T5 of ADR-0012: only the application sets business times.
func TestMigrationsNeverReadTheClock(t *testing.T) {
	clock := regexp.MustCompile(`(?i)\b(now|clock_timestamp|statement_timestamp|transaction_timestamp|timeofday)\s*\(|\b(current_timestamp|current_date|current_time|localtimestamp|localtime)\b|timestamp without time zone`)
	comment := regexp.MustCompile(`--.*`)
	files, err := fs.Glob(migrations.FS, "*.sql")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range files {
		content, err := fs.ReadFile(migrations.FS, name)
		if err != nil {
			t.Fatal(err)
		}
		for i, line := range strings.Split(string(content), "\n") {
			if found := clock.FindString(comment.ReplaceAllString(line, "")); found != "" {
				t.Errorf("%s:%d reads the database clock: %s", name, i+1, found)
			}
		}
	}
}

// The tenancy rule of ADR-0009.
func TestEveryPrimaryKeyStartsWithTheOrganization(t *testing.T) {
	t.Parallel()
	rows, err := dbtest.Pool(t).Query(t.Context(), `
		SELECT c.relname, coalesce(a.attname, '(no primary key)')
		FROM pg_class c
		LEFT JOIN pg_index i ON i.indrelid = c.oid AND i.indisprimary
		LEFT JOIN pg_attribute a ON a.attrelid = c.oid AND a.attnum = i.indkey[0]
		WHERE c.relkind IN ('r', 'p') AND NOT c.relispartition
		  AND c.relnamespace = 'public'::regnamespace
		  AND c.relname NOT LIKE 'river%'
		  AND c.relname NOT IN ('goose_db_version', 'organization')
		ORDER BY 1`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	tables := 0
	for rows.Next() {
		var table, column string
		if err := rows.Scan(&table, &column); err != nil {
			t.Fatal(err)
		}
		tables++
		if column != "organization_id" {
			t.Errorf("the primary key of %s starts with %s, want organization_id", table, column)
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if tables == 0 {
		t.Error("no table found")
	}
}

func TestEnsurePartitionsCoversTodayAndSevenDays(t *testing.T) {
	t.Parallel()
	pool := dbtest.Pool(t)
	// 23:30 in New York is already the next day in UTC.
	newYork := time.FixedZone("EST", -5*60*60)
	now := time.Date(2027, 2, 27, 23, 30, 0, 0, newYork)
	for range 2 {
		if err := db.EnsurePartitions(t.Context(), pool, now); err != nil {
			t.Fatal(err)
		}
	}
	var names string
	if err := pool.QueryRow(t.Context(), `SELECT string_agg(inhrelid::regclass::text, ' ' ORDER BY inhrelid::regclass::text)
		FROM pg_inherits WHERE inhparent = 'alert_event'::regclass`).Scan(&names); err != nil {
		t.Fatal(err)
	}
	want := "alert_event_p20270228 alert_event_p20270301 alert_event_p20270302 alert_event_p20270303 " +
		"alert_event_p20270304 alert_event_p20270305 alert_event_p20270306 alert_event_p20270307"
	if names != want {
		t.Errorf("partitions:\n%s\nwant:\n%s", names, want)
	}

	insert := `INSERT INTO alert_event (organization_id, integration_id, received_at, payload_size, payload_hash, raw_payload)
		VALUES (gen_random_uuid(), gen_random_uuid(), $1, 2, sha256('{}'), '{}')`
	last := time.Date(2027, 3, 7, 23, 59, 59, 0, time.UTC)
	if _, err := pool.Exec(t.Context(), insert, last); err != nil {
		t.Errorf("the last second of the last day: %v", err)
	}
	if _, err := pool.Exec(t.Context(), insert, last.Add(time.Second)); err == nil {
		t.Error("an event of a day without a partition was accepted")
	}
}

func TestOpenAppliesTheStatementTimeout(t *testing.T) {
	t.Parallel()
	pool, err := db.Open(t.Context(), dbtest.Empty(t), db.Options{Name: "api", MaxConns: 1, StatementTimeout: 50 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if _, err := pool.Exec(t.Context(), "SELECT pg_sleep(10)"); err == nil || !strings.Contains(err.Error(), "statement timeout") {
		t.Errorf("error = %v, want a statement timeout", err)
	}
	var name string
	if err := pool.QueryRow(t.Context(), "SHOW application_name").Scan(&name); err != nil || name != "excubitor-api" {
		t.Errorf("application_name = %q, %v", name, err)
	}
	if now, err := db.TimeSource(pool)(t.Context()); err != nil || now.Year() < 2026 {
		t.Errorf("time of the database = %v, %v", now, err)
	}
}

func TestErrorsDoNotShowThePassword(t *testing.T) {
	for _, url := range []string{
		"postgres://user:hunter2@localhost:notaport/x",
		"postgres://user:hunter2@127.0.0.1:1/x?connect_timeout=1",
		"host=127.0.0.1 port=1 user=user password=hunter2 sslmode=wrong",
	} {
		_, openErr := db.Open(t.Context(), url, options)
		_, migrateErr := db.Migrate(t.Context(), url, migrations.FS)
		for _, err := range []error{openErr, migrateErr} {
			if err == nil {
				t.Fatal("a wrong URL was accepted")
			}
			if strings.Contains(err.Error(), "hunter2") {
				t.Errorf("the error shows the password: %v", err)
			}
		}
	}
}
