// SPDX-License-Identifier: Apache-2.0

package importer

import (
	"cmp"
	"fmt"
	"slices"
	"time"
)

const (
	day  = 24 * 60 // minutes
	week = 7 * day

	maxLayers = 10 // of a schedule of this project
)

// span is a part of the week in minutes since Monday 00:00.
type span struct{ from, to int }

func sinceMonday(d time.Weekday) int { return (int(d) + 6) % 7 }

// inForce returns when a layer is in force in a week, in order and without
// spans that touch.
func (l Layer) inForce() []span {
	if len(l.Windows) == 0 {
		return []span{{0, week}}
	}
	var all []span
	for _, w := range l.Windows {
		days := w.Weekdays
		if len(days) == 0 {
			days = everyDay
		}
		for _, d := range days {
			from := sinceMonday(d)*day + w.Start
			to := from + (w.End-w.Start+day-1)%day + 1
			if to > week {
				all = append(all, span{0, to - week})
				to = week
			}
			all = append(all, span{from, to})
		}
	}
	slices.SortFunc(all, func(a, b span) int { return cmp.Compare(a.from, b.from) })
	merged := all[:1]
	for _, s := range all[1:] {
		if last := &merged[len(merged)-1]; s.from <= last.to {
			last.to = max(last.to, s.to)
		} else {
			merged = append(merged, s)
		}
	}
	return merged
}

var everyDay = []time.Weekday{time.Monday, time.Tuesday, time.Wednesday, time.Thursday, time.Friday, time.Saturday, time.Sunday}

// opens tells whether a layer without an end would be in force at any time
// from one instant to another.
func (l Layer) opens(from, to time.Time) bool {
	if !to.After(from) {
		return false
	}
	if to.Sub(from) >= 7*24*time.Hour {
		return true
	}
	minute := func(t time.Time) int {
		t = t.In(l.Start.Location())
		return sinceMonday(t.Weekday())*day + t.Hour()*60 + t.Minute()
	}
	a, b := minute(from), minute(to)
	if a < b {
		return meet(l.inForce(), []span{{a, b}})
	}
	return meet(l.inForce(), []span{{a, week}, {0, b}})
}

func meet(a, b []span) bool {
	return slices.ContainsFunc(a, func(s span) bool {
		return slices.ContainsFunc(b, func(t span) bool { return s.from < t.to && t.from < s.to })
	})
}

// covers tells whether a holds all of b.
func covers(a, b []span) bool {
	return !slices.ContainsFunc(b, func(t span) bool {
		return !slices.ContainsFunc(a, func(s span) bool { return s.from <= t.from && t.to <= s.to })
	})
}

// overlap tells whether two layers can be in force at the same time.
func overlap(a, b Layer) bool {
	return (a.End.IsZero() || b.Start.Before(a.End)) && (b.End.IsZero() || a.Start.Before(b.End)) && meet(a.inForce(), b.inForce())
}

// single returns layers with one person in each turn. In a layer whose
// longest turn has three people it finds three: together they have the same
// people on call.
func single(layers []Layer) (all []Layer) {
	for _, l := range layers {
		most := 0
		for _, turn := range l.Turns {
			most = max(most, len(turn))
		}
		for i := range most {
			one := l
			one.Turns = make([][]string, len(l.Turns))
			for j, turn := range l.Turns {
				person := turn[0]
				if i < len(turn) {
					person = turn[i]
				}
				one.Turns[j] = []string{person}
			}
			all = append(all, one)
		}
	}
	return all
}

// successors returns the layers that take over from one that ends: at that
// instant on the same level, or before it on a higher one, for at least the
// same times, and with a successor of their own if they end too. One on the
// same level can also begin later, if the layer would not be in force before.
func successors(layers []Layer, i int) (found []int) {
	ends := layers[i]
	for j, l := range layers {
		inTime := l.Level == ends.Level && !l.Start.Before(ends.End) && !ends.opens(ends.End, l.Start) || l.Level > ends.Level && !l.Start.After(ends.End)
		longer := l.End.IsZero() || l.End.After(ends.End)
		if i != j && inTime && longer && covers(l.inForce(), ends.inForce()) && (l.End.IsZero() || len(successors(layers, j)) > 0) {
			found = append(found, j)
		}
	}
	return found
}

// stack puts layers in which several people can be on call into as many
// schedules as it needs, each from the lowest to the highest layer. In every
// schedule one person is on call: the one of the highest layer in force.
//
// Every schedule has all layers, so that none of them falls through to a
// lower level. Each layer is the highest of its level in one of them.
func stack(layers []Layer) (schedules [][]Layer, problem string) {
	layers = single(layers)
	if len(layers) > maxLayers {
		return nil, fmt.Sprintf("it needs %d layers, and a schedule can have %d", len(layers), maxLayers)
	}
	levels := map[int][]int{}
	for i, l := range layers {
		if !l.End.IsZero() && len(successors(layers, i)) == 0 {
			return nil, fmt.Sprintf("the rotation %s ends at %s and no other takes over, and a layer has no end here", l.label(), l.End.UTC().Format(time.RFC3339))
		}
		levels[l.Level] = append(levels[l.Level], i)
	}

	// The class of a layer is the schedule in which it comes first.
	class, classes := make([]int, len(layers)), 1
	order := make([]int, 0, len(levels))
	for level, members := range levels {
		order = append(order, level)
		slices.SortStableFunc(members, func(a, b int) int { return layers[a].Start.Compare(layers[b].Start) })
		for n, i := range members {
			for slices.ContainsFunc(members[:n], func(j int) bool { return class[j] == class[i] && overlap(layers[i], layers[j]) }) {
				class[i]++
			}
			classes = max(classes, class[i]+1)
		}
	}
	slices.Sort(order)

	for s := range classes {
		var list []Layer
		for _, level := range order {
			members := slices.Clone(levels[level])
			most := 0
			for _, i := range members {
				most = max(most, class[i]+1)
			}
			first := func(i int) bool { return class[i] == s%most }
			follows := map[int]bool{}
			for _, i := range members { // in the order of their start
				if first(i) && !layers[i].End.IsZero() || follows[i] {
					for _, j := range successors(layers, i) {
						follows[j] = true
					}
				}
			}
			rank := func(i int) int {
				switch {
				case first(i) && layers[i].End.IsZero():
					return 3
				case follows[i] && !first(i):
					return 2
				case first(i):
					return 1
				}
				return 0
			}
			slices.SortStableFunc(members, func(a, b int) int { return cmp.Compare(rank(a), rank(b)) })
			for n, i := range members {
				above := members[n+1:]
				hidden := func(j int) bool {
					forever := layers[j]
					forever.End = time.Time{}
					return first(i) && overlap(layers[i], forever)
				}
				after := successors(layers, i)
				covered := layers[i].End.IsZero() || slices.ContainsFunc(after, func(j int) bool { return layers[j].Level > level || slices.Contains(above, j) })
				if slices.ContainsFunc(above, hidden) || !covered {
					return nil, "its rotations end and overlap in a way that layers without an end cannot express"
				}
				list = append(list, layers[i])
			}
		}
		schedules = append(schedules, list)
	}
	return schedules, ""
}

func (l Layer) label() string { return cmp.Or(l.Name, l.ID) }

// Hours returns the layers for turns of some hours: one for each part of the
// day if the hours divide it. The layer has the turns, and its Start is the
// first handover.
func Hours(l Layer, hours int, zone *time.Location) (layers []Layer, problem string) {
	switch {
	case hours <= 0:
		return nil, "its turns have no length"
	case hours%24 == 0:
		l.Interval = hours / 24
		return []Layer{l}, ""
	case 24%hours != 0:
		return nil, fmt.Sprintf("turns of %d hours do not divide a day", hours)
	case len(l.Windows) > 0:
		return nil, "turns of hours with a time restriction cannot be imported"
	}
	local := l.Start.In(zone)
	parts := 24 / hours
	for part := range parts {
		one := l
		one.Interval = 1
		one.Start = time.Date(local.Year(), local.Month(), local.Day(), local.Hour()+part*hours, local.Minute(), 0, 0, zone)
		from := (local.Hour()*60 + local.Minute() + part*hours*60) % day
		one.Windows = []Window{{Start: from, End: (from + hours*60) % day}}
		one.Turns = Every(l.Turns, part, parts)
		layers = append(layers, one)
	}
	return layers, ""
}

// Every returns the turns that come again and again if one starts at a turn
// and then takes each one that is step further.
func Every(turns [][]string, start, step int) (taken [][]string) {
	for i, first := start%len(turns), true; first || i != start%len(turns); i, first = (i+step)%len(turns), false {
		taken = append(taken, turns[i])
	}
	return taken
}

// Windows returns the windows for a time from one minute to another. With
// days it goes from one day of the week to another one, which can be several
// days later; without, it is on every day.
func Windows(weekly bool, fromDay time.Weekday, from int, toDay time.Weekday, to int) []Window {
	if !weekly {
		return []Window{{Start: from, End: to}}
	}
	minutes := (sinceMonday(toDay)-sinceMonday(fromDay))*day + to - from
	if minutes <= 0 {
		minutes += week
	}
	return Lasting(fromDay, from, minutes)
}

// Lasting returns the windows for a time of up to a week.
func Lasting(d time.Weekday, from, minutes int) (all []Window) {
	if minutes <= day {
		return []Window{{Weekdays: []time.Weekday{d}, Start: from, End: (from + minutes) % day}}
	}
	for minutes > 0 {
		part := min(minutes, day-from)
		all = append(all, Window{Weekdays: []time.Weekday{d}, Start: from, End: (from + part) % day})
		d, from, minutes = (d+1)%7, 0, minutes-part
	}
	return all
}
