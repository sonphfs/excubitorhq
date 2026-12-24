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
	"github.com/sonphfs/excubitorhq/internal/app/config"
	"github.com/sonphfs/excubitorhq/internal/clock"
	"github.com/sonphfs/excubitorhq/internal/version"
)

// runServe runs the chosen roles until the process is told to stop.
func runServe(ctx context.Context, args []string, getenv func(string) string, stderr io.Writer) int {
	flags := flag.NewFlagSet("excubitor serve", flag.ContinueOnError)
	flags.SetOutput(stderr)
	list := flags.String("roles", app.JoinRoles(app.AllRoles()), "comma-separated `roles` to run in this process")
	flags.Usage = func() {
		fmt.Fprint(stderr, "Usage: excubitor serve [flags]\n\n"+
			"Runs the server until it receives SIGINT or SIGTERM. This version sends every\n"+
			"alert to one Telegram chat. It has no schedules and no escalation yet: do not\n"+
			"rely on it to wake anyone. Run \"excubitor migrate\" first.\n\n"+
			"Flags:\n")
		flags.PrintDefaults()
		fmt.Fprint(stderr, "\nEnvironment variables:\n"+config.Help)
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

	settings, err := config.Load(getenv, names)
	if err != nil {
		fmt.Fprintf(stderr, "excubitor serve: %v\n", err)
		return exitUsage
	}

	logger := slog.New(slog.NewJSONHandler(stderr, nil))
	mainLog := logger.With("role", "main")
	mainLog.Info("server starting", "version", version.Version, "roles", app.JoinRoles(names))
	mainLog.Warn("this version has no schedules and no escalation")

	roles := make(map[app.Role]app.RunFunc, len(names))
	for _, name := range names {
		roles[name] = role(name, settings, logger.With("role", string(name)))
	}
	app.Supervisor{Clock: clock.NewSystem(), Logger: logger}.Run(ctx, roles)
	mainLog.Info("server stopped")
	return exitOK
}
