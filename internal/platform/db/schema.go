// SPDX-License-Identifier: Apache-2.0

package db

import (
	"context"
	"errors"
	"fmt"
	"io/fs"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pressly/goose/v3"

	"github.com/sonphfs/excubitorhq/internal/platform/queue"
)

var (
	// ErrSchemaOld means that the schema lacks a change that the program needs.
	ErrSchemaOld = errors.New("the database schema is too old for this program")
	// ErrSchemaNew means that the schema has a change that the program cannot
	// work with. A schema that is only newer is fine (expand and contract,
	// ADR-0031), or no upgrade could happen while a server runs.
	ErrSchemaNew = errors.New("the database schema is too new for this program")
)

// CheckSchema returns ErrSchemaOld or ErrSchemaNew if a program that was built
// with these migration files cannot work with the schema.
func CheckSchema(ctx context.Context, pool *pgxpool.Pool, files fs.FS) error {
	names, err := fs.Glob(files, "*.sql")
	if err != nil {
		return err
	}
	var own, version, oldest int64
	for _, name := range names {
		number, err := goose.NumericComponent(name)
		if err != nil {
			return fmt.Errorf("the migration %s: %w", name, err)
		}
		own = max(own, number)
	}

	var exists bool
	if err := pool.QueryRow(ctx, "SELECT to_regclass('goose_db_version') IS NOT NULL").Scan(&exists); err != nil {
		return fmt.Errorf("read the version of the schema: %w", err)
	}
	if exists {
		if err := pool.QueryRow(ctx, "SELECT coalesce(max(version_id), 0) FROM goose_db_version WHERE is_applied").Scan(&version); err != nil {
			return fmt.Errorf("read the version of the schema: %w", err)
		}
	}
	if version < own {
		return fmt.Errorf("%w: it has the version %d, and the program needs %d", ErrSchemaOld, version, own)
	}
	if migrated, err := queue.Migrated(ctx, pool); err != nil {
		return err
	} else if !migrated {
		return fmt.Errorf("%w: the tables of River lack a change", ErrSchemaOld)
	}
	if err := pool.QueryRow(ctx, "SELECT schema_oldest_version()").Scan(&oldest); err != nil {
		return fmt.Errorf("read the oldest version that the schema supports: %w", err)
	}
	if own < oldest {
		return fmt.Errorf("%w: it has the version %d, which needs a program for the version %d or later, and this one is for %d", ErrSchemaNew, version, oldest, own)
	}
	return nil
}

// Connected returns whether a pool with one of the names is connected to the
// database, from any process.
func Connected(ctx context.Context, pool *pgxpool.Pool, names []string) (bool, error) {
	var connected bool
	err := pool.QueryRow(ctx, `SELECT EXISTS (SELECT FROM pg_stat_activity
		WHERE datname = current_database() AND application_name IN (SELECT 'excubitor-' || name FROM unnest($1::text[]) AS name))`, names).Scan(&connected)
	if err != nil {
		return false, fmt.Errorf("look for other servers: %w", err)
	}
	return connected, nil
}
