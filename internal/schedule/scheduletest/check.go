// SPDX-License-Identifier: Apache-2.0

package scheduletest

import (
	"encoding/json"
	"os"
	"strconv"
	"testing"
)

// SeedVariable names the environment variable that moves the first seed. A
// failure prints the value that repeats it.
const SeedVariable = "EXCUBITOR_SCHEDULE_SEED"

// Check calls property with count random cases. If one returns an error, the
// test fails with the smallest case that still does. The seeds are the same
// on every run, so that a pull request does not fail by chance; set
// SeedVariable to look at others.
func Check(t *testing.T, count int, property func(Case) error) {
	t.Helper()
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
