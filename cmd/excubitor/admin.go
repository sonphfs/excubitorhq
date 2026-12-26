// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"time"

	"github.com/sonphfs/excubitorhq/internal/app/config"
	"github.com/sonphfs/excubitorhq/internal/auth"
	"github.com/sonphfs/excubitorhq/internal/platform/db"
	"github.com/sonphfs/excubitorhq/internal/schedule"
	"github.com/sonphfs/excubitorhq/internal/store"
)

const adminUsage = `Usage:
  excubitor admin create -email <address> -name <name> [-time-zone <zone>]
  excubitor admin reset-password -email <address>

create adds an admin, and reset-password gives any user a new password and
ends their sessions. Both make up a password and print it once. Whoever can
run them has the address of the database, so they ask for no sign-in.

`

// runAdmin manages accounts without the API. This is how the first admin
// comes to be: there is no default password (ADR-0030).
func runAdmin(ctx context.Context, args []string, getenv func(string) string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("excubitor admin", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.Usage = func() {
		fmt.Fprint(stderr, adminUsage)
		flags.PrintDefaults()
	}
	if len(args) == 0 {
		flags.Usage()
		return exitUsage
	}
	email := flags.String("email", "", "email `address` to sign in with")
	command := args[0]
	var u store.User
	switch command {
	case "create":
		flags.StringVar(&u.Name, "name", "", "`name` that other people see")
		flags.StringVar(&u.TimeZone, "time-zone", "UTC", "time `zone`, for example Europe/Berlin")
	case "reset-password":
	case "help", "--help", "-h":
		flags.Usage()
		return exitOK
	default:
		fmt.Fprintf(stderr, "excubitor admin: unknown command %q\n\n", command)
		flags.Usage()
		return exitUsage
	}
	if err := flags.Parse(args[1:]); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return exitOK
		}
		return exitUsage
	}
	wrong := func(format string, values ...any) int {
		fmt.Fprintf(stderr, "excubitor admin "+command+": "+format+"\n", values...)
		return exitUsage
	}
	if flags.NArg() > 0 {
		return wrong("unexpected argument %q", flags.Arg(0))
	}
	var err error
	if u.Email, err = auth.NormalizeEmail(*email); err != nil {
		return wrong("-email %v", err)
	}
	if command == "create" {
		if n := len([]rune(u.Name)); n < 1 || n > 80 {
			return wrong("-name must have 1 to 80 characters")
		}
		if _, err := schedule.Zone(u.TimeZone); err != nil {
			return wrong("-time-zone must be the name of a time zone such as Europe/Berlin, or UTC")
		}
	}
	url := getenv(config.DatabaseURL)
	if url == "" {
		return wrong("set the environment variable %s", config.DatabaseURL)
	}

	password, err := setPassword(ctx, url, command == "create", u)
	switch {
	case errors.Is(err, store.ErrTaken):
		err = fmt.Errorf("the user %s exists already", u.Email)
	case errors.Is(err, store.ErrNotFound):
		err = fmt.Errorf("the user %s does not exist", u.Email)
	}
	if err != nil {
		fmt.Fprintf(stderr, "excubitor admin %s: %v\n", command, err)
		return exitFailure
	}
	fmt.Fprintf(stdout, "Password of %s: %s\nIt is not shown again.\n", u.Email, password)
	return exitOK
}

func setPassword(ctx context.Context, url string, create bool, u store.User) (string, error) {
	pool, err := db.Open(ctx, url, db.Options{Name: "admin", MaxConns: 1, StatementTimeout: 10 * time.Second})
	if err != nil {
		return "", err
	}
	defer pool.Close()
	now, err := db.TimeSource(pool)(ctx)
	if err != nil {
		return "", fmt.Errorf("read the time of the database: %w", err)
	}
	password := auth.NewPassword()
	hash, err := auth.HashPassword(ctx, password)
	if err != nil {
		return "", err
	}
	s, organization := store.New(pool), store.Default.OrganizationID
	if create {
		_, err = s.CreateAdmin(ctx, organization, u, hash, now)
		return password, err
	}
	id, _, err := s.Password(ctx, organization, u.Email)
	if err != nil {
		return "", err
	}
	if id == "" {
		return "", store.ErrNotFound
	}
	return password, s.ResetPassword(ctx, organization, id, hash, now)
}
