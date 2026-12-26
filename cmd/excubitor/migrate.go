// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"sync"

	"github.com/sonphfs/excubitorhq/internal/app"
	"github.com/sonphfs/excubitorhq/internal/app/config"
	"github.com/sonphfs/excubitorhq/internal/platform/db"
	"github.com/sonphfs/excubitorhq/internal/platform/queue"
	"github.com/sonphfs/excubitorhq/migrations"
)

// runMigrate creates or upgrades the schema (ADR-0031).
func runMigrate(ctx context.Context, args []string, getenv func(string) string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("excubitor migrate", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.Usage = func() {
		fmt.Fprintf(stderr, "Usage: %s=postgres://... excubitor migrate\n\n"+
			"Creates or upgrades the database schema. It is safe to run again, and two at the\n"+
			"same time wait for each other. It needs a direct connection, not PgBouncer.\n", config.DatabaseURL)
	}
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return exitOK
		}
		return exitUsage
	}
	if flags.NArg() > 0 {
		fmt.Fprintf(stderr, "excubitor migrate: unexpected argument %q\n", flags.Arg(0))
		return exitUsage
	}
	url := getenv(config.DatabaseURL)
	if url == "" {
		fmt.Fprintf(stderr, "excubitor migrate: set the environment variable %s\n", config.DatabaseURL)
		return exitUsage
	}

	if err := migrate(ctx, url, migrations.FS, func(line string) { fmt.Fprintln(stdout, line) }); err != nil {
		fmt.Fprintf(stderr, "excubitor migrate: %v\n", err)
		return exitFailure
	}
	fmt.Fprintln(stdout, "The database schema is up to date.")
	return exitOK
}

// migrate brings the schema up to date with files, and the tables of River.
// It says what it does through report.
func migrate(ctx context.Context, url string, files fs.FS, report func(line string)) error {
	waiting := func() { report("Another process is changing the schema. Waiting for it.") }
	err := db.AloneToMigrate(ctx, url, waiting, func() error {
		applied, err := db.Migrate(ctx, url, files)
		for _, name := range applied {
			report("Applied " + name)
		}
		if err != nil {
			return err
		}

		pool, err := db.Open(ctx, url, db.MigrateOptions)
		if err != nil {
			return err
		}
		defer pool.Close()
		versions, err := queue.Migrate(ctx, pool)
		if err != nil {
			return err
		}
		if versions > 0 {
			report(fmt.Sprintf("Applied %d River migrations", versions))
		}
		// goose finds nothing to do in a schema that is too new.
		if err := db.CheckSchema(ctx, pool, files); err != nil {
			return err
		}
		now, err := db.TimeSource(pool)(ctx)
		if err != nil {
			return fmt.Errorf("read the time of the database: %w", err)
		}
		return db.EnsurePartitions(ctx, pool, now)
	})
	if db.IsLockTimeout(err) {
		return fmt.Errorf("%w. Another session uses a table that has to change. What was applied before stays. Run the command again", err)
	}
	return err
}

// autoMigrate upgrades the schema of an installation with a single process
// when that process starts (ADR-0031).
type autoMigrate struct {
	url    string
	files  fs.FS
	logger *slog.Logger

	mu   sync.Mutex // the roles start together, and one of them does it
	done bool
}

// run migrates once, before any role has a connection. It leaves the schema
// alone if another server is connected.
func (a *autoMigrate) run(ctx context.Context) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.done {
		return nil
	}
	others, err := a.others(ctx)
	if err != nil {
		return err
	}
	if others {
		a.logger.Warn("the schema is not upgraded at start: another server uses the database")
	} else if err := migrate(ctx, a.url, a.files, func(line string) { a.logger.Info("schema", "step", line) }); err != nil {
		return err
	}
	a.done = true
	return nil
}

func (a *autoMigrate) others(ctx context.Context) (bool, error) {
	pool, err := db.Open(ctx, a.url, db.MigrateOptions)
	if err != nil {
		return false, err
	}
	defer pool.Close()
	var names []string
	for _, role := range app.AllRoles() {
		names = append(names, string(role))
	}
	return db.Connected(ctx, pool, names)
}
