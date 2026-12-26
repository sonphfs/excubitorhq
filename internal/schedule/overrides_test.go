// SPDX-License-Identifier: Apache-2.0

package schedule_test

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sonphfs/excubitorhq/internal/schedule"
	"github.com/sonphfs/excubitorhq/internal/schedule/scheduletest"
)

const minuteLayout = "2T15:04"

// spans reads "eve 28T00:59 28T01:01, dan ..." in March 2027 in UTC.
func spans(t *testing.T, text string) (overrides []schedule.Override) {
	t.Helper()
	for one := range strings.SplitSeq(text, ", ") {
		fields := strings.Fields(one)
		var times [2]time.Time
		for i, field := range fields[1:] {
			at, err := time.Parse("2006-01-"+minuteLayout, "2027-03-"+field)
			if err != nil {
				t.Fatal(err)
			}
			times[i] = at
		}
		overrides = append(overrides, schedule.Override{Participant: fields[0], Start: times[0], End: times[1]})
	}
	return overrides
}

// EXC-383: an override that begins or ends on a handover, and a minute around
// it. Berlin skips the hour after 01:00 UTC on 28 March, and the handover at
// 02:30 is in it, so that one happens at 01:00 UTC.
func TestAnOverrideOnAHandover(t *testing.T) {
	t.Parallel()
	rotation := schedule.Layer{
		Frequency: schedule.Daily, Interval: 1, StartsOn: schedule.Date{Year: 2027, Month: 3, Day: 27},
		HandoverTime: schedule.TimeOfDay{Hour: 2, Minute: 30}, Participants: []string{"ann", "bob", "cho"},
	}
	from, to := time.Date(2027, 3, 27, 2, 0, 0, 0, time.UTC), time.Date(2027, 3, 29, 0, 30, 0, 0, time.UTC)
	for _, tt := range []struct{ name, overrides, want string }{
		{"from one to the next", "eve 28T01:00 29T00:30", "ann 27T02:00 28T01:00, eve 28T01:00 29T00:30"},
		{"begins on it", "eve 28T01:00 28T02:00", "ann 27T02:00 28T01:00, eve 28T01:00 28T02:00, bob 28T02:00 29T00:30"},
		{"ends on it", "eve 28T00:00 28T01:00", "ann 27T02:00 28T00:00, eve 28T00:00 28T01:00, bob 28T01:00 29T00:30"},
		{"begins a minute before", "eve 28T00:59 28T02:00", "ann 27T02:00 28T00:59, eve 28T00:59 28T02:00, bob 28T02:00 29T00:30"},
		{"begins a minute after", "eve 28T01:01 28T02:00", "ann 27T02:00 28T01:00, bob 28T01:00 28T01:01, eve 28T01:01 28T02:00, bob 28T02:00 29T00:30"},
		{"ends a minute before", "eve 28T00:00 28T00:59", "ann 27T02:00 28T00:00, eve 28T00:00 28T00:59, ann 28T00:59 28T01:00, bob 28T01:00 29T00:30"},
		{"ends a minute after", "eve 28T00:00 28T01:01", "ann 27T02:00 28T00:00, eve 28T00:00 28T01:01, bob 28T01:01 29T00:30"},
		{"two meet on it", "eve 28T00:00 28T01:00, dan 28T01:00 28T02:00", "ann 27T02:00 28T00:00, eve 28T00:00 28T01:00, dan 28T01:00 28T02:00, bob 28T02:00 29T00:30"},
		{"of the one who has the shift", "bob 28T01:00 28T02:00", "ann 27T02:00 28T01:00, bob 28T01:00 28T02:00, bob 28T02:00 29T00:30"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			s := schedule.Schedule{TimeZone: "Europe/Berlin", Layers: []schedule.Layer{rotation}, Overrides: spans(t, tt.overrides)}
			if err := s.Validate(); err != nil {
				t.Fatal(err)
			}
			shifts, err := schedule.Shifts(s, from, to)
			if err != nil {
				t.Fatal(err)
			}
			for name, got := range map[string][]schedule.Shift{"the calculator": shifts, "the oracle": scheduletest.Walk(s, from, to)} {
				var words []string
				for _, shift := range got {
					words = append(words, shift.Participant+" "+shift.Start.UTC().Format(minuteLayout)+" "+shift.End.UTC().Format(minuteLayout))
				}
				if found := strings.Join(words, ", "); found != tt.want {
					t.Errorf("%s:\n%s\nwant\n%s", name, found, tt.want)
				}
			}
		})
	}
}

// EXC-383: two overrides never cover the same instant, so the calculator has
// no need to choose.
func TestOverlappingOverridesAreRefused(t *testing.T) {
	t.Parallel()
	s := read(t, valid)
	for name, tt := range map[string]struct {
		overrides string
		overlap   bool
	}{
		"the same time":        {"eve 28T01:00 28T02:00, dan 28T01:00 28T02:00", true},
		"one inside another":   {"eve 28T01:00 28T04:00, dan 28T02:00 28T03:00", true},
		"the same start":       {"eve 28T01:00 28T02:00, dan 28T01:00 28T03:00", true},
		"the last minute":      {"eve 28T01:00 28T02:00, dan 28T01:59 28T03:00", true},
		"the same person":      {"eve 28T01:00 28T02:00, eve 28T01:30 28T03:00", true},
		"not next to it":       {"eve 28T01:00 28T04:00, dan 28T05:00 28T06:00, bob 28T03:00 28T04:30", true},
		"one after the other":  {"eve 28T01:00 28T02:00, dan 28T02:00 28T03:00", false},
		"with time in between": {"eve 28T01:00 28T02:00, dan 28T02:01 28T03:00", false},
	} {
		s.Overrides = spans(t, tt.overrides)
		for range 2 { // whatever the order
			if err := s.Validate(); (err != nil) != tt.overlap || err != nil && !strings.Contains(err.Error(), "overlaps") {
				t.Errorf("%s: %v", name, err)
			}
			slices.Reverse(s.Overrides)
		}
	}
}
