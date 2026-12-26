// SPDX-License-Identifier: Apache-2.0

package schedule_test

import (
	"math/rand/v2"
	"testing"
	"time"

	"github.com/sonphfs/excubitorhq/internal/schedule"
)

var weekdays = []time.Weekday{time.Monday, time.Tuesday, time.Wednesday, time.Thursday, time.Friday}

func TestTheNextWorkingHours(t *testing.T) {
	t.Parallel()
	office := []schedule.Window{{ByDay: weekdays, Start: schedule.TimeOfDay{Hour: 9}, End: schedule.TimeOfDay{Hour: 17, Minute: 30}}}
	for name, test := range map[string]struct {
		zone     string
		windows  []schedule.Window
		at, want string // want is empty for no hours at all
	}{
		"during the hours":          {"Europe/Berlin", office, "2027-01-13T10:00:00Z", "2027-01-13T10:00:00Z"},
		"the first instant":         {"Europe/Berlin", office, "2027-01-13T08:00:00Z", "2027-01-13T08:00:00Z"},
		"just before":               {"Europe/Berlin", office, "2027-01-13T07:59:59Z", "2027-01-13T08:00:00Z"},
		"the end is outside":        {"Europe/Berlin", office, "2027-01-13T16:30:00Z", "2027-01-14T08:00:00Z"},
		"over the weekend":          {"Europe/Berlin", office, "2027-01-15T20:00:00Z", "2027-01-18T08:00:00Z"},
		"another zone":              {"Asia/Ho_Chi_Minh", office, "2027-01-13T10:31:00Z", "2027-01-14T02:00:00Z"},
		"after the spring change":   {"Europe/Berlin", office, "2027-03-27T12:00:00Z", "2027-03-29T07:00:00Z"},
		"after the autumn change":   {"Europe/Berlin", office, "2027-10-30T12:00:00Z", "2027-11-01T08:00:00Z"},
		"a window over midnight":    {"UTC", []schedule.Window{{ByDay: []time.Weekday{time.Monday}, Start: schedule.TimeOfDay{Hour: 22}, End: schedule.TimeOfDay{Hour: 6}}}, "2027-01-12T05:00:00Z", "2027-01-12T05:00:00Z"},
		"a window that is skipped":  {"Europe/Berlin", []schedule.Window{{ByDay: []time.Weekday{time.Sunday}, Start: schedule.TimeOfDay{Hour: 2}, End: schedule.TimeOfDay{Hour: 2, Minute: 30}}}, "2027-03-27T12:00:00Z", "2027-04-04T00:00:00Z"},
		"the whole day":             {"UTC", []schedule.Window{{}}, "2027-01-16T23:59:59Z", "2027-01-16T23:59:59Z"},
		"without windows, any time": {"UTC", nil, "2027-01-16T03:00:00Z", "2027-01-16T03:00:00Z"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			at, err := time.Parse(time.RFC3339, test.at)
			if err != nil {
				t.Fatal(err)
			}
			next, err := schedule.Hours{TimeZone: test.zone, Windows: test.windows}.Next(at)
			if err != nil || next.Format(time.RFC3339) != test.want {
				t.Errorf("got %s, %v; want %s", next.Format(time.RFC3339), err, test.want)
			}
		})
	}
	if _, err := (schedule.Hours{TimeZone: "Nowhere"}).Next(time.Time{}); err == nil {
		t.Error("an unknown time zone is accepted")
	}
}

// The clock on the wall decides, minute by minute.
func TestWorkingHoursAgreeWithTheClockOnTheWall(t *testing.T) {
	t.Parallel()
	seed := rand.Uint64()                    //nolint:gosec // test data
	random := rand.New(rand.NewPCG(seed, 0)) //nolint:gosec // test data
	for range 200 {
		zones := []string{"Europe/Berlin", "America/New_York", "Asia/Ho_Chi_Minh", "UTC"}
		// Outside of the hour that a change repeats or skips.
		from, to := 4+random.IntN(8), 13+random.IntN(10)
		hours := schedule.Hours{TimeZone: zones[random.IntN(len(zones))], Windows: []schedule.Window{
			{ByDay: weekdays, Start: schedule.TimeOfDay{Hour: from}, End: schedule.TimeOfDay{Hour: to}},
		}}
		zone, err := schedule.Zone(hours.TimeZone)
		if err != nil {
			t.Fatal(err)
		}
		open := func(at time.Time) bool {
			local := at.In(zone)
			return local.Weekday() != time.Saturday && local.Weekday() != time.Sunday && local.Hour() >= from && local.Hour() < to
		}
		at := time.Date(2027, 1, 1, 0, random.IntN(365*24*60), 0, 0, time.UTC)
		want := at
		for !open(want) {
			want = want.Add(time.Minute)
		}
		if next, err := hours.Next(at); err != nil || !next.Equal(want) {
			t.Fatalf("seed %d: after %s come the hours %d to %d in %s at %s, %v; want %s", seed, at, from, to, hours.TimeZone, next, err, want)
		}
	}
}
