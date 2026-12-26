// SPDX-License-Identifier: Apache-2.0

// Package dbtest gives each test its own PostgreSQL database. The schema is
// migrated once into a template, and every test gets a copy of it, so tests
// run in parallel and in any order (backlog task EXC-117). A test that leaves
// a secret in its database fails.
package dbtest

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/sonphfs/excubitorhq/internal/platform/db"
	"github.com/sonphfs/excubitorhq/internal/platform/queue"
	"github.com/sonphfs/excubitorhq/migrations"
)

// Variable names the PostgreSQL server for tests, for example
// postgres://postgres:postgres@localhost:5432/postgres. The user must be
// allowed to create databases. Without it, database tests are skipped.
const Variable = "EXCUBITOR_TEST_DATABASE_URL"

// PgBouncerVariable names a PgBouncer in transaction mode in front of the
// same server. It must accept any database name. Without it, the tests that
// need it are skipped.
const PgBouncerVariable = "EXCUBITOR_TEST_PGBOUNCER_URL"

// AllThroughPgBouncer tells whether the suites with several replicas run
// through PgBouncer instead of directly. The nightly workflow reliability.yml
// runs them both ways.
func AllThroughPgBouncer() bool { return os.Getenv("EXCUBITOR_TEST_ALL_THROUGH_PGBOUNCER") != "" }

// ThroughPgBouncer returns the URL of a database of New for a connection
// through PgBouncer.
func ThroughPgBouncer(t testing.TB, databaseURL string) string {
	t.Helper()
	value := os.Getenv(PgBouncerVariable)
	if value == "" {
		t.Skipf("set %s to run the tests with PgBouncer", PgBouncerVariable)
	}
	pooler, err := url.Parse(value)
	if err != nil {
		t.Fatalf("%s is not a URL", PgBouncerVariable)
	}
	database, err := url.Parse(databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	pooler.Path = database.Path
	return pooler.String()
}

// templateLock keeps two test binaries from building the template together.
const templateLock = 7_391_024

// Empty creates a database without any table and returns its URL. The
// database is dropped at the end of the test.
func Empty(t testing.TB) string {
	t.Helper()
	return create(t, "template0")
}

// New creates a database with the current schema and returns its URL.
func New(t testing.TB) string {
	t.Helper()
	return create(t, template(t))
}

// Pool creates a database with the current schema and a pool on it.
func Pool(t testing.TB) *pgxpool.Pool {
	t.Helper()
	return Open(t, New(t))
}

// Open returns a pool that is closed at the end of the test.
func Open(t testing.TB, databaseURL string) *pgxpool.Pool {
	t.Helper()
	pool, err := db.Open(t.Context(), databaseURL, db.Options{Name: "test", MaxConns: 4, StatementTimeout: 30 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

// Dump returns every row of every table, to compare the database before and
// after something.
func Dump(t testing.TB, pool *pgxpool.Pool) (text string) {
	t.Helper()
	err := pool.QueryRow(t.Context(), `SELECT string_agg(table_name || query_to_xml(format('SELECT * FROM %I AS t ORDER BY t::text', table_name), true, false, '')::text, E'\n' ORDER BY table_name)
		FROM information_schema.tables WHERE table_schema = 'public' AND table_type = 'BASE TABLE'`).Scan(&text)
	if err != nil {
		t.Fatal(err)
	}
	return text
}

func create(t testing.TB, from string) string {
	t.Helper()
	name := "excubitor_test_" + strings.ToLower(rand.Text())
	admin(t, func(ctx context.Context, conn *pgx.Conn) error {
		_, err := conn.Exec(ctx, fmt.Sprintf("CREATE DATABASE %s TEMPLATE %s", quote(name), quote(from)))
		return err
	})
	t.Cleanup(func() {
		if !t.Failed() {
			checkStored(t, databaseURL(t, name))
		}
		admin(t, func(ctx context.Context, conn *pgx.Conn) error {
			_, err := conn.Exec(ctx, fmt.Sprintf("DROP DATABASE %s WITH (FORCE)", quote(name)))
			return err
		})
	})
	return databaseURL(t, name)
}

// template returns the name of the migrated template and builds it if this
// server does not have it yet. The name contains a hash of the migrations,
// so a changed file leads to a new template.
func template(t testing.TB) string {
	t.Helper()
	name := "excubitor_template_" + schemaHash(t)
	admin(t, func(ctx context.Context, conn *pgx.Conn) error {
		if _, err := conn.Exec(ctx, "SELECT pg_advisory_lock($1)", templateLock); err != nil {
			return err
		}
		var exists bool
		err := conn.QueryRow(ctx, "SELECT EXISTS (SELECT FROM pg_database WHERE datname = $1)", name).Scan(&exists)
		if err != nil || exists {
			return err
		}
		// Built under another name first: a build that fails halfway must
		// not leave a broken template behind.
		draft := name + "_draft"
		if _, err := conn.Exec(ctx, "DROP DATABASE IF EXISTS "+quote(draft)+" WITH (FORCE)"); err != nil {
			return err
		}
		if _, err := conn.Exec(ctx, "CREATE DATABASE "+quote(draft)+" TEMPLATE template0"); err != nil {
			return err
		}
		if err := migrate(ctx, databaseURL(t, draft)); err != nil {
			return err
		}
		_, err = conn.Exec(ctx, "ALTER DATABASE "+quote(draft)+" RENAME TO "+quote(name))
		return err
	})
	return name
}

func migrate(ctx context.Context, databaseURL string) error {
	if _, err := db.Migrate(ctx, databaseURL, migrations.FS); err != nil {
		return err
	}
	pool, err := db.Open(ctx, databaseURL, db.Options{Name: "test-migrate", MaxConns: 2, StatementTimeout: 30 * time.Second})
	if err != nil {
		return err
	}
	defer pool.Close()
	_, err = queue.Migrate(ctx, pool)
	return err
}

func schemaHash(t testing.TB) string {
	t.Helper()
	hash := sha256.New()
	hash.Write([]byte("river v0.51.3\n")) // change it together with go.mod
	names, err := fs.Glob(migrations.FS, "*.sql")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range names {
		content, err := fs.ReadFile(migrations.FS, name)
		if err != nil {
			t.Fatal(err)
		}
		fmt.Fprintf(hash, "%s %d\n", name, len(content))
		hash.Write(content)
	}
	return hex.EncodeToString(hash.Sum(nil))[:16]
}

// admin runs do on a connection to the server named by Variable. It has its
// own deadline, because the context of a test has ended when cleanup runs.
func admin(t testing.TB, do func(context.Context, *pgx.Conn) error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	conn, err := pgx.Connect(ctx, serverURL(t))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close(ctx) }()
	if err := do(ctx, conn); err != nil {
		t.Fatal(err)
	}
}

func serverURL(t testing.TB) string {
	t.Helper()
	value := os.Getenv(Variable)
	if value == "" {
		t.Skipf("set %s to run the database tests", Variable)
	}
	return value
}

func databaseURL(t testing.TB, name string) string {
	t.Helper()
	u, err := url.Parse(serverURL(t))
	if err != nil {
		t.Fatalf("%s is not a URL", Variable)
	}
	u.Path = "/" + name
	return u.String()
}

func quote(name string) string { return pgx.Identifier{name}.Sanitize() }
