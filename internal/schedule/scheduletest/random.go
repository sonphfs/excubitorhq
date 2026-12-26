// SPDX-License-Identifier: Apache-2.0

// Package scheduletest finds mistakes in the calculation of schedules. It
// makes random schedules and shrinks one that fails (backlog task EXC-127).
package scheduletest

import (
	"math/rand/v2"
	"slices"
	"time"

	"github.com/sonphfs/excubitorhq/internal/schedule"
)

// zones are chosen for their clock changes. Not every kind is common, and
// the rare ones are where calculators go wrong.
var zones = []string{
	"America/New_York", "Europe/Berlin", // the usual kind: one hour at night
	"Europe/Dublin",                   // the time zone data calls winter the exception
	"America/St_Johns", "Asia/Tehran", // half an hour off; Tehran stopped in 2022
	"Australia/Sydney", "America/Santiago", // the south; Santiago changes at midnight
	"Australia/Lord_Howe",                       // changes by 30 minutes
	"Pacific/Chatham",                           // 45 minutes off, changes at 02:45
	"Africa/Casablanca",                         // clocks go back for Ramadan
	"America/Havana",                            // midnight happens twice, or not at all
	"Asia/Ho_Chi_Minh", "Asia/Kathmandu", "UTC", // no changes
}

// Case is a schedule and the window to look at. All instants are full
// minutes.
type Case struct {
	Seed     uint64            `json:"seed"`
	Schedule schedule.Schedule `json:"schedule"`
	From     time.Time         `json:"from"`
	To       time.Time         `json:"to"`
}

// Random returns the case of a seed. The same seed always gives the same
// case, as long as the time zone data is the same.
func Random(seed uint64) Case {
	r := rand.New(rand.NewPCG(seed, 0)) //nolint:gosec // not a secret
	zone := pick(r, zones)
	location, err := schedule.Schedule{TimeZone: zone}.Location()
	if err != nil {
		panic(err)
	}
	// Most windows are around a clock change.
	center := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC).Add(minutes(r, 2*365*24*60))
	if _, change := center.In(location).ZoneBounds(); !change.IsZero() && r.IntN(4) > 0 {
		center = change.UTC()
	}
	c := Case{Seed: seed, Schedule: schedule.Schedule{TimeZone: zone}}
	c.From = center.Add(-minutes(r, 20*24*60))
	c.To = center.Add(time.Minute + minutes(r, 20*24*60))

	for range 1 + r.IntN(3) {
		c.Schedule.Layers = append(c.Schedule.Layers, layer(r, center.In(location), c.From))
	}
	at := c.From.Add(-minutes(r, 3*24*60))
	for range r.IntN(5) {
		start := at.Add(minutes(r, 5*24*60))
		if r.IntN(3) == 0 {
			start = at // touches the one before
		}
		at = start.Add(time.Minute + minutes(r, 4*24*60))
		c.Schedule.Overrides = append(c.Schedule.Overrides, schedule.Override{Participant: "override-" + name(r), Start: start, End: at})
	}
	r.Shuffle(len(c.Schedule.Overrides), func(i, j int) {
		o := c.Schedule.Overrides
		o[i], o[j] = o[j], o[i]
	})
	return c
}

// layer returns a rotation that starts up to 60 days before the window, or
// inside of it. Often it hands over close to what a clock on the wall shows
// just before center, plus or minus a little: then a clock change at center
// skips or repeats the handover.
func layer(r *rand.Rand, center, from time.Time) schedule.Layer {
	start := from.In(center.Location()).AddDate(0, 0, r.IntN(75)-60)
	l := schedule.Layer{
		Frequency:    pick(r, []schedule.Frequency{schedule.Daily, schedule.Weekly}),
		Interval:     pick(r, []int{1, 1, 1, 2, 3, 5}),
		HandoverTime: schedule.TimeOfDay{Hour: r.IntN(24), Minute: pick(r, []int{0, 0, 15, 30, 45, r.IntN(60)})},
	}
	l.StartsOn.Year, l.StartsOn.Month, l.StartsOn.Day = start.Date()
	if r.IntN(4) > 0 {
		near := wall(center.Add(-time.Minute), center.Location()).Add(time.Minute - time.Hour).Add(time.Duration(r.IntN(13)) * 15 * time.Minute)
		l.HandoverTime = schedule.TimeOfDay{Hour: near.Hour(), Minute: near.Minute()}
	}
	if r.IntN(3) == 0 {
		l.ByDay = append(l.ByDay, l.StartsOn.Weekday())
		for day := time.Sunday; day <= time.Saturday; day++ {
			if day != l.ByDay[0] && r.IntN(3) == 0 {
				l.ByDay = append(l.ByDay, day)
			}
		}
	}
	for range 1 + r.IntN(4) {
		l.Participants = append(l.Participants, name(r))
	}
	if r.IntN(3) == 0 {
		for range 1 + r.IntN(3) {
			l.Windows = append(l.Windows, window(r, l.HandoverTime))
		}
	}
	return l
}

// window returns a window that often begins or ends close to the handover,
// and so close to the clock change that this is close to. One in eight has no
// end, which stands for 24 hours.
func window(r *rand.Rand, handover schedule.TimeOfDay) schedule.Window {
	near := func() schedule.TimeOfDay {
		if r.IntN(2) == 0 {
			return schedule.TimeOfDay{Hour: r.IntN(24), Minute: pick(r, []int{0, 0, 30, r.IntN(60)})}
		}
		minute := (handover.Hour*60 + handover.Minute + (r.IntN(9)-4)*15 + 24*60) % (24 * 60)
		return schedule.TimeOfDay{Hour: minute / 60, Minute: minute % 60}
	}
	w := schedule.Window{Start: near(), End: near()}
	if r.IntN(8) == 0 {
		w.End = w.Start
	}
	for day := time.Sunday; day <= time.Saturday; day++ {
		if r.IntN(3) == 0 {
			w.ByDay = append(w.ByDay, day)
		}
	}
	return w
}

// wall returns what a clock in the zone shows, as if that were UTC. Adding to
// the result never skips a time, which adding to a time in the zone does.
func wall(at time.Time, zone *time.Location) time.Time {
	_, offset := at.In(zone).Zone()
	return at.UTC().Add(time.Duration(offset) * time.Second)
}

func name(r *rand.Rand) string { return pick(r, []string{"ann", "bob", "cho", "dee", "eve"}) }

func pick[T any](r *rand.Rand, from []T) T { return from[r.IntN(len(from))] }

// minutes returns a duration of 0 to n-1 minutes.
func minutes(r *rand.Rand, n int) time.Duration { return time.Duration(r.IntN(n)) * time.Minute }

// Shrink returns the smallest case it can find for which fails still returns
// true. It must be true for c.
func Shrink(c Case, fails func(Case) bool) Case {
	for {
		next, found := smaller(c, fails)
		if !found {
			return c
		}
		c = next
	}
}

func smaller(c Case, fails func(Case) bool) (Case, bool) {
	var candidates []Case
	add := func(change func(*Case)) {
		next := c
		next.Schedule.Overrides = slices.Clone(c.Schedule.Overrides)
		next.Schedule.Layers = slices.Clone(c.Schedule.Layers)
		change(&next)
		candidates = append(candidates, next)
	}
	for i := range c.Schedule.Overrides {
		add(func(n *Case) { n.Schedule.Overrides = slices.Delete(n.Schedule.Overrides, i, i+1) })
	}
	for i, l := range c.Schedule.Layers {
		if len(c.Schedule.Layers) > 1 {
			add(func(n *Case) { n.Schedule.Layers = slices.Delete(n.Schedule.Layers, i, i+1) })
		}
		if len(l.ByDay) > 0 {
			add(func(n *Case) { n.Schedule.Layers[i].ByDay = nil })
		}
		if l.Interval > 1 {
			add(func(n *Case) { n.Schedule.Layers[i].Interval = 1 })
		}
		for w := range l.Windows {
			add(func(n *Case) { n.Schedule.Layers[i].Windows = slices.Delete(slices.Clone(l.Windows), w, w+1) })
			if len(l.Windows[w].ByDay) > 0 {
				add(func(n *Case) {
					n.Schedule.Layers[i].Windows = slices.Clone(l.Windows)
					n.Schedule.Layers[i].Windows[w].ByDay = nil
				})
			}
		}
		if last := len(l.Participants) - 1; last > 0 {
			add(func(n *Case) { n.Schedule.Layers[i].Participants = slices.Clone(l.Participants[:last]) })
		}
	}
	if half := c.To.Sub(c.From).Truncate(2*time.Minute) / 2; half > 0 {
		add(func(n *Case) { n.To = n.To.Add(-half) })
		add(func(n *Case) { n.From = n.From.Add(half) })
	}
	for _, next := range candidates {
		if next.Schedule.Validate() == nil && fails(next) {
			return next, true
		}
	}
	return c, false
}
