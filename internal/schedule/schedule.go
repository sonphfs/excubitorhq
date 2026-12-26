// SPDX-License-Identifier: Apache-2.0

// Package schedule says who is on call. It works on its arguments only: no
// database, no clock (ADR-0013, docs/specs/schedule-dst.md).
package schedule

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	_ "time/tzdata" // for a host without time zone files
)

// Schedule answers "who is on call at this instant". An override comes
// first. Then the last layer decides whose rotation has begun and which is
// not outside its windows.
type Schedule struct {
	TimeZone  string     `json:"time_zone"` // IANA name; all rules are local to it
	Layers    []Layer    `json:"layers"`
	Overrides []Override `json:"overrides,omitempty"` // no two at the same time
}

// Frequency is the unit in which a rotation repeats.
type Frequency string

// The two frequencies.
const (
	Daily  Frequency = "daily"
	Weekly Frequency = "weekly"
)

// maxInterval keeps every date that a rotation needs within reach.
const maxInterval = 1000

// Layer is one rotation. Its handovers are at HandoverTime on these dates,
// counted from StartsOn, which is the first of them:
//
//	Daily    every Interval days, but only on a weekday of ByDay if it has any
//	Weekly   in every Interval-th week, which starts on Monday, on the
//	         weekdays of ByDay, or on that of StartsOn if ByDay is empty
//
// Handover number k passes the shift to participant k modulo their number.
type Layer struct {
	Frequency    Frequency      `json:"frequency"`
	Interval     int            `json:"interval"`
	ByDay        []time.Weekday `json:"by_day,omitempty"` // 0 is Sunday
	StartsOn     Date           `json:"starts_on"`
	HandoverTime TimeOfDay      `json:"handover_time"`
	Participants []string       `json:"participants"`
	Windows      []Window       `json:"windows,omitempty"` // none for all the time
}

// Window is a time of the day in which a layer is in force. It begins at
// Start on the weekdays of ByDay, or on every day if that is empty. It ends
// at the next End, which is on the day after unless End is later than Start.
// Handovers happen outside of the windows too.
type Window struct {
	ByDay []time.Weekday `json:"by_day,omitempty"` // 0 is Sunday
	Start TimeOfDay      `json:"start"`
	End   TimeOfDay      `json:"end"`
}

// Override puts one person on call from Start up to, but not including, End.
type Override struct {
	Participant string    `json:"participant"`
	Start       time.Time `json:"start"`
	End         time.Time `json:"end"`
}

// Date is a day on the calendar, without a time zone.
type Date struct {
	Year  int
	Month time.Month
	Day   int
}

// TimeOfDay is the time that a clock on the wall shows.
type TimeOfDay struct{ Hour, Minute int }

func (d Date) String() string { return fmt.Sprintf("%04d-%02d-%02d", d.Year, d.Month, d.Day) }

// Weekday returns the day of the week.
func (d Date) Weekday() time.Weekday {
	return time.Date(d.Year, d.Month, d.Day, 0, 0, 0, 0, time.UTC).Weekday()
}

// MarshalText returns the form 2027-03-14.
func (d Date) MarshalText() ([]byte, error) { return []byte(d.String()), nil }

// UnmarshalText reads the form 2027-03-14.
func (d *Date) UnmarshalText(text []byte) error {
	t, err := time.Parse(time.DateOnly, string(text))
	if err != nil {
		return fmt.Errorf("%q is not a date like 2027-03-14", text)
	}
	d.Year, d.Month, d.Day = t.Date()
	return nil
}

func (t TimeOfDay) String() string { return fmt.Sprintf("%02d:%02d", t.Hour, t.Minute) }

// MarshalText returns the form 09:30.
func (t TimeOfDay) MarshalText() ([]byte, error) { return []byte(t.String()), nil }

// UnmarshalText reads the form 09:30.
func (t *TimeOfDay) UnmarshalText(text []byte) error {
	parsed, err := time.Parse("15:04", string(text))
	if err != nil || len(text) != len("15:04") {
		return fmt.Errorf("%q is not a time like 09:30", text)
	}
	t.Hour, t.Minute = parsed.Hour(), parsed.Minute()
	return nil
}

// Location returns the time zone of the schedule.
func (s Schedule) Location() (*time.Location, error) { return Zone(s.TimeZone) }

// Zone returns the time zone with an IANA name. A fixed offset is refused,
// because it hides the clock changes that people expect.
func Zone(name string) (*time.Location, error) {
	if name != "UTC" && (!strings.Contains(name, "/") || strings.HasPrefix(name, "Etc/")) {
		return nil, fmt.Errorf("the time zone %q is not a name like Europe/Berlin", name)
	}
	location, err := time.LoadLocation(name)
	if err != nil {
		return nil, fmt.Errorf("the time zone %q is not known", name)
	}
	return location, nil
}

// Local writes a time for a reader in a zone, with the offset from UTC. An
// empty or unknown zone stands for UTC.
func Local(at time.Time, zone string) string {
	at = at.UTC()
	if location, err := Zone(zone); err == nil {
		at = at.In(location)
	}
	text := at.Format("2006-01-02 15:04:05 UTC-07:00")
	return strings.TrimSuffix(text, "+00:00")
}

// Validate returns what is wrong with the schedule, or nil.
func (s Schedule) Validate() error {
	var problems []error
	if _, err := s.Location(); err != nil {
		problems = append(problems, err)
	}
	if len(s.Layers) == 0 {
		problems = append(problems, errors.New("the schedule has no layer"))
	}
	for i, l := range s.Layers {
		for _, text := range l.problems() {
			problems = append(problems, fmt.Errorf("layer %d %s", i+1, text))
		}
	}
	for i, o := range s.Overrides {
		if o.Participant == "" {
			problems = append(problems, fmt.Errorf("override %d names nobody", i+1))
		}
		if !o.End.After(o.Start) {
			problems = append(problems, fmt.Errorf("override %d does not end after its start", i+1))
		}
		for j, other := range s.Overrides[:i] {
			if o.Start.Before(other.End) && other.Start.Before(o.End) {
				problems = append(problems, fmt.Errorf("override %d overlaps override %d", i+1, j+1))
			}
		}
	}
	return errors.Join(problems...)
}

func (l Layer) problems() (found []string) {
	if l.Frequency != Daily && l.Frequency != Weekly {
		found = append(found, fmt.Sprintf("has the frequency %q, want daily or weekly", l.Frequency))
	}
	if l.Interval < 1 || l.Interval > maxInterval {
		found = append(found, fmt.Sprintf("has the interval %d, want 1 to %d", l.Interval, maxInterval))
	}
	found = append(found, unknownDays(l.ByDay)...)
	var date Date
	if err := date.UnmarshalText([]byte(l.StartsOn.String())); err != nil {
		found = append(found, "starts on a day that does not exist")
	} else if len(l.ByDay) > 0 && !slices.Contains(l.ByDay, l.StartsOn.Weekday()) {
		found = append(found, "starts on a weekday without a handover")
	}
	if !l.HandoverTime.exists() {
		found = append(found, "has a handover time that does not exist")
	}
	for _, w := range l.Windows {
		found = append(found, unknownDays(w.ByDay)...)
		if !w.Start.exists() || !w.End.exists() {
			found = append(found, "has a window with a time that does not exist")
		}
	}
	if len(l.Participants) == 0 || slices.Contains(l.Participants, "") {
		found = append(found, "needs participants, and none without a name")
	}
	return found
}

func unknownDays(days []time.Weekday) []string {
	var found []string
	for _, day := range days {
		if day < time.Sunday || day > time.Saturday {
			found = append(found, fmt.Sprintf("has the unknown weekday %d", day))
		}
	}
	return found
}

func (t TimeOfDay) exists() bool {
	return t.Hour >= 0 && t.Hour <= 23 && t.Minute >= 0 && t.Minute <= 59
}
