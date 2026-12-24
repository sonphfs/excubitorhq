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

func TestShiftsAgreeWithTheTables(t *testing.T) {
	scheduletest.CheckTables(t, func(s schedule.Schedule, from, to time.Time) []schedule.Shift {
		shifts, err := schedule.Shifts(s, from, to)
		if err != nil {
			t.Error(err)
		}
		return shifts
	})
}

func TestShiftsAgreeWithTheReference(t *testing.T) {
	t.Parallel()
	scheduletest.Check(t, 300, func(c scheduletest.Case) error {
		got, err := schedule.Shifts(c.Schedule, c.From, c.To)
		if err != nil {
			return err
		}
		if want := scheduletest.Walk(c.Schedule, c.From, c.To); !slices.Equal(got, want) {
			return fmt.Errorf("got\n  %v\nwant\n  %v", got, want)
		}
		return nil
	})
}

// Who is on call must not depend on the window somebody asks for. This also
// looks years ahead, where the reference is too slow.
func TestShiftsDoNotDependOnTheWindow(t *testing.T) {
	t.Parallel()
	scheduletest.Check(t, 1000, func(c scheduletest.Case) error {
		from := c.From.AddDate(int(c.Seed%12), 0, 0)
		all, err := schedule.Shifts(c.Schedule, c.From, from.AddDate(0, 0, 90))
		if err != nil {
			return err
		}
		late, err := schedule.Shifts(c.Schedule, from, from.AddDate(0, 0, 90))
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

func TestShiftsRefuses(t *testing.T) {
	now := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	if _, err := schedule.Shifts(schedule.Schedule{TimeZone: "UTC"}, now, now.Add(time.Hour)); err == nil {
		t.Error("an invalid schedule was accepted")
	}
	s := read(t, valid)
	for _, to := range []time.Time{now, now.Add(-time.Hour)} {
		if shifts, err := schedule.Shifts(s, now, to); err != nil || len(shifts) != 0 {
			t.Errorf("an empty window: %v, %v", shifts, err)
		}
	}
}

// Samoa had no 30 December 2011. The handover of that day and the one of the
// next midnight are the same instant, and the shift between them is dropped.
func TestShiftsOnASkippedDay(t *testing.T) {
	s := read(t, `{"time_zone": "Pacific/Apia", "layers": [{"frequency": "daily", "interval": 1, "starts_on": "2011-12-28", "handover_time": "00:00", "participants": ["wed", "thu", "fri", "sat"]}]}`)
	from := time.Date(2011, 12, 28, 10, 0, 0, 0, time.UTC)
	shifts, err := schedule.Shifts(s, from, from.AddDate(0, 0, 3))
	if err != nil {
		t.Fatal(err)
	}
	var who []string
	for _, shift := range shifts {
		who = append(who, shift.Participant)
	}
	if !slices.Equal(who, []string{"wed", "thu", "sat"}) || !slices.Equal(shifts, scheduletest.Walk(s, from, from.AddDate(0, 0, 3))) {
		t.Errorf("on call were %v", shifts)
	}
}

// Time.ZoneBounds of Go 1.26 returns a change in the past on this day, which
// made the first version of the calculator run forever. Go 1.27.5 does not.
func TestShiftsOnTheLastDayOfALeapYear(t *testing.T) {
	s := read(t, `{"time_zone": "Europe/Berlin", "layers": [{"frequency": "daily", "interval": 1, "starts_on": "2028-12-30", "handover_time": "09:00", "participants": ["ann", "bob"]}]}`)
	from := time.Date(2028, 12, 29, 0, 0, 0, 0, time.UTC)
	shifts, err := schedule.Shifts(s, from, from.AddDate(0, 0, 5))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(shifts, scheduletest.Walk(s, from, from.AddDate(0, 0, 5))) || len(shifts) != 4 {
		t.Errorf("on call were %v", shifts)
	}
}

func BenchmarkShifts90Days(b *testing.B) {
	c := scheduletest.Random(1)
	for b.Loop() {
		if _, err := schedule.Shifts(c.Schedule, c.From, c.From.AddDate(0, 0, 90)); err != nil {
			b.Fatal(err)
		}
	}
}
