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
	"github.com/sonphfs/excubitorhq/internal/platform/obs"
	"github.com/sonphfs/excubitorhq/migrations"
)

// loopback lets the tests of this package reach the fakes on their machine.
// Nothing else sets it.
var loopback = false

func loadConfig(getenv func(string) string, roles []app.Role) (config.Config, error) {
	c, err := config.Load(getenv, roles)
	c.Outbound.Loopback = loopback
	return c, err
}

// runServe runs the chosen roles until the process is told to stop.
func runServe(ctx context.Context, args []string, getenv func(string) string, stdout, stderr io.Writer) int {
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

	settings, err := loadConfig(getenv, names)
	if err != nil {
		fmt.Fprintf(stderr, "excubitor serve: %v\n", err)
		return exitUsage
	}

	logger := obs.NewLogger(stderr, settings.LogLevel, settings.LogText)
	// Always there and always JSON, whatever is set for the log.
	audit := obs.NewLogger(stdout, slog.LevelInfo, false)
	mainLog := logger.With("role", "main", "component", "main")
	mainLog.Info("server starting", "roles", app.JoinRoles(names))
	mainLog.Warn("this version has no schedules and no escalation")

	health, metrics := app.NewHealth(names), obs.NewMetrics()
	stopInternal, err := startInternal(ctx, settings.InternalAddress, health, metrics, mainLog)
	if err != nil {
		mainLog.Error("internal listener not started", "error", err.Error())
		return exitFailure
	}

	upgrade := &autoMigrate{url: settings.DatabaseURL, files: migrations.FS, logger: mainLog}
	roles := map[app.Role]app.RunFunc{mainRole: watchDatabase(settings, metrics, logger.With("role", string(mainRole)))}
	for _, name := range names {
		roles[name] = role(name, settings, upgrade, health.Role(name), metrics, logger.With("role", string(name)), audit)
	}
	err = app.Supervisor{Clock: clock.NewSystem(), Logger: logger.With("component", "supervisor"), Drain: app.DrainLimit}.Run(ctx, roles)
	if errors.Is(err, app.ErrDrain) {
		mainLog.Error("server stopped too early", "error", err.Error())
		return exitFailure // without a wait for anything else
	}
	stopInternal() // last, so that /readyz answers while the roles finish
	if err != nil {
		mainLog.Error("server cannot run", "error", err.Error())
		return exitFailure
	}
	mainLog.Info("server stopped")
	return exitOK
}
