// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"

	"github.com/sonphfs/excubitorhq/internal/app"
	"github.com/sonphfs/excubitorhq/internal/clock"
	"github.com/sonphfs/excubitorhq/internal/version"
)

// runServe runs the chosen roles until the process is told to stop.
func runServe(ctx context.Context, args []string, stderr io.Writer) int {
	flags := flag.NewFlagSet("excubitor serve", flag.ContinueOnError)
	flags.SetOutput(stderr)
	list := flags.String("roles", app.JoinRoles(app.AllRoles()), "comma-separated `roles` to run in this process")
	flags.Usage = func() {
		fmt.Fprint(stderr, "Usage: excubitor serve [flags]\n\n"+
			"Runs the server until it receives SIGINT or SIGTERM. The roles exist but do no\n"+
			"work yet: this version cannot receive alerts or send notifications.\n\n"+
			"Flags:\n")
		flags.PrintDefaults()
	}
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return exitOK
		}
		return exitUsage
	}
	if flags.NArg() > 0 {
		fmt.Fprintf(stderr, "excubitor serve: unexpected argument %q\n", flags.Arg(0))
		return exitUsage
	}
	names, err := app.ParseRoles(*list)
	if err != nil {
		fmt.Fprintf(stderr, "excubitor serve: -roles: %v\n", err)
		return exitUsage
	}

	logger := slog.New(slog.NewJSONHandler(stderr, nil))
	mainLog := logger.With("role", "main")
	mainLog.Info("server starting", "version", version.Version, "roles", app.JoinRoles(names))
	mainLog.Warn("this version has no paging features")

	roles := make(map[app.Role]app.RunFunc, len(names))
	for _, name := range names {
		roles[name] = idle
	}
	app.Supervisor{Clock: clock.NewSystem(), Logger: logger}.Run(ctx, roles)
	mainLog.Info("server stopped")
	return exitOK
}

// idle stands in for a role that has no work yet. The first real ones
// arrive with backlog task EXC-113.
func idle(ctx context.Context) error {
	<-ctx.Done()
	return ctx.Err()
}

// runMigrate will apply the database migrations (ADR-0031). It fails instead
// of doing nothing, so that a deployment does not go on without a schema.
func runMigrate(stderr io.Writer) int {
	fmt.Fprintln(stderr, "excubitor migrate: this version has no database migrations yet")
	return exitFailure
}
