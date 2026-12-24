// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"time"

	"github.com/sonphfs/excubitorhq/internal/platform/db"
	"github.com/sonphfs/excubitorhq/internal/platform/queue"
	"github.com/sonphfs/excubitorhq/migrations"
)

// databaseVariable is the only way to pass the URL. It holds a password,
// which a flag would leave in the process list.
const databaseVariable = "EXCUBITOR_DATABASE_URL"

// runMigrate creates or upgrades the schema (ADR-0031).
func runMigrate(ctx context.Context, args []string, getenv func(string) string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("excubitor migrate", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.Usage = func() {
		fmt.Fprintf(stderr, "Usage: %s=postgres://... excubitor migrate\n\n"+
			"Creates or upgrades the database schema. It is safe to run again. Do not run\n"+
			"two at the same time: they do not wait for each other yet.\n", databaseVariable)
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
	url := getenv(databaseVariable)
	if url == "" {
		fmt.Fprintf(stderr, "excubitor migrate: set the environment variable %s\n", databaseVariable)
		return exitUsage
	}

	if err := migrate(ctx, url, stdout); err != nil {
		fmt.Fprintf(stderr, "excubitor migrate: %v\n", err)
		return exitFailure
	}
	fmt.Fprintln(stdout, "The database schema is up to date.")
	return exitOK
}

func migrate(ctx context.Context, url string, stdout io.Writer) error {
	applied, err := db.Migrate(ctx, url, migrations.FS)
	if err != nil {
		return err
	}
	for _, name := range applied {
		fmt.Fprintf(stdout, "Applied %s\n", name)
	}

	pool, err := db.Open(ctx, url, db.Options{Name: "migrate", MaxConns: 2, StatementTimeout: time.Minute})
	if err != nil {
		return err
	}
	defer pool.Close()
	versions, err := queue.Migrate(ctx, pool)
	if err != nil {
		return err
	}
	if versions > 0 {
		fmt.Fprintf(stdout, "Applied %d River migrations\n", versions)
	}

	now, err := db.TimeSource(pool)(ctx)
	if err != nil {
		return fmt.Errorf("read the time of the database: %w", err)
	}
	return db.EnsurePartitions(ctx, pool, now)
}
