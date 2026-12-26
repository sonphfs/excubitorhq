// SPDX-License-Identifier: Apache-2.0

package grafanaoncall

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/sonphfs/excubitorhq/internal/importer"
)

func (l *loader) schedules(d Document) {
	identify(l, "schedules", d.Schedules, func(s Schedule) string { return s.ID })
	identify(l, "on_call_shifts", d.Shifts, func(s Shift) string { return s.ID })
	identify(l, "shift_swaps", d.Swaps, func(s Swap) string { return s.ID })
	used := map[string]bool{}
	for i, s := range d.Schedules {
		pointer := fmt.Sprintf("/schedules/%d", i)
		l.oneOf(pointer+"/type", s.Type, "web", "calendar", "ical")
		shifts := map[int]Shift{} // by the place in the file
		for n, v := range d.Shifts {
			if slices.Contains(list(s.Shifts), v.ID) || text(v.Schedule) == s.ID {
				shifts[n], used[v.ID] = v, true
			}
		}
		if s.Type == "ical" {
			l.report().Skip("schedule", s.Name, s.ID, "", "its shifts are in a calendar elsewhere")
			continue
		}
		for _, id := range list(s.Shifts) {
			if !used[id] {
				l.mistake(pointer+"/shifts", "names the shift "+id+", which is not in the file")
			}
		}
		if text(s.OverridesURL) != "" {
			l.report().Change("schedule", s.Name, s.ID, "the overrides in its calendar elsewhere are not imported")
		}
		schedule := l.schedule(s, shifts)
		for n, w := range d.Swaps {
			if w.Schedule == s.ID {
				l.swap(fmt.Sprintf("/shift_swaps/%d", n), w, shifts, &schedule)
			}
		}
		l.model.Schedules = append(l.model.Schedules, schedule)
	}
	unused := 0
	for _, v := range d.Shifts {
		if !used[v.ID] {
			unused++
		}
	}
	if unused > 0 {
		l.report().Skip("on_call_shift", "", "", "", fmt.Sprintf("shifts that no schedule has: %d", unused))
	}
}

func (l *loader) schedule(s Schedule, shifts map[int]Shift) importer.Schedule {
	web := s.Type == "web"
	schedule := importer.Schedule{ID: s.ID, Name: s.Name, TeamID: text(s.TeamID), TimeZone: cmp.Or(text(s.TimeZone), "UTC")}
	if web {
		if schedule.TimeZone != "UTC" && schedule.TimeZone != "Etc/UTC" {
			l.report().Change("schedule", s.Name, s.ID, "its shifts change at times in UTC and not in "+schedule.TimeZone+", as in the source, so its time zone is UTC")
		}
		schedule.TimeZone = "UTC"
	}
	places := make([]int, 0, len(shifts))
	for n := range shifts {
		places = append(places, n)
	}
	slices.Sort(places)

	// Rotations have the time zone of the schedule here.
	repeat := func(v Shift) bool {
		return (v.Type == "rolling_users" || v.Type == "recurrent_event") && v.Frequency != nil
	}
	own := schedule.TimeZone
	zoneOf := func(v Shift) string {
		if web {
			return "UTC"
		}
		return cmp.Or(text(v.TimeZone), own)
	}
	var zones []string
	highest := map[bool]int{}
	for _, n := range places {
		if v := shifts[n]; repeat(v) {
			if zone := zoneOf(v); !slices.Contains(zones, zone) {
				zones = append(zones, zone)
			}
			highest[true] = max(highest[true], value(v.Level, 0)+1)
		}
	}
	if len(zones) > 0 {
		schedule.TimeZone = zones[0]
	}
	for _, n := range places {
		v, pointer := shifts[n], fmt.Sprintf("/on_call_shifts/%d", n)
		l.oneOf(pointer+"/type", v.Type, "single_event", "recurrent_event", "rolling_users", "override")
		zone, err := time.LoadLocation(zoneOf(v))
		if err != nil {
			zone = time.UTC // Convert says so
		}
		if !repeat(v) {
			schedule.Overrides = append(schedule.Overrides, l.event(pointer, v, zone, value(v.Level, 0) >= highest[true]))
			continue
		}
		replaced := v.Until != nil && slices.ContainsFunc(places, func(n int) bool {
			return repeat(shifts[n]) && value(shifts[n].Level, 0) == value(v.Level, 0) && cmp.Or(text(shifts[n].RotationStart), shifts[n].Start) == *v.Until
		})
		layers := l.rotation(pointer, v, zone, web, replaced)
		if len(zones) > 1 {
			for i := range layers {
				layers[i].Problem = "the rotations of the schedule have several time zones: " + strings.Join(zones, ", ")
			}
		}
		schedule.Layers = append(schedule.Layers, layers...)
	}
	return schedule
}

// event returns the override for a shift that does not repeat. Above tells
// whether its level is higher than that of every rotation.
func (l *loader) event(pointer string, v Shift, zone *time.Location, above bool) importer.Override {
	users := list(v.Users)
	if v.Type == "rolling_users" {
		if users = nil; len(turns(v)) > 0 {
			users = turns(v)[0]
		}
	}
	o := importer.Override{ID: v.ID, Start: l.local(pointer+"/start", v.Start, zone)}
	o.End = o.Start.Add(time.Duration(v.Duration) * time.Second)
	if v.Duration <= 0 {
		l.mistake(pointer+"/duration", "must be more than 0")
	}
	when := func(text string) string {
		return fmt.Sprintf("%s. It is from %s to %s", text, o.Start.UTC().Format(time.RFC3339), o.End.UTC().Format(time.RFC3339))
	}
	switch {
	case len(users) == 0:
		o.Problem = when("nobody is in it")
	case len(users) > 1:
		o.Problem = when(fmt.Sprintf("it puts %d people on call at once, and an override has one", len(users)))
	case v.Type != "override" && !above:
		o.Problem = when("it is a single event at the level of a rotation or below it, and an override replaces everybody")
	default:
		o.UserID = users[0]
	}
	return o
}

// swap adds an override for each time in which somebody has taken a shift.
func (l *loader) swap(pointer string, w Swap, shifts map[int]Shift, schedule *importer.Schedule) {
	from, to := l.instant(pointer+"/swap_start", w.Start), l.instant(pointer+"/swap_end", w.End)
	if !to.After(l.model.CapturedAt) {
		return // history
	}
	if text(w.Benefactor) == "" {
		l.report().Skip("shift_swap", "", w.ID, w.Schedule, "nobody has taken it")
		return
	}
	highest := 0
	for _, v := range shifts {
		highest = max(highest, value(v.Level, 0))
	}
	for i, s := range w.Shifts {
		at := fmt.Sprintf("%s/shifts/%d", pointer, i)
		start, end := l.instant(at+"/start", s.Start), l.instant(at+"/end", s.End)
		o := importer.Override{ID: w.ID, UserID: text(w.Benefactor), Instead: w.Beneficiary, Start: start, End: end}
		if o.Start.Before(from) {
			o.Start = from
		}
		if o.End.After(to) {
			o.End = to
		}
		if value(s.Level, 0) < highest {
			o.Problem = "it is about a rotation that is not the highest, so it is not certain who would be on call"
		}
		schedule.Overrides = append(schedule.Overrides, o)
	}
}
