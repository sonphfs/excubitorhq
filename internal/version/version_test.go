// SPDX-License-Identifier: Apache-2.0

package version

import "testing"

func TestStringContainsBuildMetadata(t *testing.T) {
	oldVersion, oldCommit, oldDate := Version, Commit, Date
	t.Cleanup(func() { Version, Commit, Date = oldVersion, oldCommit, oldDate })

	Version, Commit, Date = "v0.1.0", "abc1234", "2027-03-03T00:00:00Z"

	got := String()
	want := "excubitor v0.1.0 (commit abc1234, built 2027-03-03T00:00:00Z)"
	if got != want {
		t.Fatalf("String() = %q, want %q", got, want)
	}
}
