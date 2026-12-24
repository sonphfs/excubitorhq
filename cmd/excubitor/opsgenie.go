// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/sonphfs/excubitorhq/internal/clock"
	"github.com/sonphfs/excubitorhq/internal/importer/opsgenie"
	"github.com/sonphfs/excubitorhq/internal/importer/opsgenie/capture"
	"github.com/sonphfs/excubitorhq/internal/importer/opsgenie/convert"
	"github.com/sonphfs/excubitorhq/internal/version"
)

// apiKeyVariable is the only way to pass the key. A flag would leave it in
// the shell history and in the process list.
const apiKeyVariable = "OPSGENIE_API_KEY" //nolint:gosec // the name of the variable, not a key

const opsgenieUsage = `Usage: excubitor opsgenie <command>

Commands:
  capture   Save the configuration of an Opsgenie account to a directory
  convert   Convert a saved directory to neutral JSON, without network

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
	case "convert":
		return runConvert(args[1:], stdout, stderr)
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

func runConvert(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("excubitor opsgenie convert", flag.ContinueOnError)
	flags.SetOutput(stderr)
	in := flags.String("in", "", "directory written by the capture command (required)")
	out := flags.String("out", "", "JSON file to create; it must not exist (required)")
	reportPath := flags.String("report", "", "report file to create (default: the -out name with .report.txt added)")
	var from, to time.Time
	flags.Func("history-from", "first `day` of the on-call history to convert, as YYYY-MM-DD in UTC (default: no history)", dayFlag(&from, 0))
	flags.Func("history-to", "last `day` of the history (default: the time of the capture)", dayFlag(&to, 1))
	flags.Usage = func() {
		fmt.Fprint(stderr, "Usage: excubitor opsgenie convert -in <directory> -out <file> [flags]\n\n"+
			"Converts a raw capture to neutral JSON and reports what could not be converted.\n"+
			"Uses no network.\n\nFlags:\n")
		flags.PrintDefaults()
	}
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return exitOK
		}
		return exitUsage
	}
	if flags.NArg() > 0 || *in == "" || *out == "" || from.IsZero() && !to.IsZero() {
		flags.Usage()
		return exitUsage
	}
	if *reportPath == "" {
		*reportPath = *out + ".report.txt"
	}

	doc, err := convert.Convert(convert.Options{
		Dir: *in, ExportedAt: clock.NewSystem().Now(), HistoryFrom: from, HistoryTo: to, ToolVersion: version.Version,
	})
	if err != nil {
		fmt.Fprintf(stderr, "excubitor: %v\n", err)
		return exitFailure
	}
	var content bytes.Buffer
	enc := json.NewEncoder(&content)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(doc); err != nil {
		fmt.Fprintf(stderr, "excubitor: %v\n", err)
		return exitFailure
	}
	// The converted file must never exist without the list of what is
	// missing from it, so the report is written first.
	for _, path := range []string{*out, *reportPath} {
		if _, err := os.Lstat(path); err == nil {
			fmt.Fprintf(stderr, "excubitor: %s already exists; name a new file\n", path)
			return exitFailure
		}
	}
	for _, file := range []struct {
		path    string
		content []byte
	}{{*reportPath, []byte(doc.Report())}, {*out, content.Bytes()}} {
		if err := writePrivateFile(file.path, file.content); err != nil {
			fmt.Fprintf(stderr, "excubitor: %v\n", err)
			return exitFailure
		}
	}
	fmt.Fprint(stdout, doc.Report())
	return exitOK
}

// dayFlag reads a date and moves it by some days, so that the last day of a
// range is included whole.
func dayFlag(day *time.Time, move int) func(string) error {
	return func(value string) error {
		parsed, err := time.Parse(time.DateOnly, value)
		if err != nil {
			return errors.New("want a date like 2026-12-31")
		}
		*day = parsed.AddDate(0, 0, move)
		return nil
	}
}

// writePrivateFile creates a file that only its owner can read. It fails if
// the file exists.
func writePrivateFile(path string, content []byte) (err error) {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600) //nolint:gosec // the user names the file on the command line
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, f.Close()) }()
	_, err = f.Write(content)
	return err
}
