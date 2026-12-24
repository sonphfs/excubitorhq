// SPDX-License-Identifier: Apache-2.0

// Command excubitor is the single binary of the project. At this stage it
// only reports its version; the serve and migrate commands arrive with
// backlog task EXC-110.
package main

import (
	"fmt"
	"io"
	"os"

	"github.com/sonphfs/excubitorhq/internal/version"
)

const usage = `Usage: excubitor <command>

Commands:
  version   Print the version of this binary
  help      Print this help
`

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// run executes one command and returns the process exit code.
func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stderr, usage)
		return 2
	}

	switch args[0] {
	case "version", "--version", "-v":
		fmt.Fprintln(stdout, version.String())
		return 0
	case "help", "--help", "-h":
		fmt.Fprint(stdout, usage)
		return 0
	default:
		fmt.Fprintf(stderr, "excubitor: unknown command %q\n\n", args[0])
		fmt.Fprint(stderr, usage)
		return 2
	}
}
