// SPDX-License-Identifier: Apache-2.0

package grafanaoncall_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sonphfs/excubitorhq/internal/importer"
	"github.com/sonphfs/excubitorhq/internal/importer/grafanaoncall"
	"github.com/sonphfs/excubitorhq/internal/importertest"
)

// finalShift is a time in which one person is on call, as Grafana OnCall
// itself has worked it out.
type finalShift struct {
	Email string    `json:"user_email"`
	Start time.Time `json:"shift_start"`
	End   time.Time `json:"shift_end"`
}

type answers struct {
	CapturedAt time.Time `json:"captured_at"`
	Schedules  []struct {
		ID     string   `json:"id"`
		Name   string   `json:"name"`
		Shifts []string `json:"shifts"`
	} `json:"schedules"`
	Final map[string][]finalShift `json:"final_shifts"`
}

func fixtures(t *testing.T) []string {
	t.Helper()
	paths, err := filepath.Glob("testdata/*.json")
	if err != nil || len(paths) == 0 {
		t.Fatalf("no fixtures: %v", err)
	}
	return paths
}

func convert(t *testing.T, path string) (importer.Result, answers) {
	t.Helper()
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var source answers
	if err := json.Unmarshal(content, &source); err != nil {
		t.Fatal(err)
	}
	model, mistakes := grafanaoncall.Model(content)
	if len(mistakes) > 0 {
		t.Fatalf("%s: %v", path, mistakes)
	}
	return importer.Convert(model, "Imported", source.CapturedAt), source
}

var asWell = regexp.MustCompile(`on call as well from (\S+) to (\S+)`)

// Requirement N2 (Grafana OnCall importer), EXC-345: for the 30 days after the capture the imported schedules have the
// same people on call as Grafana OnCall says.
func TestThirtyDays(t *testing.T) {
	t.Parallel()
	for _, path := range fixtures(t) {
		result, source := convert(t, path)
		compared, transitions := 0, 0
		for _, s := range source.Schedules {
			var parts []importer.NewSchedule
			for _, n := range result.Change.Configuration.Schedules {
				if n.Name == s.Name || strings.HasPrefix(n.Name, s.Name+" (") {
					parts = append(parts, n)
				}
			}
			reason := ""
			for _, l := range result.Report.Skipped {
				if l.Kind == "schedule" && l.ID == s.ID {
					reason = l.Text
				}
			}
			if (len(parts) == 0) != (reason != "") {
				t.Errorf("%s: %s became %d schedules, and the report says %q", path, s.Name, len(parts), reason)
			}
			if len(parts) == 0 {
				t.Logf("%s: %s: %s", path, s.Name, reason)
				continue
			}
			compared++
			// A turn that Grafana OnCall loses by a fault has its people here.
			faulty := slices.ContainsFunc(result.Report.Changed, func(l importer.Line) bool {
				return slices.Contains(s.Shifts, l.ID) && strings.Contains(l.Text, "a fault there")
			})
			// The report names the times in which it has one person more.
			twice := func(at time.Time) bool {
				return slices.ContainsFunc(result.Report.Changed, func(l importer.Line) bool {
					m := asWell.FindStringSubmatch(l.Text)
					return m != nil && slices.Contains(s.Shifts, l.ID) && at.Format(time.RFC3339) >= m[1] && at.Format(time.RFC3339) < m[2]
				})
			}
			end := source.CapturedAt.AddDate(0, 0, 30)
			imported := importertest.Imported(t, result.Change, parts, source.CapturedAt, end)
			for at := source.CapturedAt.Truncate(30 * time.Minute).Add(30 * time.Minute); at.Before(end); at = at.Add(30 * time.Minute) {
				var want []string
				for _, f := range source.Final[s.ID] {
					if !at.Before(f.Start) && at.Before(f.End) {
						want = append(want, f.Email)
					}
				}
				slices.Sort(want)
				want = slices.Compact(want)
				if len(want) == 0 && faulty {
					continue
				}
				if twice(at) && len(want) > 1 {
					transitions++
					if got := imported(at); !slices.ContainsFunc(got, func(p string) bool { return slices.Contains(want, p) }) {
						t.Errorf("%s: %s at %s: %v, and Grafana OnCall says %v", path, s.Name, at, got, want)
					}
					continue
				}
				if got := imported(at); !slices.Equal(got, want) {
					t.Errorf("%s: %s (%s) at %s: %v, and Grafana OnCall says %v", path, s.Name, s.ID, at.Format("Mon 2006-01-02T15:04"), got, want)
					break
				}
			}
		}
		t.Logf("%s: %d of %d schedules compared, %d half hours after an edit", path, compared, len(source.Schedules), transitions)
	}
}
