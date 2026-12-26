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
	"github.com/sonphfs/excubitorhq/internal/platform/db"
	"github.com/sonphfs/excubitorhq/internal/platform/secret"
	"github.com/sonphfs/excubitorhq/internal/store"
)

const keysUsage = `Usage:
  excubitor keys new
  excubitor keys rotate

new prints a random master key for ` + config.MasterKey + `.

rotate changes the master key of an installation. Set ` + config.MasterKey + `
to the new key and ` + config.OtherMasterKeys + ` to the old one, for
every server and for this command. Then the database needs the old key no more.
It is safe to run again. docs/running.md has the steps for several servers.
`

// runKeys handles the master key that encrypts secrets (ADR-0020).
func runKeys(ctx context.Context, args []string, getenv func(string) string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("excubitor keys", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.Usage = func() { fmt.Fprint(stderr, keysUsage) }
	if len(args) == 0 {
		flags.Usage()
		return exitUsage
	}
	command := args[0]
	switch command {
	case "new", "rotate":
	case "help", "--help", "-h":
		flags.Usage()
		return exitOK
	default:
		fmt.Fprintf(stderr, "excubitor keys: unknown command %q\n\n", command)
		flags.Usage()
		return exitUsage
	}
	if err := flags.Parse(args[1:]); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return exitOK
		}
		return exitUsage
	}
	if flags.NArg() > 0 {
		fmt.Fprintf(stderr, "excubitor keys %s: unexpected argument %q\n", command, flags.Arg(0))
		return exitUsage
	}
	if command == "new" {
		fmt.Fprintln(stdout, secret.NewKey())
		return exitOK
	}

	url := getenv(config.DatabaseURL)
	if url == "" {
		fmt.Fprintf(stderr, "excubitor keys rotate: set the environment variable %s\n", config.DatabaseURL)
		return exitUsage
	}
	keys, err := secret.ParseKeys(getenv(config.MasterKey), getenv(config.OtherMasterKeys))
	if err != nil {
		fmt.Fprintf(stderr, "excubitor keys rotate: %s or %s: %v\n", config.MasterKey, config.OtherMasterKeys, err)
		return exitUsage
	}
	count, err := rotate(ctx, url, keys)
	if errors.Is(err, store.ErrMasterKey) {
		err = fmt.Errorf("%w. Put it into %s", err, config.OtherMasterKeys)
	}
	if err != nil {
		fmt.Fprintf(stderr, "excubitor keys rotate: %v\n", err)
		return exitFailure
	}
	fmt.Fprintf(stdout, "Secrets moved to the current master key: %d.\nThe database needs only the key with the ID %s now.\n", count, keys.ID())
	return exitOK
}

func rotate(ctx context.Context, url string, keys secret.Keys) (int, error) {
	pool, err := db.Open(ctx, url, db.Options{Name: "keys", MaxConns: 1, StatementTimeout: time.Minute})
	if err != nil {
		return 0, err
	}
	defer pool.Close()
	now, err := db.TimeSource(pool)(ctx)
	if err != nil {
		return 0, fmt.Errorf("read the time of the database: %w", err)
	}
	return store.New(pool).RotateSecrets(ctx, keys, store.Default.OrganizationID, now)
}
