// SPDX-License-Identifier: Apache-2.0

package db

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/sonphfs/excubitorhq/internal/clock"
)

// lockTimeout makes a schema change that cannot get its lock fail, instead
// of holding up every query that comes after it (ADR-0031). It is shorter than
// the statement timeout of ingest: an alert that waits meanwhile is accepted.
const lockTimeout = 2 * time.Second

// waitForLock is how often AloneToMigrate asks for the lock.
const waitForLock = time.Second

// MigrateOptions suit a pool that changes the schema: a change may take long,
// but not wait long.
var MigrateOptions = Options{Name: "migrate", MaxConns: 2, LockTimeout: lockTimeout}

// AloneToMigrate runs do while no other process of the installation is in
// AloneToMigrate. It waits for its turn, and calls waiting once if it has to.
// The lock belongs to a connection, so it does not work through PgBouncer in
// transaction mode, and it ends when the process dies.
func AloneToMigrate(ctx context.Context, url string, waiting func(), do func() error) error {
	config, err := pgx.ParseConfig(url)
	if err != nil {
		return fmt.Errorf("database URL: %w", err)
	}
	config.RuntimeParams["application_name"] = "excubitor-migrate"
	conn, err := pgx.ConnectConfig(ctx, config)
	if err != nil {
		return fmt.Errorf("connect to the database: %w", err)
	}
	defer func() { _ = conn.Close(context.WithoutCancel(ctx)) }() // gives the lock back
	for told := false; ; told = true {
		// Not pg_advisory_lock: a statement that waits holds up CREATE INDEX
		// CONCURRENTLY, which would hold up the statement in turn.
		var alone bool
		if err := conn.QueryRow(ctx, "SELECT pg_try_advisory_lock(hashtext('excubitor migrate'))").Scan(&alone); err != nil {
			return fmt.Errorf("lock the schema: %w", err)
		}
		if alone {
			return do()
		}
		if !told {
			waiting()
		}
		if err := clock.NewSystem().Sleep(ctx, waitForLock); err != nil {
			return err
		}
	}
}

// IsLockTimeout returns whether a statement gave up waiting for a lock.
func IsLockTimeout(err error) bool {
	e, ok := errors.AsType[*pgconn.PgError](err)
	return ok && e.Code == "55P03" // lock_not_available
}

// Migrate applies the goose files that the database does not have yet and
// returns their names, also those before one that failed.
func Migrate(ctx context.Context, url string, files fs.FS) (applied []string, err error) {
	config, err := pgx.ParseConfig(url)
	if err != nil {
		return nil, fmt.Errorf("database URL: %w", err)
	}
	config.RuntimeParams["application_name"] = "excubitor-migrate"
	config.RuntimeParams["lock_timeout"] = milliseconds(lockTimeout)
	conn := stdlib.OpenDB(*config)
	defer func() { err = errors.Join(err, conn.Close()) }()

	provider, err := goose.NewProvider(goose.DialectPostgres, conn, files)
	if err != nil {
		return nil, fmt.Errorf("read the migrations: %w", err)
	}
	results, err := provider.Up(ctx)
	if partial, ok := errors.AsType[*goose.PartialError](err); ok {
		results = partial.Applied
	}
	for _, r := range results {
		applied = append(applied, r.Source.Path)
	}
	if err != nil {
		return applied, fmt.Errorf("apply the migrations: %w", err)
	}
	return applied, nil
}
