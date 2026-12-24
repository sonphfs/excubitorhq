// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"

	"github.com/sonphfs/excubitorhq/internal/clock"
	"github.com/sonphfs/excubitorhq/internal/importer/opsgenie"
	"github.com/sonphfs/excubitorhq/internal/importer/opsgenie/capture"
	"github.com/sonphfs/excubitorhq/internal/version"
)

// apiKeyVariable is the only way to pass the key. A flag would leave it in
// the shell history and in the process list.
const apiKeyVariable = "OPSGENIE_API_KEY"

const opsgenieUsage = `Usage: excubitor opsgenie <command>

Commands:
  capture   Save the configuration of an Opsgenie account to a directory

Run "excubitor opsgenie <command> -h" for the flags of a command.
`

func runOpsgenie(ctx context.Context, args []string, getenv func(string) string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stderr, opsgenieUsage)
		return exitUsage
	}
	switch args[0] {
	case "capture":
		return runCapture(ctx, args[1:], getenv, stdout, stderr)
	case "help", "--help", "-h":
		fmt.Fprint(stdout, opsgenieUsage)
		return exitOK
	default:
		fmt.Fprintf(stderr, "excubitor opsgenie: unknown command %q\n\n", args[0])
		fmt.Fprint(stderr, opsgenieUsage)
		return exitUsage
	}
}

func runCapture(ctx context.Context, args []string, getenv func(string) string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("excubitor opsgenie capture", flag.ContinueOnError)
	flags.SetOutput(stderr)
	out := flags.String("out", "", "directory to create for the capture; it must not exist (required)")
	region := flags.String("region", "us", "where the account is hosted: us or eu")
	months := flags.Int("history-months", 12, "months of on-call history to save, 0 for none")
	flags.Usage = func() {
		fmt.Fprintf(stderr, "Usage: %s=<key> excubitor opsgenie capture -out <directory> [flags]\n\n", apiKeyVariable)
		fmt.Fprintf(stderr, "Saves users, teams, schedules, escalations, integrations and on-call history as\n"+
			"unmodified API responses. Reads the API key from %s only.\n\nFlags:\n", apiKeyVariable)
		flags.PrintDefaults()
	}
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return exitOK
		}
		return exitUsage
	}
	if flags.NArg() > 0 || *out == "" {
		flags.Usage()
		return exitUsage
	}
	key := getenv(apiKeyVariable)
	if key == "" {
		fmt.Fprintf(stderr, "excubitor: set the environment variable %s to an Opsgenie API key\n", apiKeyVariable)
		return exitUsage
	}

	fmt.Fprintf(stderr, "WARNING: %s\n\n", opsgenie.PersonalDataWarning)
	m, err := capture.Run(ctx, capture.Options{
		Region:        *region,
		APIKey:        key,
		Dir:           *out,
		HistoryMonths: *months,
		ToolVersion:   version.Version,
		Clock:         clock.NewSystem(),
		Logf:          func(format string, args ...any) { fmt.Fprintf(stderr, format+"\n", args...) },
	})
	if m != nil {
		fmt.Fprintf(stdout, "Saved %d responses to %s; %d requests failed.\n", len(m.Files), *out, len(m.Failures))
	}
	if err != nil {
		fmt.Fprintf(stderr, "excubitor: %v\n", err)
		if m != nil {
			fmt.Fprintf(stderr, "What was saved is kept. %s in that directory lists what is missing.\n", opsgenie.ManifestName)
		}
		return exitFailure
	}
	return exitOK
}
