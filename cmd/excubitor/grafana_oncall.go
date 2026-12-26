// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/sonphfs/excubitorhq/internal/clock"
	"github.com/sonphfs/excubitorhq/internal/importer/grafanaoncall/capture"
)

// onCallTokenVariable is the only way to pass the token, as with
// apiKeyVariable.
const onCallTokenVariable = "GRAFANA_ONCALL_TOKEN" //nolint:gosec // the name of the variable, not a token

const grafanaOnCallUsage = `Usage: excubitor grafana-oncall <command>

Commands:
  capture   Save the configuration of a Grafana OnCall installation to a file

Run "excubitor grafana-oncall <command> -h" for the flags of a command.
`

func runGrafanaOnCall(ctx context.Context, args []string, getenv func(string) string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stderr, grafanaOnCallUsage)
		return exitUsage
	}
	switch args[0] {
	case "capture":
		return runOnCallCapture(ctx, args[1:], getenv, stdout, stderr)
	case "help", "--help", "-h":
		fmt.Fprint(stdout, grafanaOnCallUsage)
		return exitOK
	default:
		fmt.Fprintf(stderr, "excubitor grafana-oncall: unknown command %q\n\n%s", args[0], grafanaOnCallUsage)
		return exitUsage
	}
}

func runOnCallCapture(ctx context.Context, args []string, getenv func(string) string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("excubitor grafana-oncall capture", flag.ContinueOnError)
	flags.SetOutput(stderr)
	from := flags.String("url", "", "`address` of the API of Grafana OnCall, without /api/v1 (required)")
	out := flags.String("out", "", "`file` to create; it must not exist (required)")
	flags.Usage = func() {
		fmt.Fprintf(stderr, "Usage: %s=<token> excubitor grafana-oncall capture -url <address> -out <file>\n\n"+
			"Saves what \"excubitor import grafana-oncall\" needs. It only reads, and takes the token from\n%s only.\n\nFlags:\n", onCallTokenVariable, onCallTokenVariable)
		flags.PrintDefaults()
	}
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return exitOK
		}
		return exitUsage
	}
	base, ok := address(*from)
	if flags.NArg() > 0 || *out == "" || !ok {
		flags.Usage()
		return exitUsage
	}
	token := getenv(onCallTokenVariable)
	if token == "" {
		fmt.Fprintf(stderr, "excubitor: set the environment variable %s to a token of the Grafana OnCall API\n", onCallTokenVariable)
		return exitUsage
	}
	// The file is there and private before the first request.
	file, err := os.OpenFile(*out, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		fmt.Fprintf(stderr, "excubitor: %v\n", err)
		return exitFailure
	}
	fmt.Fprint(stderr, "WARNING: the file holds personal data and the secret URLs of the integrations. Delete it after the import.\n\n")
	content, failed, err := capture.Run(ctx, capture.Options{
		URL: base, Token: token, Clock: clock.NewSystem(),
		Logf: func(format string, args ...any) { fmt.Fprintf(stderr, format+"\n", args...) },
	})
	if err == nil {
		_, err = file.Write(content)
	}
	if err = errors.Join(err, file.Close()); err != nil {
		_ = os.Remove(*out)
		fmt.Fprintf(stderr, "excubitor: %v\nNothing was saved.\n", err)
		return exitFailure
	}
	fmt.Fprintf(stdout, "Saved the configuration to %s.\n", *out)
	if failed > 0 {
		fmt.Fprintf(stderr, "excubitor: %s could not be read. The report of the import names them.\n", count(failed, "list"))
		return exitFailure
	}
	return exitOK
}
