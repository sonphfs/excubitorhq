// SPDX-License-Identifier: Apache-2.0

// Command excubitor is the single binary of the project: the server and the
// commands to set it up.
package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"

	"github.com/sonphfs/excubitorhq/internal/clock"
	"github.com/sonphfs/excubitorhq/internal/version"
)

const usage = `Usage: excubitor <command>

Commands:
  init         Write the files of a new installation with Docker Compose
  serve        Run the server
  migrate      Create or upgrade the database schema
  keys         Make a master key, or change the one that encrypts secrets
  admin        Create an admin, or give a user a new password
  test-page    Send a test page to one person
  apply        Apply a YAML configuration file through the API
  import       Import the configuration of another on-call system
  healthcheck  Ask the server on this machine whether it works
  opsgenie     Save and convert the configuration of an Opsgenie account
  grafana-oncall
               Save the configuration of a Grafana OnCall installation
  version      Print the version of this binary
  help         Print this help
`

// The exit codes of every command.
const (
	exitOK      = 0
	exitFailure = 1
	exitUsage   = 2
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	context.AfterFunc(ctx, stop) // a second signal ends the process at once
	code := run(ctx, os.Args[1:], os.Getenv, os.Stdout, os.Stderr)
	stop()
	os.Exit(code)
}

// run executes one command and returns the process exit code.
func run(ctx context.Context, args []string, getenv func(string) string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stderr, usage)
		return exitUsage
	}

	switch args[0] {
	case "init":
		return runInit(args[1:], getenv, stdout, stderr)
	case "serve":
		return runServe(ctx, args[1:], getenv, stdout, stderr)
	case "migrate":
		return runMigrate(ctx, args[1:], getenv, stdout, stderr)
	case "keys":
		return runKeys(ctx, args[1:], getenv, stdout, stderr)
	case "admin":
		return runAdmin(ctx, args[1:], getenv, stdout, stderr)
	case "test-page":
		return runTestPage(ctx, args[1:], getenv, stdout, stderr)
	case "apply":
		return runApply(ctx, args[1:], getenv, os.Stdin, stdout, stderr)
	case "import":
		return runImport(ctx, args[1:], getenv, clock.NewSystem(), stdout, stderr)
	case "healthcheck":
		return runHealthcheck(ctx, args[1:], getenv, stdout, stderr)
	case "grafana-oncall":
		return runGrafanaOnCall(ctx, args[1:], getenv, stdout, stderr)
	case "opsgenie":
		return runOpsgenie(ctx, args[1:], getenv, stdout, stderr)
	case "version", "--version", "-v":
		fmt.Fprintln(stdout, version.String())
		return exitOK
	case "help", "--help", "-h":
		fmt.Fprint(stdout, usage)
		return exitOK
	default:
		fmt.Fprintf(stderr, "excubitor: unknown command %q\n\n", args[0])
		fmt.Fprint(stderr, usage)
		return exitUsage
	}
}
