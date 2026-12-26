// SPDX-License-Identifier: Apache-2.0

package scheduletest

import (
	"reflect"
	"testing"
	"time"

	"github.com/sonphfs/excubitorhq/internal/schedule"
)

func TestRandomIsRepeatable(t *testing.T) {
	if a, b := Random(7), Random(7); !reflect.DeepEqual(a, b) {
		t.Errorf("one seed gave %+v and %+v", a, b)
	}
	if a, b := Random(7), Random(8); reflect.DeepEqual(a.Schedule, b.Schedule) {
		t.Error("two seeds gave the same schedule")
	}
}

// The generator is only worth its name if it reaches the difficult cases.
func TestRandomCoversTheDifficultCases(t *testing.T) {
	const count = 3000
	seen := map[string]int{}
	for seed := range uint64(count) {
		c := Random(seed)
		if err := c.Schedule.Validate(); err != nil {
			t.Fatalf("seed %d: %v", seed, err)
		}
		if !c.To.After(c.From) || c.From.Second() != 0 || c.To.Second() != 0 {
			t.Fatalf("seed %d: window from %v to %v", seed, c.From, c.To)
		}
		zone, _ := c.Schedule.Location()
		seen[c.Schedule.TimeZone]++
		if len(c.Schedule.Layers) > 1 {
			seen["several layers"]++
		}
		for i, o := range c.Schedule.Overrides {
			seen["override"]++
			for _, other := range c.Schedule.Overrides[:i] {
				if o.Start.Equal(other.End) || o.End.Equal(other.Start) {
					seen["overrides that touch"]++
				}
			}
		}
		_, change := c.From.In(zone).ZoneBounds()
		var skipped, repeated bool
		for _, l := range c.Schedule.Layers {
			seen[string(l.Frequency)]++
			if l.Interval > 1 {
				seen["interval"]++
			}
			if len(l.ByDay) > 1 {
				seen["several weekdays"]++
			}
			for _, w := range l.Windows {
				seen["window"]++
				if len(w.ByDay) == 0 {
					seen["window on every day"]++
				}
				if w.Start == w.End {
					seen["window of a whole day"]++
				}
				if !at(day(l.StartsOn), w.End).After(at(day(l.StartsOn), w.Start)) {
					seen["window over midnight"]++
				}
			}
			if first := time.Date(l.StartsOn.Year, l.StartsOn.Month, l.StartsOn.Day, 23, 59, 0, 0, time.UTC); first.After(wall(c.From, zone).Add(24 * time.Hour)) {
				seen["starts inside the window"]++
			}
			if change.IsZero() || !change.Before(c.To) || l.Frequency != schedule.Daily || l.Interval > 1 || len(l.ByDay) > 0 {
				continue
			}
			before, after := wall(change.Add(-time.Second), zone).Add(time.Second), wall(change, zone)
			at := time.Date(before.Year(), before.Month(), before.Day(), l.HandoverTime.Hour, l.HandoverTime.Minute, 0, 0, time.UTC)
			skipped = skipped || !at.Before(before) && at.Before(after)
			repeated = repeated || !at.Before(after) && at.Before(before)
		}
		if skipped {
			seen["handover in a skipped hour"]++
		}
		if repeated {
			seen["handover in a repeated hour"]++
		}
	}
	want := append([]string{
		"daily", "weekly", "several layers", "interval", "several weekdays", "override", "overrides that touch",
		"window", "window on every day", "window of a whole day", "window over midnight", "starts inside the window", "handover in a skipped hour", "handover in a repeated hour",
	}, zones...)
	for _, kind := range want {
		if seen[kind] < count/100 {
			t.Errorf("%q in %d of %d cases, want at least one in a hundred", kind, seen[kind], count)
		}
	}
	t.Log(seen)
}

func TestShrinkFindsASmallCase(t *testing.T) {
	// A made-up mistake: something goes wrong with overrides of ann.
	fails := func(c Case) bool {
		for _, o := range c.Schedule.Overrides {
			if o.Participant == "override-ann" {
				return true
			}
		}
		return false
	}
	found := 0
	for seed := range uint64(200) {
		c := Random(seed)
		if !fails(c) {
			continue
		}
		found++
		before := Random(seed)
		small := Shrink(c, fails)
		s := small.Schedule
		if len(s.Overrides) != 1 || len(s.Layers) != 1 || len(s.Layers[0].Participants) != 1 || len(s.Layers[0].ByDay) != 0 || len(s.Layers[0].Windows) != 0 ||
			s.Layers[0].Interval != 1 || small.To.Sub(small.From) > time.Minute || !fails(small) {
			t.Errorf("seed %d: shrunk to %+v", seed, small)
		}
		if !reflect.DeepEqual(c, before) {
			t.Errorf("seed %d: Shrink changed its argument", seed)
		}
	}
	if found == 0 {
		t.Error("no case fails")
	}
}
