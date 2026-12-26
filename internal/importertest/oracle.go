// SPDX-License-Identifier: Apache-2.0

// Package importertest compares who is on call before and after an import.
// It works out the source in the slowest and plainest way, and shares no
// code with the importer.
package importertest

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sonphfs/excubitorhq/internal/importer"
	"github.com/sonphfs/excubitorhq/internal/schedule"
)

// Source returns the IDs of the people who are on call at an instant by a
// schedule of the source, in order.
func Source(s importer.Schedule, at time.Time) []string {
	for _, o := range s.Overrides {
		if !at.Before(o.Start) && at.Before(o.End) {
			return []string{o.UserID}
		}
	}
	zone, err := time.LoadLocation(s.TimeZone)
	if err != nil {
		panic(err)
	}
	level, people := -1, []string(nil)
	for _, l := range s.Layers {
		if l.Level < level || at.Before(l.Start) || !l.End.IsZero() && !at.Before(l.End) || !open(l.Windows, at.In(zone)) {
			continue
		}
		if l.Level > level {
			level, people = l.Level, nil
		}
		people = append(people, turn(l, at, zone)...)
	}
	slices.Sort(people)
	return slices.Compact(people)
}

func turn(l importer.Layer, at time.Time, zone *time.Location) []string {
	start, days := l.Start.In(zone), l.Interval
	if l.Weekly {
		days *= 7
	}
	n := max(0, int(at.Sub(start)/(24*time.Hour))/days-1) // or later
	for !time.Date(start.Year(), start.Month(), start.Day()+(n+1)*days, start.Hour(), start.Minute(), 0, 0, zone).After(at) {
		n++
	}
	return l.Turns[n%len(l.Turns)]
}

func open(windows []importer.Window, local time.Time) bool {
	minute := local.Hour()*60 + local.Minute()
	begins := func(w importer.Window, day time.Weekday) bool {
		return len(w.Weekdays) == 0 || slices.Contains(w.Weekdays, day)
	}
	for _, w := range windows {
		overnight := w.End <= w.Start
		switch {
		case begins(w, local.Weekday()) && minute >= w.Start && (overnight || minute < w.End),
			overnight && begins(w, (local.Weekday()+6)%7) && minute < w.End:
			return true
		}
	}
	return len(windows) == 0
}

// Imported returns the email addresses of the people who are on call at any
// time from one instant to another, one line for each change.
func Imported(t testing.TB, change importer.Change, schedules []importer.NewSchedule, from, to time.Time) func(at time.Time) []string {
	t.Helper()
	all := make([][]schedule.Shift, len(schedules))
	for i, s := range schedules {
		v := schedule.Schedule{TimeZone: s.TimeZone}
		for _, r := range append([]importer.Rotation{s.Rotation}, s.UpperLayers...) {
			v.Layers = append(v.Layers, layer(t, r))
		}
		for _, o := range change.Overrides {
			if o.Schedule == s.Name && o.Team == s.Team {
				v.Overrides = append(v.Overrides, schedule.Override{Participant: o.User, Start: o.Start, End: o.End})
			}
		}
		if err := v.Validate(); err != nil {
			t.Fatalf("the schedule %q is not valid: %v", s.Name, err)
		}
		shifts, err := schedule.Shifts(v, from, to)
		if err != nil {
			t.Fatal(err)
		}
		all[i] = shifts
	}
	return func(at time.Time) (people []string) {
		for _, shifts := range all {
			for _, s := range shifts {
				if !at.Before(s.Start) && at.Before(s.End) {
					people = append(people, s.Participant)
				}
			}
		}
		slices.Sort(people)
		return slices.Compact(people)
	}
}

func layer(t testing.TB, r importer.Rotation) schedule.Layer {
	t.Helper()
	l := schedule.Layer{Frequency: schedule.Frequency(r.Type), Interval: r.Interval, Participants: r.Participants}
	read := func(into interface{ UnmarshalText([]byte) error }, text string) {
		if err := into.UnmarshalText([]byte(text)); err != nil {
			t.Fatal(err)
		}
	}
	read(&l.StartsOn, r.StartDate)
	read(&l.HandoverTime, r.HandoverTime)
	if day := strings.ToLower(l.StartsOn.Weekday().String()); r.HandoverWeekday != "" && r.HandoverWeekday != day {
		t.Fatalf("the rotation starts on a %s and changes on a %s", day, r.HandoverWeekday)
	}
	for _, w := range r.TimeWindows {
		var window schedule.Window
		read(&window.Start, w.StartTime)
		read(&window.End, w.EndTime)
		for d := range 7 {
			if slices.Contains(w.Weekdays, strings.ToLower(time.Weekday(d).String())) {
				window.ByDay = append(window.ByDay, time.Weekday(d))
			}
		}
		l.Windows = append(l.Windows, window)
	}
	return l
}
