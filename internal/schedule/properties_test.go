// SPDX-License-Identifier: Apache-2.0

package schedule_test

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/sonphfs/excubitorhq/internal/schedule"
	"github.com/sonphfs/excubitorhq/internal/schedule/scheduletest"
)

// cases is how many random schedules each invariant holds for (EXC-381).
const cases = 10_000

// who returns the shift at an instant, or one without a participant.
func who(shifts []schedule.Shift, at time.Time) schedule.Shift {
	for _, s := range shifts {
		if !at.Before(s.Start) && at.Before(s.End) {
			return s
		}
	}
	return schedule.Shift{}
}

// changes returns the first instant and every later one at which one of some
// lists of shifts changes. Between two of them nothing does.
func changes(c scheduletest.Case, lists ...[]schedule.Shift) []time.Time {
	at := []time.Time{c.From}
	for _, shifts := range lists {
		for _, s := range shifts {
			at = append(at, s.Start, s.End)
		}
	}
	slices.SortFunc(at, time.Time.Compare)
	at = slices.CompactFunc(at, time.Time.Equal)
	return slices.DeleteFunc(at, func(t time.Time) bool { return !t.Before(c.To) })
}

// only returns the shifts of a schedule that has nothing but one layer.
func only(c scheduletest.Case, layer int) ([]schedule.Shift, error) {
	return schedule.Shifts(schedule.Schedule{TimeZone: c.Schedule.TimeZone, Layers: c.Schedule.Layers[layer : layer+1]}, c.From, c.To)
}

// Invariant 1: at most one person is on call at a time.
func TestInvariantOnePersonAtATime(t *testing.T) {
	t.Parallel()
	scheduletest.Check(t, cases, func(c scheduletest.Case) error {
		shifts, err := schedule.Shifts(c.Schedule, c.From, c.To)
		if err != nil {
			return err
		}
		end := c.From
		for _, s := range shifts {
			if s.Start.Before(end) || !s.End.After(s.Start) || s.End.After(c.To) || s.Participant == "" {
				return fmt.Errorf("%v begins before %v, is empty or ends after %v", s, end, c.To)
			}
			end = s.End
		}
		return nil
	})
}

// Invariant 2: an override always wins over the layers (also EXC-383), and
// has no effect outside of its time.
func TestInvariantAnOverrideWins(t *testing.T) {
	t.Parallel()
	scheduletest.Check(t, cases, func(c scheduletest.Case) error {
		shifts, err := schedule.Shifts(c.Schedule, c.From, c.To)
		if err != nil {
			return err
		}
		without := c.Schedule
		without.Overrides = nil
		rotations, err := schedule.Shifts(without, c.From, c.To)
		if err != nil {
			return err
		}
		var overrides []schedule.Shift
		for i, o := range c.Schedule.Overrides {
			overrides = append(overrides, schedule.Shift{Participant: o.Participant, Layer: -1, Override: i, Start: o.Start, End: o.End})
		}
		for _, at := range changes(c, shifts, rotations, overrides) {
			if at.Before(c.From) {
				continue
			}
			want := who(rotations, at)
			if o := who(overrides, at); o.Participant != "" {
				want = o
			}
			if got := who(shifts, at); got.Participant != want.Participant || got.Layer != want.Layer || got.Override != want.Override {
				return fmt.Errorf("at %v: %v, want %v", at, got, want)
			}
		}
		return nil
	})
}

// Invariant 3: the highest layer that is in force decides. Nobody is on call
// only if no layer is in force.
func TestInvariantTheHighestLayerDecides(t *testing.T) {
	t.Parallel()
	scheduletest.Check(t, cases, func(c scheduletest.Case) error {
		c.Schedule.Overrides = nil
		shifts, err := schedule.Shifts(c.Schedule, c.From, c.To)
		if err != nil {
			return err
		}
		alone := make([][]schedule.Shift, len(c.Schedule.Layers))
		for i := range alone {
			if alone[i], err = only(c, i); err != nil {
				return err
			}
		}
		for _, at := range changes(c, append(alone, shifts)...) {
			var want schedule.Shift
			for i, layer := range alone {
				if s := who(layer, at); s.Participant != "" {
					want = s
					want.Layer = i
				}
			}
			if got := who(shifts, at); got.Participant != want.Participant || got.Layer != want.Layer {
				return fmt.Errorf("at %v: %v, want %v", at, got, want)
			}
		}
		return nil
	})
}

// Invariant 4: the participants of a rotation take turns in their order,
// without a break, and change when the clock on the wall reaches the time of
// the handover.
func TestInvariantTheParticipantsTakeTurns(t *testing.T) {
	t.Parallel()
	scheduletest.Check(t, cases, func(c scheduletest.Case) error {
		zone, err := c.Schedule.Location()
		if err != nil {
			return err
		}
		for i := range c.Schedule.Layers {
			c.Schedule.Layers = slices.Clone(c.Schedule.Layers)
			c.Schedule.Layers[i].Windows = nil
			shifts, err := only(c, i)
			if err != nil {
				return err
			}
			layer := c.Schedule.Layers[i]
			people := layer.Participants
			inOrder := func(first int) bool {
				for k, s := range shifts {
					if s.Participant != people[(first+k)%len(people)] {
						return false
					}
				}
				return true
			}
			first := 0
			for first < len(people) && !inOrder(first) {
				first++
			}
			if first == len(people) {
				return fmt.Errorf("layer %d is not in the order %v: %v", i, people, shifts)
			}
			for k, s := range shifts {
				if k > 0 && !s.Start.Equal(shifts[k-1].End) {
					return fmt.Errorf("layer %d has a break before %v", i, s)
				}
				if k == 0 && s.Start.Equal(c.From) {
					continue // cut off
				}
				now, before := s.Start.In(zone), s.Start.Add(-time.Minute).In(zone)
				if clock(now) != layer.HandoverTime && !skipped(before, now, layer.HandoverTime) {
					return fmt.Errorf("layer %d hands over at %v, want %v", i, now, layer.HandoverTime)
				}
			}
		}
		return nil
	})
}

func clock(at time.Time) schedule.TimeOfDay {
	return schedule.TimeOfDay{Hour: at.Hour(), Minute: at.Minute()}
}

// skipped says whether the clock jumps over a time from one minute to the
// next, where before is the last minute of the old offset.
func skipped(before, now time.Time, t schedule.TimeOfDay) bool {
	minutes := func(t schedule.TimeOfDay) int { return t.Hour*60 + t.Minute }
	from, to, at := minutes(clock(before)), minutes(clock(now)), minutes(t)
	if to < from { // over midnight
		return at > from || at < to
	}
	return at > from && at < to
}

// Invariant 5: who is on call does not depend on the time that somebody asks
// for. This also looks years ahead, where the reference is too slow.
func TestInvariantTheAnswerDoesNotDependOnTheQuestion(t *testing.T) {
	t.Parallel()
	scheduletest.Check(t, cases, func(c scheduletest.Case) error {
		years := 0
		if c.Seed%100 == 0 {
			years = int(c.Seed / 100 % 12)
		}
		from := c.From.AddDate(years, 0, int(c.Seed%7))
		all, err := schedule.Shifts(c.Schedule, c.From, from.AddDate(0, 0, 20))
		if err != nil {
			return err
		}
		late, err := schedule.Shifts(c.Schedule, from, from.AddDate(0, 0, 20))
		if err != nil {
			return err
		}
		all = slices.DeleteFunc(all, func(s schedule.Shift) bool { return !s.End.After(from) })
		if len(all) > 0 && all[0].Start.Before(from) {
			all[0].Start = from
		}
		if !slices.Equal(all, late) {
			return fmt.Errorf("from the beginning\n  %v\nfrom %v\n  %v", all, from, late)
		}
		return nil
	})
}
