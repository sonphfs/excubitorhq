// SPDX-License-Identifier: Apache-2.0

package schedule

import (
	"slices"
	"time"
)

// Shift is a period in which one person is on call for a schedule. A period
// that an override interrupts is two shifts.
type Shift struct {
	Participant string
	Start       time.Time // in UTC
	End         time.Time // in UTC, not part of the shift
	Layer       int       // index in Schedule.Layers, or -1 for an override
	Override    int       // index in Schedule.Overrides, or -1 for a rotation
}

// Shifts returns who is on call from one instant to another, in order. The
// first and the last shift are cut off at the two ends. Time without a shift
// is time without anybody on call.
func Shifts(s Schedule, from, to time.Time) ([]Shift, error) {
	if err := s.Validate(); err != nil {
		return nil, err
	}
	zone, err := s.Location()
	if err != nil {
		return nil, err
	}
	overrides := make([]Shift, 0, len(s.Overrides))
	for i, o := range s.Overrides {
		overrides = append(overrides, Shift{Participant: o.Participant, Start: o.Start.UTC(), End: o.End.UTC(), Layer: -1, Override: i})
	}
	slices.SortFunc(overrides, byStart)

	var shifts []Shift
	add := func(shift Shift) {
		shift.Start, shift.End = later(shift.Start, from.UTC()), earlier(shift.End, to.UTC())
		if shift.Start.Before(shift.End) {
			shifts = append(shifts, shift)
		}
	}
	for _, o := range overrides {
		add(o)
	}
	// A layer is in force from its first handover until that of a layer
	// above it.
	end := to
	for i := len(s.Layers) - 1; i >= 0; i-- {
		r := newRotation(s.Layers[i], zone)
		for k := r.at(from); r.handover(k).Before(end); k++ {
			shift := Shift{Participant: r.participant(k), Start: r.handover(k), Layer: i, Override: -1}
			shiftEnd := earlier(r.handover(k+1), end)
			for _, o := range overrides {
				if o.End.After(shift.Start) && o.Start.Before(shiftEnd) {
					shift.End = o.Start
					add(shift)
					shift.Start = o.End
				}
			}
			shift.End = shiftEnd
			add(shift)
		}
		end = earlier(end, r.handover(0))
	}
	slices.SortFunc(shifts, byStart)
	return shifts, nil
}

// rotation finds the handovers of a layer without walking through all of
// them. Their dates repeat after a number of days.
type rotation struct {
	layer  Layer
	zone   *time.Location
	first  time.Time // the date of the first handover, as midnight in UTC
	period int       // in days
	days   []int     // the days of a period with a handover, counted from first
}

func newRotation(l Layer, zone *time.Location) rotation {
	r := rotation{layer: l, zone: zone, first: time.Date(l.StartsOn.Year, l.StartsOn.Month, l.StartsOn.Day, 0, 0, 0, 0, time.UTC)}
	switch {
	case l.Frequency == Weekly:
		r.period = 7 * l.Interval
		weekdays := l.ByDay
		if len(weekdays) == 0 {
			weekdays = []time.Weekday{l.StartsOn.Weekday()}
		}
		for _, weekday := range weekdays {
			day := sinceMonday(weekday) - sinceMonday(l.StartsOn.Weekday())
			if day < 0 {
				day += r.period // the first week has begun without this day
			}
			r.days = append(r.days, day)
		}
	case len(l.ByDay) > 0:
		r.period = 7 * l.Interval
		for day := 0; day < r.period; day += l.Interval {
			if slices.Contains(l.ByDay, r.first.AddDate(0, 0, day).Weekday()) {
				r.days = append(r.days, day)
			}
		}
	default:
		r.period, r.days = l.Interval, []int{0}
	}
	slices.Sort(r.days)
	r.days = slices.Compact(r.days)
	return r
}

func sinceMonday(day time.Weekday) int { return (int(day) + 6) % 7 }

// handover returns the instant of handover number k, which is 0 or more.
func (r rotation) handover(k int) time.Time {
	date := r.first.AddDate(0, 0, k/len(r.days)*r.period+r.days[k%len(r.days)])
	return instant(date.Add(time.Duration(r.layer.HandoverTime.Hour)*time.Hour+time.Duration(r.layer.HandoverTime.Minute)*time.Minute), r.zone)
}

func (r rotation) participant(k int) string {
	return r.layer.Participants[k%len(r.layer.Participants)]
}

// at returns the number of the last handover up to an instant, or 0 if there
// is none.
func (r rotation) at(when time.Time) int {
	const margin = 48 * time.Hour // more than local time differs from UTC
	days := int(when.Sub(r.first.Add(margin)) / (24 * time.Hour))
	k := max(0, days/r.period*len(r.days))
	for !r.handover(k + 1).After(when) {
		k++
	}
	return k
}

// instant returns the first instant at which a clock in the zone shows the
// local time or a later one. So a time that the clock skips becomes the
// moment of the change, and of a time that comes twice it is the first
// (design correction D11). time.Date does not promise either, and
// Time.ZoneBounds of Go 1.26 is wrong on 31 December of a leap year.
func instant(local time.Time, zone *time.Location) time.Time {
	offset := func(at time.Time) time.Duration {
		_, seconds := at.In(zone).Zone()
		return time.Duration(seconds) * time.Second
	}
	// The clock changes at most once between these two.
	before, after := local.Add(-24*time.Hour), local.Add(24*time.Hour)
	old := offset(before)
	for _, o := range []time.Duration{old, offset(after)} {
		if at := local.Add(-o); offset(at) == o {
			return at
		}
	}
	for after.Sub(before) > time.Second {
		middle := before.Add(after.Sub(before) / 2).Truncate(time.Second)
		if offset(middle) == old {
			before = middle
		} else {
			after = middle
		}
	}
	return after
}

func byStart(a, b Shift) int { return a.Start.Compare(b.Start) }

func earlier(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}
	return b
}

func later(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}
