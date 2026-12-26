// SPDX-License-Identifier: Apache-2.0

package scheduletest

import (
	"embed"
	"encoding/json"
	"os"
	"strconv"
	"testing"
)

// SeedVariable names the environment variable that moves the first seed. A
// failure prints the value that repeats it.
const SeedVariable = "EXCUBITOR_SCHEDULE_SEED"

// saved has the cases that a property has failed for once, and a few that find
// a common mistake. To add one, copy what Check prints into a new file.
//
//go:embed testdata/cases/*.json
var saved embed.FS

// Check calls property with the saved cases and with count random ones. If one returns an error, the
// test fails with the smallest case that still does. The seeds are the same
// on every run, so that a pull request does not fail by chance; set
// SeedVariable to look at others.
func Check(t *testing.T, count int, property func(Case) error) {
	t.Helper()
	files, err := saved.ReadDir("testdata/cases")
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		text, err := saved.ReadFile("testdata/cases/" + file.Name())
		if err != nil {
			t.Fatal(err)
		}
		var c Case
		if err := json.Unmarshal(text, &c); err != nil {
			t.Fatalf("%s: %v", file.Name(), err)
		}
		if err := property(c); err != nil {
			t.Fatalf("%s: %v", file.Name(), err)
		}
	}
	first := uint64(1)
	if text := os.Getenv(SeedVariable); text != "" {
		seed, err := strconv.ParseUint(text, 10, 64)
		if err != nil {
			t.Fatalf("%s: %v", SeedVariable, err)
		}
		first = seed
	}
	for i := range uint64(count) { //nolint:gosec // never negative
		c := Random(first + i)
		if property(c) == nil {
			continue
		}
		c = Shrink(c, func(c Case) bool { return property(c) != nil })
		text, err := json.MarshalIndent(c, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		t.Fatalf("%v\nfor the case below. Repeat it with %s=%d.\n%s", property(c), SeedVariable, c.Seed, text)
	}
}
