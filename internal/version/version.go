// SPDX-License-Identifier: Apache-2.0

// Package version holds the build metadata of the binary.
package version

import "fmt"

// These values are set at build time with -ldflags. The defaults describe a
// binary built without them, for example with a plain "go build".
var (
	// Version is the release version, such as "v0.1.0".
	Version = "dev"
	// Commit is the git commit the binary was built from.
	Commit = "unknown"
	// Date is the build date in RFC 3339 format.
	Date = "unknown"
)

// String returns the one-line form printed by the "version" command.
func String() string {
	return fmt.Sprintf("excubitor %s (commit %s, built %s)", Version, Commit, Date)
}
