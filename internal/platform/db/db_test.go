// SPDX-License-Identifier: Apache-2.0

package db_test

import (
	"context"
	"errors"
	"io/fs"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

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

// The way to add an index in docs/migration-policy.md.
func TestAnIndexIsBuiltConcurrently(t *testing.T) {
	t.Parallel()
	url := dbtest.Empty(t)
	files := fstest.MapFS{
		"00001_table.sql": {Data: []byte("-- +goose Up\nCREATE TABLE big (id int);\nINSERT INTO big VALUES (1), (1);\n")},
		"00002_index.sql": {Data: []byte("-- +goose NO TRANSACTION\n-- +goose Up\nDROP INDEX CONCURRENTLY IF EXISTS big_key;\nCREATE UNIQUE INDEX CONCURRENTLY big_key ON big (id);\n")},
	}
	if _, err := db.Migrate(t.Context(), url, files); err == nil {
		t.Fatal("a unique index was built although a value is there twice")
	}
	// The first try has left an invalid index.
	pool := dbtest.Open(t, url)
	if _, err := pool.Exec(t.Context(), "DELETE FROM big"); err != nil {
		t.Fatal(err)
	}
	if applied, err := db.Migrate(t.Context(), url, files); err != nil || len(applied) != 1 {
		t.Fatalf("applied %v, %v; want the second file", applied, err)
	}
	var valid bool
	if err := pool.QueryRow(t.Context(), "SELECT indisvalid FROM pg_index WHERE indexrelid = 'big_key'::regclass").Scan(&valid); err != nil || !valid {
		t.Errorf("valid %v, %v", valid, err)
	}
}

// Rule T5 of ADR-0012. That no statement reads the clock (T3 and T4) is
// checked by tools/check/sqlclock.py.
func TestEveryInstantHasATimeZone(t *testing.T) {
	t.Parallel()
	var columns string
	if err := dbtest.Pool(t).QueryRow(t.Context(), `
		SELECT coalesce(string_agg(table_name || '.' || column_name, ', '), '')
		FROM information_schema.columns
		WHERE table_schema = 'public' AND data_type = 'timestamp without time zone'
		  AND table_name NOT LIKE 'river%' AND table_name <> 'goose_db_version'`).Scan(&columns); err != nil {
		t.Fatal(err)
	}
	if columns != "" {
		t.Errorf("columns without a time zone: %s", columns)
	}
}

// tenancyProblems lists what breaks the schema rules of ADR-0009: S1 (the
// column exists and is not null), S2 (every key starts with it) and S4 (a
// foreign key between two tables keeps it on both sides). An open point of
// the ADR leaves out the direct reference of S1.
const tenancyProblems = `
	WITH domain AS (
		SELECT c.oid, c.relname FROM pg_class c
		WHERE c.relkind IN ('r', 'p') AND NOT c.relispartition AND c.relnamespace = 'public'::regnamespace
		  AND c.relname NOT LIKE 'river%' AND c.relname NOT IN ('goose_db_version', 'organization')
	), org AS (
		SELECT d.oid, a.attnum FROM domain d
		JOIN pg_attribute a ON a.attrelid = d.oid AND a.attname = 'organization_id' AND a.attnotnull
	)
	SELECT 'S1 ' || d.relname FROM domain d WHERE d.oid NOT IN (SELECT oid FROM org)
	UNION ALL
	SELECT 'S1 ' || d.relname || ' has no primary key' FROM domain d
	WHERE NOT EXISTS (SELECT FROM pg_index i WHERE i.indrelid = d.oid AND i.indisprimary)
	UNION ALL
	SELECT 'S2 ' || i.indexrelid::regclass::text FROM pg_index i JOIN org ON org.oid = i.indrelid
	WHERE i.indisunique AND i.indkey[0] <> org.attnum
	UNION ALL
	SELECT 'S4 ' || f.conname FROM pg_constraint f
	JOIN org child ON child.oid = f.conrelid JOIN org parent ON parent.oid = f.confrelid
	WHERE f.contype = 'f' AND NOT EXISTS (
		SELECT FROM unnest(f.conkey, f.confkey) AS pair (c, p) WHERE pair.c = child.attnum AND pair.p = parent.attnum)
	ORDER BY 1`

func problemsOf(t *testing.T, pool *pgxpool.Pool) []string {
	t.Helper()
	rows, err := pool.Query(t.Context(), tenancyProblems)
	if err != nil {
		t.Fatal(err)
	}
	found, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	return found
}

func TestTheSchemaKeepsOrganizationsApart(t *testing.T) {
	t.Parallel()
	pool := dbtest.Pool(t)
	if found := problemsOf(t, pool); len(found) > 0 {
		t.Errorf("the schema breaks ADR-0009: %v", found)
	}

	// Samples that must be found, so that the check cannot stop working
	// without notice.
	if _, err := pool.Exec(t.Context(), `
		CREATE TABLE bad_column (id uuid PRIMARY KEY);
		CREATE TABLE bad_null (organization_id uuid, id uuid PRIMARY KEY);
		CREATE TABLE bad_key (organization_id uuid NOT NULL, id uuid, PRIMARY KEY (id, organization_id));
		CREATE TABLE bad_unique (organization_id uuid NOT NULL, id uuid, name text, PRIMARY KEY (organization_id, id));
		CREATE UNIQUE INDEX bad_unique_name ON bad_unique (name) WHERE name <> '';
		CREATE TABLE bad_reference (organization_id uuid NOT NULL, id uuid, other uuid,
			PRIMARY KEY (organization_id, id),
			CONSTRAINT bad_reference_fk FOREIGN KEY (other, id) REFERENCES bad_unique (organization_id, id));
		CREATE TABLE bad_heap (organization_id uuid NOT NULL)`); err != nil {
		t.Fatal(err)
	}
	want := []string{"S1 bad_column", "S1 bad_heap has no primary key", "S1 bad_null", "S2 bad_key_pkey", "S2 bad_unique_name", "S4 bad_reference_fk"}
	if found := problemsOf(t, pool); !slices.Equal(found, want) {
		t.Errorf("found %q, want %q", found, want)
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

func TestOpenReportsTheWaitForAConnection(t *testing.T) {
	t.Parallel()
	waits := make(chan time.Duration, 100)
	pool, err := db.Open(t.Context(), dbtest.Empty(t), db.Options{
		Name: "api", MaxConns: 1, StatementTimeout: time.Second, Acquired: func(waited time.Duration) { waits <- waited },
	})
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	held, err := pool.Acquire(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for len(waits) > 0 {
		<-waits
	}
	const patience = 50 * time.Millisecond
	ctx, cancel := context.WithTimeout(t.Context(), patience)
	defer cancel()
	if _, err := pool.Exec(ctx, "SELECT 1"); err == nil {
		t.Fatal("the pool has more than one connection")
	}
	held.Release()
	if len(waits) != 1 {
		t.Fatalf("%d waits reported, want that of the caller that got no connection", len(waits))
	}
	if waited := <-waits; waited < patience/2 || waited > 10*time.Second {
		t.Errorf("waited %v, want about %v", waited, patience)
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

// EXC-361: PostgreSQL gives up a replica that is gone, and with it its locks.
func TestPostgreSQLNoticesThatAReplicaIsGone(t *testing.T) {
	t.Parallel()
	o := options
	o.TransactionPause = 5 * time.Second
	pool, err := db.Open(t.Context(), dbtest.New(t), o)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	for name, want := range map[string]string{
		"tcp_keepalives_idle": "5", "tcp_keepalives_interval": "2", "tcp_keepalives_count": "2", "tcp_user_timeout": "10000",
		"idle_in_transaction_session_timeout": "5s",
	} {
		var got string
		if err := pool.QueryRow(t.Context(), "SELECT current_setting($1)", name).Scan(&got); err != nil || got != want {
			t.Errorf("%s is %q, want %q (%v)", name, got, want, err)
		}
	}
}

// A proxy that stays while PostgreSQL behind it is gone confirms all data, so
// neither side of the connection notices anything.
func TestAStatementWithoutAnAnswerEnds(t *testing.T) {
	t.Parallel()
	link, url := dbtest.NewLink(t, dbtest.Empty(t))
	pool, err := db.Open(t.Context(), url, db.Options{Name: "test", MaxConns: 1, StatementTimeout: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	link.Cut()
	if _, err := pool.Exec(t.Context(), "SELECT 1"); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("error = %v, want the end of the time", err)
	}
	link.Restore()
	if _, err := pool.Exec(t.Context(), "SELECT 1"); err != nil {
		t.Errorf("afterwards: %v", err)
	}
}
