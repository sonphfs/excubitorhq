// SPDX-License-Identifier: Apache-2.0

package load_test

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sonphfs/excubitorhq/internal/importer"
	"github.com/sonphfs/excubitorhq/internal/importer/opsgenie/convert"
	"github.com/sonphfs/excubitorhq/internal/importertest"
)

const company = "../../testdata/opsgenie-company.json"

// onCall works out who is on call by the document alone, the way
// docs/opsgenie/neutral-schema.md describes it. Without is the set of layers
// to leave out, and open has the minutes of a week in which each layer is
// not restricted.
func onCall(d convert.Document, s convert.Schedule, without []string, open map[string][]bool, at time.Time) (people []string) {
	email := func(p convert.Participant) string {
		for _, u := range d.Users {
			if p.ID != nil && u.ID == *p.ID {
				return u.LoginEmail
			}
		}
		return "nobody"
	}
	instant := func(text string) time.Time {
		at, err := time.Parse(time.RFC3339, text)
		if err != nil {
			panic(err)
		}
		return at
	}
	for _, o := range s.Overrides {
		if !at.Before(instant(o.StartsAt)) && at.Before(instant(o.EndsAt)) {
			return []string{email(o.Participant)}
		}
	}
	zone, err := time.LoadLocation(s.TimeZone)
	if err != nil {
		panic(err)
	}
	top := -1
	for _, l := range s.Layers {
		start := instant(l.StartsAt)
		if slices.Contains(without, l.ID) || at.Before(start) || l.EndsAt != nil && !at.Before(instant(*l.EndsAt)) || !open[l.ID][minuteOfWeek(at.In(zone))] {
			continue
		}
		if s.LayerCombination == "priority" && l.Position != top {
			if l.Position < top {
				continue
			}
			top, people = l.Position, nil
		}
		// Walk from turn to turn on the clock of the wall.
		turn := 0
		for from := start.In(zone); ; turn++ {
			hours, days := 0, 0
			switch l.Rotation.Unit {
			case "hourly":
				hours = l.Rotation.Length
			case "daily":
				days = l.Rotation.Length
			case "weekly":
				days = 7 * l.Rotation.Length
			}
			if from = time.Date(from.Year(), from.Month(), from.Day()+days, from.Hour()+hours, from.Minute(), 0, 0, zone); from.After(at) {
				break
			}
		}
		people = append(people, email(l.Participants[turn%len(l.Participants)]))
	}
	slices.Sort(people)
	return slices.Compact(people)
}

func minuteOfWeek(local time.Time) int {
	return int(local.Weekday())*1440 + local.Hour()*60 + local.Minute()
}

// within tells whether a minute of the week is in one of the windows. It
// looks for the start of a window minute by minute, back in time.
func within(windows []convert.Restriction, now int) bool {
	clock := func(minutes int) (weekday, time string) {
		minutes = (minutes%(7*1440) + 7*1440) % (7 * 1440)
		return weekdays[minutes/1440], fmt.Sprintf("%02d:%02d", minutes/60%24, minutes%60)
	}
	for _, w := range windows {
		for back := range 7 * 1440 {
			day, time := clock(now - back)
			if time == w.StartTime && (w.StartWeekday == "" || day == w.StartWeekday) {
				return true
			}
			// The window ends here, unless this is also where another begins.
			if time == w.EndTime && (w.EndWeekday == "" || day == w.EndWeekday) {
				break
			}
		}
	}
	return len(windows) == 0
}

var weekdays = []string{"sunday", "monday", "tuesday", "wednesday", "thursday", "friday", "saturday"}

// EXC-345: for 30 days the imported schedules have the same people on call
// as the source, and what is missing is in the report.
func TestThirtyDays(t *testing.T) {
	t.Parallel()
	for path, want := range map[string]int{company: 5, example: 1, account: 0} {
		var d convert.Document
		if err := json.Unmarshal(read(t, path), &d); err != nil {
			t.Fatal(err)
		}
		r := imports(t, read(t, path))
		skipped := func(kind, id string) bool {
			return slices.ContainsFunc(r.Report.Skipped, func(l importer.Line) bool { return l.Kind == kind && l.ID == id })
		}
		compared := 0
		for _, s := range d.Schedules {
			var parts []importer.NewSchedule
			for _, n := range r.Change.Configuration.Schedules {
				if n.Name == s.Name || strings.HasPrefix(n.Name, s.Name+" (") {
					parts = append(parts, n)
				}
			}
			if (len(parts) == 0) != skipped("schedule", s.ID) {
				t.Errorf("%s: the schedule %s became %d schedules, but the report says something else", path, s.Name, len(parts))
			}
			if len(parts) == 0 {
				continue
			}
			compared++
			var without []string
			open := map[string][]bool{}
			for _, l := range s.Layers {
				open[l.ID] = make([]bool, 7*1440)
				for i := range 7 * 48 { // the half hours, as below
					open[l.ID][i*30] = within(l.Restrictions, i*30)
				}
				if skipped("schedule_layer", l.ID) {
					without = append(without, l.ID)
				}
			}
			end := now.AddDate(0, 0, 30)
			imported := importertest.Imported(t, r.Change, parts, now, end)
			for at := now; at.Before(end); at = at.Add(30 * time.Minute) { // every change is at one of them
				if got, want := imported(at), onCall(d, s, without, open, at); !slices.Equal(got, want) {
					t.Errorf("%s: %s at %s: %v, want %v", path, s.Name, at.Format(time.RFC3339), got, want)
					break
				}
			}
		}
		if compared != want {
			t.Errorf("%s: %d schedules compared, want %d", path, compared, want)
		}
	}
}

// Every object of the source is in the request or in the report.
func TestNothingIsSkippedSilently(t *testing.T) {
	t.Parallel()
	for _, path := range []string{company, example, account} {
		var d convert.Document
		if err := json.Unmarshal(read(t, path), &d); err != nil {
			t.Fatal(err)
		}
		r := imports(t, read(t, path))
		c := r.Change.Configuration
		skipped := func(kind string) (n int) {
			for _, l := range r.Report.Skipped {
				if l.Kind == kind && l.ID != "" && !strings.HasPrefix(l.Text, "the export has left it out") {
					n++
				}
			}
			return n
		}
		added := 0 // policies for the responders of an integration
		for _, l := range r.Report.Changed {
			if strings.Contains(l.Text, "so it gets one with") {
				added++
			}
		}
		split := 0 // schedules that became several
		for _, s := range c.Schedules {
			if strings.HasSuffix(s.Name, ")") {
				split++
			}
		}
		unowned := 0
		if slices.ContainsFunc(c.Teams, func(n importer.NewTeam) bool { return n.Name == "Imported" }) {
			unowned = 1
		}
		for _, n := range []struct {
			kind                 string
			source, sent, wanted int
		}{
			{"user", len(d.Users), len(c.Users), 0},
			{"team", len(d.Teams), len(c.Teams), unowned},
			{"schedule", len(d.Schedules), len(c.Schedules), split},
			{"escalation_policy", len(d.EscalationPolicies), len(c.Policies), added},
			{"integration", len(d.Integrations), len(c.Integrations), 0},
		} {
			if n.source+n.wanted != n.sent+skipped(n.kind) {
				t.Errorf("%s: %d of the kind %s in the source, %d imported, %d in the report", path, n.source, n.kind, n.sent, skipped(n.kind))
			}
		}
		if got := strings.Count(report(r.Report), "the export has left it out"); got != len(d.Skipped) {
			t.Errorf("%s: %d of %d objects that the export has left out are in the report", path, got, len(d.Skipped))
		}
	}
}
