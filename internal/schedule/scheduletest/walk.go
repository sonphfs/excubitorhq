// SPDX-License-Identifier: Apache-2.0

package scheduletest

import (
	"slices"
	"time"

	"github.com/sonphfs/excubitorhq/internal/schedule"
)

// Walk returns who is on call from one full minute to another. It is the
// reference for the real calculator (backlog task EXC-128): it looks at a
// clock on the wall every minute, like a person would, and is slow and
// simple on purpose. It must not share code with the calculator.
func Walk(s schedule.Schedule, from, to time.Time) []schedule.Shift {
	zone, err := s.Location()
	if err != nil {
		panic(err)
	}
	people := make([]*person, len(s.Layers))
	// A day earlier, because the clock may be in a repeated hour.
	start := from.AddDate(0, 0, -1)
	for i, l := range s.Layers {
		people[i] = &person{layer: l, next: day(l.StartsOn)}
		if early := day(l.StartsOn).AddDate(0, 0, -2); early.Before(start) {
			start = early
		}
	}

	var shifts []schedule.Shift
	var last schedule.Shift
	lastTurn := 0
	var latest time.Time // that the clock has shown
	for now := start.UTC(); now.Before(to); now = now.Add(time.Minute) {
		clock := wall(now, zone)
		for _, p := range people {
			p.look(clock)
		}
		if clock.After(latest) {
			latest = clock
		}
		if now.Before(from) {
			continue
		}
		current, turn, found := answer(s, people, now, latest)
		if !found {
			last = schedule.Shift{}
			continue
		}
		if n := len(shifts); n > 0 && current == last && turn == lastTurn {
			shifts[n-1].End = now.Add(time.Minute)
			continue
		}
		last, lastTurn = current, turn
		current.Start, current.End = now, now.Add(time.Minute)
		shifts = append(shifts, current)
	}
	return shifts
}

// answer returns who is on call now, and which turn of the rotation it is.
func answer(s schedule.Schedule, people []*person, now, latest time.Time) (shift schedule.Shift, turn int, found bool) {
	for i, o := range s.Overrides {
		if !now.Before(o.Start) && now.Before(o.End) {
			return schedule.Shift{Participant: o.Participant, Layer: -1, Override: i}, 0, true
		}
	}
	for i := len(people) - 1; i >= 0; i-- {
		if p := people[i]; p.turns > 0 && inWindow(p.layer, latest) {
			n := (p.turns - 1) % len(p.layer.Participants)
			return schedule.Shift{Participant: p.layer.Participants[n], Layer: i, Override: -1}, p.turns, true
		}
	}
	return schedule.Shift{}, 0, false
}

// inWindow looks for a day whose window has begun and not ended. It goes by
// the latest time that the clock has shown, so that an hour which comes twice
// neither opens nor closes a window again.
func inWindow(l schedule.Layer, latest time.Time) bool {
	today := latest.Truncate(24 * time.Hour)
	for _, w := range l.Windows {
		for _, date := range []time.Time{today, today.AddDate(0, 0, -1)} {
			begin, end := at(date, w.Start), at(date, w.End)
			if !end.After(begin) {
				end = at(date.AddDate(0, 0, 1), w.End)
			}
			if (len(w.ByDay) == 0 || slices.Contains(w.ByDay, date.Weekday())) && !latest.Before(begin) && latest.Before(end) {
				return true
			}
		}
	}
	return len(l.Windows) == 0
}

// at returns a time of a day as if that were UTC.
func at(date time.Time, t schedule.TimeOfDay) time.Time {
	return time.Date(date.Year(), date.Month(), date.Day(), t.Hour, t.Minute, 0, 0, time.UTC)
}

// person watches the clock for one layer and counts the handovers.
type person struct {
	layer schedule.Layer
	next  time.Time // the date of the next handover
	turns int       // handovers so far
}

// look makes the handover as soon as the clock shows its time or a later
// one. That gives the rules for clock changes: a skipped time is seen when
// the clock has jumped over it, and a repeated one counts only once.
func (p *person) look(clock time.Time) {
	for !clock.Before(at(p.next, p.layer.HandoverTime)) {
		p.turns++
		p.next = p.next.AddDate(0, 0, 1)
		for !p.handsOverOn(p.next) {
			p.next = p.next.AddDate(0, 0, 1)
		}
	}
}

func (p *person) handsOverOn(date time.Time) bool {
	first := day(p.layer.StartsOn)
	if p.layer.Frequency == schedule.Daily {
		days := int(date.Sub(first).Hours() / 24)
		return days%p.layer.Interval == 0 && (len(p.layer.ByDay) == 0 || slices.Contains(p.layer.ByDay, date.Weekday()))
	}
	weeks := int(monday(date).Sub(monday(first)).Hours() / 24 / 7)
	if weeks%p.layer.Interval != 0 {
		return false
	}
	if len(p.layer.ByDay) == 0 {
		return date.Weekday() == first.Weekday()
	}
	return slices.Contains(p.layer.ByDay, date.Weekday())
}

// day returns a date as midnight in UTC, where every day has 24 hours.
func day(d schedule.Date) time.Time {
	return time.Date(d.Year, d.Month, d.Day, 0, 0, 0, 0, time.UTC)
}

func monday(date time.Time) time.Time {
	for date.Weekday() != time.Monday {
		date = date.AddDate(0, 0, -1)
	}
	return date
}
