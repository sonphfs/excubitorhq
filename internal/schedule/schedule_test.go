// SPDX-License-Identifier: Apache-2.0

package schedule_test

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/sonphfs/excubitorhq/internal/schedule"
)

const valid = `{
	"time_zone": "Europe/Berlin",
	"layers": [{"frequency": "weekly", "interval": 2, "by_day": [1, 5], "starts_on": "2027-03-01", "handover_time": "09:05", "participants": ["ann", "bob"]}],
	"overrides": [{"participant": "eve", "start": "2027-03-02T00:00:00Z", "end": "2027-03-03T00:00:00Z"}]
}`

func read(t *testing.T, text string) schedule.Schedule {
	t.Helper()
	var s schedule.Schedule
	if err := json.Unmarshal([]byte(text), &s); err != nil {
		t.Fatal(err)
	}
	return s
}

func TestJSONKeepsASchedule(t *testing.T) {
	s := read(t, valid)
	want := schedule.Layer{
		Frequency: schedule.Weekly, Interval: 2, ByDay: []time.Weekday{time.Monday, time.Friday},
		StartsOn: schedule.Date{Year: 2027, Month: 3, Day: 1}, HandoverTime: schedule.TimeOfDay{Hour: 9, Minute: 5}, Participants: []string{"ann", "bob"},
	}
	if !reflect.DeepEqual(s.Layers[0], want) {
		t.Errorf("read %+v, want %+v", s.Layers[0], want)
	}
	text, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	if again := read(t, string(text)); !reflect.DeepEqual(again, s) {
		t.Errorf("read %+v back as %+v", s, again)
	}
	for _, bad := range []string{`"starts_on": "2027-02-30"`, `"starts_on": "1.3.2027"`, `"handover_time": "24:00"`, `"handover_time": "9:05"`, `"handover_time": "09:05:01"`} {
		if err := json.Unmarshal([]byte("{"+bad+"}"), new(schedule.Layer)); err == nil {
			t.Errorf("%s was accepted", bad)
		}
	}
}

func TestValidate(t *testing.T) {
	if err := read(t, valid).Validate(); err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct{ from, to, want string }{
		{`Europe/Berlin`, `CET`, `"CET" is not a name like`},
		{`Europe/Berlin`, `+07:00`, `is not a name like`},
		{`Europe/Berlin`, `Local`, `is not a name like`},
		{`Europe/Berlin`, `Etc/GMT-7`, `is not a name like`},
		{`Europe/Berlin`, `Europe/Atlantis`, `is not known`},
		{`"weekly"`, `"monthly"`, `frequency "monthly"`},
		{`"interval": 2`, `"interval": 0`, `has the interval 0`},
		{`"interval": 2`, `"interval": 1001`, `has the interval 1001`},
		{`[1, 5]`, `[1, 7]`, `unknown weekday 7`},
		{`[1, 5]`, `[2, 5]`, `weekday without a handover`},
		{`["ann", "bob"]`, `[]`, `needs participants`},
		{`["ann", "bob"]`, `["ann", ""]`, `needs participants`},
		{`"eve"`, `""`, `names nobody`},
		{`2027-03-03T00`, `2027-03-02T00`, `does not end after its start`},
		{`"overrides": [`, `"overrides": [{"participant": "x", "start": "2027-03-02T23:59:00Z", "end": "2027-03-04T00:00:00Z"},`, `override 2 overlaps override 1`},
	} {
		if err := read(t, strings.Replace(valid, tt.from, tt.to, 1)).Validate(); err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("%s instead of %s: %v, want %q", tt.to, tt.from, err, tt.want)
		}
	}
	touching := strings.Replace(valid, `"overrides": [`, `"overrides": [{"participant": "x", "start": "2027-03-03T00:00:00Z", "end": "2027-03-04T00:00:00Z"},`, 1)
	if err := read(t, touching).Validate(); err != nil {
		t.Errorf("overrides that touch: %v", err)
	}
	if err := (schedule.Schedule{TimeZone: "UTC"}).Validate(); err == nil {
		t.Error("a schedule without a layer was accepted")
	}
	odd := read(t, valid)
	odd.Layers[0].StartsOn.Day, odd.Layers[0].HandoverTime.Hour = 32, 24
	if err := odd.Validate(); err == nil || strings.Count(err.Error(), "does not exist") != 2 {
		t.Errorf("a day 32 at 24:05: %v", err)
	}
}

func TestLocal(t *testing.T) {
	at := time.Date(2027, 7, 1, 22, 30, 5, 0, time.UTC)
	for zone, want := range map[string]string{
		"": "2027-07-01 22:30:05 UTC", "UTC": "2027-07-01 22:30:05 UTC", "Mars/Base": "2027-07-01 22:30:05 UTC",
		"Asia/Kolkata": "2027-07-02 04:00:05 UTC+05:30", "America/New_York": "2027-07-01 18:30:05 UTC-04:00",
	} {
		if got := schedule.Local(at, zone); got != want {
			t.Errorf("%q: %s, want %s", zone, got, want)
		}
	}
}
