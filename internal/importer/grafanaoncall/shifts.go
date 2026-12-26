// SPDX-License-Identifier: Apache-2.0

package grafanaoncall

import (
	"fmt"
	"slices"
	"time"

	"github.com/sonphfs/excubitorhq/internal/importer"
)

const (
	day       = 24 * 60 // minutes
	localTime = "2006-01-02T15:04:05"
)

var weekdays = []string{"SU", "MO", "TU", "WE", "TH", "FR", "SA"}

// rule is how the events of a shift repeat. Each turn has the same people
// and one event or, in a week, one for each of some days.
type rule struct {
	first   time.Time // when the first event begins
	from    time.Time // nothing before it counts
	anchor  time.Time // when the turn of the first event begins
	days    int       // the length of a turn, if it has no hours
	hours   int
	offsets []int // the days of a turn on which an event begins
	lead    int   // the days from the start of the week to the first of them
	minutes int   // how long an event is
}

func (r rule) turn(n int) time.Time {
	if r.hours > 0 {
		return r.anchor.Add(time.Duration(n*r.hours) * time.Hour)
	}
	return r.anchor.AddDate(0, 0, n*r.days)
}

// at returns the number of the turn at an instant.
func (r rule) at(t time.Time) int {
	length := time.Duration(r.hours)*time.Hour + time.Duration(r.days)*24*time.Hour
	n := max(int(t.Sub(r.anchor)/length)-1, 0) // days can have 23 or 25 hours
	for !r.turn(n + 1).After(t) {
		n++
	}
	return n
}

// lasts returns the end of the last event that begins at an instant or
// before it. Only the first event of each turn, when it comes for the first
// time, is cut at that instant.
//
// Until is a local time, but Grafana OnCall compares the start of events with
// the same time in UTC.
func (r rule) lasts(until time.Time, turns int) time.Time {
	local := until
	until = time.Date(until.Year(), until.Month(), until.Day(), until.Hour(), until.Minute(), until.Second(), 0, time.UTC)
	for n := r.at(until); n >= 0; n-- {
		for _, offset := range slices.Backward(r.offsets) {
			if begin := r.turn(n).AddDate(0, 0, offset); !begin.After(until) {
				end := begin.Add(time.Duration(r.minutes) * time.Minute)
				if n < turns && end.After(local) && !begin.After(r.nextEvent(later(r.turn(n), r.first))) {
					return local
				}
				return end
			}
		}
	}
	return until
}

// rotation returns the layers for a shift that repeats. In a web schedule an
// event that has begun before the rotation is cut; in one that was made by
// the API it does not count. Replaced tells whether another shift takes over
// when this one ends.
func (l *loader) rotation(pointer string, v Shift, zone *time.Location, web, replaced bool) []importer.Layer {
	layer := importer.Layer{ID: v.ID, Name: text(v.Name), Level: value(v.Level, 0), Interval: 1, Turns: turns(v)}
	r := rule{minutes: v.Duration / 60, offsets: []int{0}}
	layer.Start = l.local(pointer+"/start", v.Start, zone)
	r.from = layer.Start
	if v.RotationStart != nil {
		r.from = l.local(pointer+"/rotation_start", *v.RotationStart, zone)
	}
	if v.Until != nil {
		layer.End = l.local(pointer+"/until", *v.Until, zone)
	}
	interval := value(v.Interval, 1)
	if interval < 1 {
		l.mistake(pointer+"/interval", "must be at least 1")
	}
	if v.Duration <= 0 {
		l.mistake(pointer+"/duration", "must be more than 0")
	}
	l.oneOf(pointer+"/frequency", text(v.Frequency), "hourly", "daily", "weekly", "monthly")
	start := text(v.WeekStart)
	if start != "" {
		l.oneOf(pointer+"/week_start", start, weekdays...)
	}
	weekStart := max(slices.Index(weekdays, start), 0)
	if start == "" && web {
		weekStart = 1 // Monday, unless the API says something else
	}
	var listed []int // days of the week, as numbers from its start
	for i, d := range list(v.ByDay) {
		l.oneOf(fmt.Sprintf("%s/by_day/%d", pointer, i), d, weekdays...)
		listed = append(listed, (slices.Index(weekdays, d)-weekStart+7)%7)
	}
	slices.Sort(listed)
	listed = slices.Compact(listed)
	position := func(t time.Time) int { return (int(t.Weekday()) - weekStart + 7) % 7 }

	problem := ""
	switch {
	case len(l.mistakes) > 0:
		return nil
	case len(list(v.ByMonth)) > 0 || len(list(v.ByMonthday)) > 0 || *v.Frequency == "monthly":
		problem = "a rotation by the month cannot be imported"
	case v.Duration%60 != 0:
		problem = "its events do not last whole minutes"
	case *v.Frequency == "hourly":
		problem = r.hourly(&layer, interval, listed)
	case *v.Frequency == "weekly":
		skipped := 0
		if r.first = layer.Start; v.Type == "rolling_users" {
			r.first, skipped = r.firstOfWeeks(layer.Start, interval, listed, position, web)
		}
		if len(listed) == 0 {
			listed = []int{position(r.first)}
		}
		layer.Turns = further(layer.Turns, skipped)
		problem = r.weekly(&layer, interval, listed, position)
	case len(listed) > 0 && (len(listed) < 7 || r.minutes > day):
		return l.listedDays(r, layer, interval, listed, position, web, replaced)
	default:
		problem = r.daily(&layer, interval)
	}
	unlisted := v.Type != "rolling_users" && len(listed) > 0 && !slices.Contains(listed, position(layer.Start))
	if ends := layer.Start.Add(time.Duration(r.minutes) * time.Minute); problem == "" && unlisted && ends.After(l.model.CapturedAt) {
		problem = "it begins after the export on a day that is not in the rotation, and Grafana OnCall counts that day once"
	}
	if layer.Problem = problem; problem != "" {
		return []importer.Layer{layer}
	}
	if !web && (v.Type != "rolling_users" || r.days%7 == 0 && layer.Weekly) {
		r.from = r.first
	}
	if _, offset := layer.Start.Zone(); !web && len(layer.Turns) > 1 && r.hours > 0 && r.hours*3600 < offset {
		l.report().Change("on_call_shift", layer.Name, layer.ID, missingTurn)
	}
	return l.begin(r, layer, zone, web, replaced)
}

const (
	missingTurn = "in the source some of its turns have nobody, because of a fault there in time zones ahead of UTC. Here they have their people"
	gaps        = "its events are shorter than its turns, so in some turns nobody is on call at times, which a rotation here cannot express"
	overlap     = "its events are longer than its turns, so the people of two turns are on call at once"
)

func (r *rule) hourly(layer *importer.Layer, interval int, listed []int) (problem string) {
	r.first, r.anchor, r.hours = layer.Start, layer.Start, interval
	switch {
	case len(listed) > 0:
		return "turns of hours on some days only cannot be imported"
	case r.minutes < interval*60:
		return gaps
	case r.minutes > interval*60:
		return overlap
	}
	return ""
}

func (r *rule) daily(layer *importer.Layer, interval int) (problem string) {
	r.first, r.anchor, r.days = layer.Start, layer.Start, interval
	layer.Interval = interval
	switch {
	case r.minutes > interval*day:
		return overlap
	case r.minutes < interval*day && interval > 1:
		return gaps
	case r.minutes < day:
		from := minuteOf(layer.Start)
		layer.Windows = []importer.Window{{Start: from, End: (from + r.minutes) % day}}
	}
	return ""
}

func minuteOf(t time.Time) int { return t.Hour()*60 + t.Minute() }

// firstOfWeeks returns the first event of a weekly rotation that counts, and
// how many turns are over by then. It does what Grafana OnCall does, also
// where that is a surprise: a week whose events are all too early still
// takes a turn, and moves the events after it to the first day of the week
// if the shift names no days.
func (r *rule) firstOfWeeks(start time.Time, interval int, listed []int, position func(time.Time) int, web bool) (first time.Time, turns int) {
	counts := func(begin time.Time) bool {
		return !begin.Before(r.from) || web && begin.Add(time.Duration(r.minutes)*time.Minute).After(r.from)
	}
	// inWeek returns the first event from a day to the end of its week.
	inWeek := func(from time.Time, days []int) time.Time {
		at := position(from)
		for _, d := range days {
			if begin := from.AddDate(0, 0, d-at); d >= at && counts(begin) {
				return begin
			}
		}
		return from
	}
	first = start
	if !r.from.Equal(start) && !counts(start) {
		first = inWeek(start, listed)
	}
	if at := position(first); len(listed) > 0 && !slices.Contains(listed, at) {
		first = first.AddDate(0, 0, (listed[0]-at+7)%7)
	}
	for ; !counts(first); turns++ {
		days := listed
		if len(days) == 0 {
			days = []int{position(first)}
		}
		first = inWeek(first.AddDate(0, 0, 7*interval-position(first)), days)
	}
	return first, turns
}

// further returns the turns from a later one on.
func further(turns [][]string, n int) [][]string {
	if len(turns) == 0 {
		return turns
	}
	n %= len(turns)
	return append(slices.Clone(turns[n:]), turns[:n]...)
}

func (r *rule) weekly(layer *importer.Layer, interval int, listed []int, position func(time.Time) int) (problem string) {
	r.anchor = r.first.AddDate(0, 0, listed[0]-position(r.first))
	r.days, r.lead = 7*interval, listed[0]
	layer.Weekly, layer.Interval = true, interval
	r.offsets = nil
	for _, d := range listed {
		r.offsets = append(r.offsets, d-listed[0])
	}
	last := r.offsets[len(r.offsets)-1]
	whole := len(listed) == 1 && r.minutes == 7*day*interval || len(listed) == 7 && interval == 1 && r.minutes == day
	switch {
	case whole:
		return ""
	case last*day+r.minutes > 7*day*interval:
		return overlap
	case interval > 1:
		return gaps
	}
	layer.Windows = windows(r.anchor, r.offsets, r.minutes)
	return ""
}

func windows(anchor time.Time, offsets []int, minutes int) (all []importer.Window) {
	from := minuteOf(anchor)
	if minutes <= day {
		one := importer.Window{Start: from, End: (from + minutes) % day}
		for _, d := range offsets {
			one.Weekdays = append(one.Weekdays, (anchor.Weekday()+time.Weekday(d))%7)
		}
		return []importer.Window{one}
	}
	for _, d := range offsets {
		all = append(all, importer.Lasting((anchor.Weekday()+time.Weekday(d))%7, from, minutes)...)
	}
	return all
}

// listedDays returns the layers for a daily rotation in which only some days
// count: the people change from one of these days to the next. That is one
// weekly layer for each of the days.
func (l *loader) listedDays(r rule, layer importer.Layer, interval int, listed []int, position func(time.Time) int, web, replaced bool) []importer.Layer {
	give := func(problem string) []importer.Layer {
		layer.Problem = problem
		return []importer.Layer{layer}
	}
	if len(layer.Turns) == 0 {
		return []importer.Layer{layer}
	}
	r.first = layer.Start
	if at := position(r.first); !slices.Contains(listed, at) {
		r.first = r.first.AddDate(0, 0, (listed[0]-at+7)%7)
	}
	late := web && r.from.After(r.first) && r.from.After(l.model.CapturedAt)
	starts := []time.Time{r.first}
	for len(starts) < len(listed) {
		next := starts[len(starts)-1].AddDate(0, 0, 1)
		for !slices.Contains(listed, position(next)) {
			next = next.AddDate(0, 0, 1)
		}
		starts = append(starts, next)
	}
	for i, d := range listed {
		if next := listed[(i+1)%len(listed)]; (next-d+6)%7+1 < (r.minutes+day-1)/day {
			return give(overlap)
		}
	}
	// The end is that of the last event on any of the days.
	r.anchor, r.days, r.offsets = r.first, 7, nil
	for _, s := range starts {
		r.offsets = append(r.offsets, (int(s.Weekday())-int(r.first.Weekday())+7)%7)
	}
	l.end(r, &layer, len(layer.Turns)*interval*7, replaced)
	if len(layer.Turns) == 1 {
		if interval > 1 {
			return give(gaps)
		}
		layer.Weekly, layer.Start, layer.Windows = true, r.first, windows(r.first, r.offsets, r.minutes)
		if late {
			layer.Start = r.from
		}
		return []importer.Layer{layer}
	}
	if late {
		return give("it begins after the export and in the middle of a round, which cannot be imported")
	}
	var layers []importer.Layer
	for p, s := range starts {
		one := layer
		one.Weekly, one.Interval, one.Start, one.Turns = true, 1, s, nil
		one.Windows = windows(s, []int{0}, r.minutes)
		round := len(layer.Turns) * interval // events until the same people come again
		for week := 0; week == 0 || (week*len(starts))%round != 0; week++ {
			one.Turns = append(one.Turns, layer.Turns[(week*len(starts)+p)/interval%len(layer.Turns)])
		}
		layers = append(layers, one)
	}
	return layers
}

// end sets the end of a layer to that of its last event. After an edit of a
// rotation in Grafana OnCall, the person of the old one stays on call as well
// until then. That is not what the edit was for, and would need a second
// schedule here for all time.
func (l *loader) end(r rule, layer *importer.Layer, round int, replaced bool) {
	if layer.End.IsZero() {
		return
	}
	last := r.lasts(layer.End, round)
	switch {
	case !replaced || last.Before(layer.End):
		layer.End = last
	case last.After(layer.End) && last.After(l.model.CapturedAt):
		l.report().Change("on_call_shift", layer.Name, layer.ID, fmt.Sprintf("another rotation replaces it, and here nobody of it is on call after that. In the source its last person stays on call as well from %s to %s",
			layer.End.UTC().Format(time.RFC3339), last.UTC().Format(time.RFC3339)))
	}
}

// begin places the turns of a layer in time. It becomes two if it begins
// after the export in the middle of a turn.
func (l *loader) begin(r rule, layer importer.Layer, zone *time.Location, web, replaced bool) []importer.Layer {
	if len(layer.Turns) == 0 {
		return []importer.Layer{layer}
	}
	if n := r.at(layer.End) + 1; !layer.End.IsZero() && layer.Weekly && n < len(layer.Turns) &&
		r.turn(n).After(l.model.CapturedAt) && !r.turn(n).AddDate(0, 0, -r.lead).After(layer.End) {
		layer.Problem = "it ends in its first round and before the first event of a week. Grafana OnCall then puts somebody on call on a day that is not in the rotation"
		return []importer.Layer{layer}
	}
	l.end(r, &layer, len(layer.Turns), replaced)
	from := r.first
	if r.from.After(from) {
		from = r.from
	}
	if !web {
		from = r.nextEvent(from)
	}
	n := r.at(from)
	layer.Start = r.turn(n)
	layer.Turns = further(layer.Turns, n)
	// The first turn in the list is that of the first event.
	early := slices.ContainsFunc(r.offsets, func(d int) bool { return layer.Start.AddDate(0, 0, d).Before(from) })
	var layers []importer.Layer
	if from.After(l.model.CapturedAt) && early {
		part := layer
		part.Weekly, part.Interval, part.Start, part.End, part.Turns = false, 1, from, r.turn(n+1), layer.Turns[:1]
		if !layer.End.IsZero() && !layer.End.After(part.End) {
			part.End = layer.End
			return []importer.Layer{part}
		}
		layers = append(layers, part)
		layer.Start = r.turn(n + 1)
		layer.Turns = further(layer.Turns, 1)
	}
	if r.hours == 0 {
		return append(layers, layer)
	}
	parts, problem := importer.Hours(layer, r.hours, zone)
	if problem != "" {
		layer.Problem = problem
		return []importer.Layer{layer}
	}
	return append(layers, parts...)
}

func later(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}

func (r rule) nextEvent(from time.Time) time.Time {
	for n := r.at(from); ; n++ {
		for _, d := range r.offsets {
			if begin := r.turn(n).AddDate(0, 0, d); !begin.Before(from) {
				return begin
			}
		}
	}
}

// turns returns the people of each turn, from the first one.
func turns(v Shift) [][]string {
	if v.Type != "rolling_users" {
		if users := list(v.Users); len(users) > 0 {
			return [][]string{users}
		}
		return nil
	}
	all := list(v.RollingUsers)
	if i := value(v.StartIndex, 0); i > 0 && i < len(all) {
		return further(all, i)
	}
	return all
}
