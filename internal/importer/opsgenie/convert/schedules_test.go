// SPDX-License-Identifier: Apache-2.0

package convert

import (
	"fmt"
	"testing"

	"github.com/sonphfs/excubitorhq/internal/importer/opsgenie"
)

func TestConvertSchedules(t *testing.T) {
	doc := convertDir(t, writeCapture(t, account()))
	check(t, "schedules", doc.Schedules, []Schedule{{
		ID: "s1", Name: "primary", Description: "Main", TimeZone: "Europe/Berlin", Enabled: true,
		OwnerTeamID: ptr("t1"), LayerCombination: "union",
		Layers: []Layer{
			{
				ID: "r1", Name: "weekly", Position: 0, StartsAt: "2026-06-01T07:00:00Z",
				Rotation: Rotation{Unit: "weekly", Length: 2},
				Participants: []Participant{
					{Type: "user", ID: ptr("u1"), Name: "one@example.com"},
					{Type: "nobody"},
					{Type: "escalation_policy", ID: ptr("e1"), Name: "default"},
				},
				Restrictions: []Restriction{},
			},
			{
				ID: "r2", Name: "nights", Position: 1, StartsAt: "2026-06-01T07:00:00Z", EndsAt: ptr("2027-06-01T07:00:00Z"),
				Rotation:     Rotation{Unit: "daily", Length: 1},
				Participants: []Participant{{Type: "team", ID: ptr("t1"), Name: "team-one"}},
				Restrictions: []Restriction{{StartWeekday: "monday", StartTime: "18:30", EndWeekday: "tuesday", EndTime: "08:00"}},
			},
			{
				ID: "r3", Position: 2, StartsAt: "2026-06-01T07:00:00Z",
				Rotation:     Rotation{Unit: "hourly", Length: 12},
				Participants: []Participant{},
				Restrictions: []Restriction{{StartTime: "22:00", EndTime: "00:00"}},
			},
		},
		Overrides: []Override{
			{
				ID: "o1", Participant: Participant{Type: "user", ID: ptr("u2"), Name: "two@example.com"},
				StartsAt: "2026-12-24T09:00:00Z", EndsAt: "2026-12-25T09:00:00Z", LayerIDs: []string{"r1"},
			},
			{
				ID: "o2", Participant: Participant{Type: "nobody"},
				StartsAt: "2026-12-31T00:00:00Z", EndsAt: "2027-01-01T00:00:00Z", LayerIDs: []string{},
			},
		},
	}})
	check(t, "skipped", doc.Skipped, []Skipped{})
}

func TestSchedulesThatCannotBeConverted(t *testing.T) {
	const file = "schedules/s1.json"
	schedule := func(fields string) string { return `{"data":{"id":"s1",` + fields + `}}` }
	rotation := func(fields string) string {
		return schedule(`"timezone":"UTC","enabled":true,"rotations":[{"id":"r9",` + fields + `}]`)
	}
	layer := func(reason string) Skipped {
		return Skipped{Type: "schedule_layer", ID: "r9", ParentID: "s1", Reason: reason}
	}
	const start = `"startDate":"2026-06-01T07:00:00Z","type":"daily"`

	checkBroken(t, map[string]broken{
		"no time zone":    {file, schedule(`"enabled":true`), Skipped{Type: "schedule", ID: "s1", Reason: "no time zone"}},
		"no enabled flag": {file, schedule(`"timezone":"UTC"`), Skipped{Type: "schedule", ID: "s1", Reason: "enabled"}},
		"overrides of a schedule that is not converted": {
			file, schedule(`"enabled":true`),
			Skipped{Type: "schedule_override", ID: "all overrides", ParentID: "s1", Reason: "was not converted"},
		},
		"rotation type":     {file, rotation(`"startDate":"2026-06-01T07:00:00Z","type":"monthly"`), layer(`"monthly"`)},
		"rotation length":   {file, rotation(start + `,"length":0`), layer("below 1")},
		"no start":          {file, rotation(`"type":"daily"`), layer("start date")},
		"end date":          {file, rotation(start + `,"endDate":"later"`), layer("end date")},
		"participant type":  {file, rotation(start + `,"participants":[{"type":"robot","id":"x"}]`), layer(`"robot"`)},
		"participant id":    {file, rotation(start + `,"participants":[{"type":"user"}]`), layer("entry 0")},
		"restriction type":  {file, rotation(start + `,"timeRestriction":{"type":"moon-phase"}`), layer(`"moon-phase"`)},
		"no window":         {file, rotation(start + `,"timeRestriction":{"type":"time-of-day"}`), layer("without a window")},
		"hour out of range": {file, rotation(start + `,"timeRestriction":{"type":"time-of-day","restriction":{"startHour":25,"endHour":3}}`), layer("out of range")},
		"no end hour":       {file, rotation(start + `,"timeRestriction":{"type":"time-of-day","restriction":{"startHour":5}}`), layer("missing")},
		"weekday":           {file, rotation(start + `,"timeRestriction":{"type":"weekday-and-time-of-day","restrictions":[{"startDay":"someday","startHour":1,"endDay":"monday","endHour":2}]}`), layer("weekday")},
		"override without dates": {
			"overrides/s1.json", `{"data":[{"alias":"o9","user":{"type":"none"}}]}`,
			Skipped{Type: "schedule_override", ID: "o9", ParentID: "s1", Reason: "start or end"},
		},
		"override of an unnamed rotation": {
			"overrides/s1.json",
			`{"data":[{"alias":"o9","user":{"type":"none"},"startDate":"2026-12-24T09:00:00Z","endDate":"2026-12-25T09:00:00Z","rotations":[{}]}]}`,
			Skipped{Type: "schedule_override", ID: "o9", ParentID: "s1", Reason: "without an id"},
		},
	})
}

func TestBothShapesOfARestrictionAreRead(t *testing.T) {
	const one = `{"startHour":9,"startMin":0,"endHour":17,"endMin":30}`
	want := []Restriction{{StartTime: "09:00", EndTime: "17:30"}}
	for _, field := range []string{`"restriction":` + one, `"restriction":[` + one + `]`, `"restrictions":` + one, `"restrictions":[` + one + `]`} {
		got, err := convertRestriction([]byte(`{"type":"time-of-day",` + field + `}`))
		if err != nil {
			t.Errorf("%s: %v", field, err)
		}
		check(t, field, got, want)
	}
}

func TestScheduleFromTheListAlone(t *testing.T) {
	files := account()
	detail := files["schedules/s1.json"].body
	delete(files, "schedules/s1.json")
	// The list response carries the whole schedule.
	entry := detail[len(`{"data":`) : len(detail)-1]
	files["schedules/list.json"] = stored{opsgenie.KindScheduleList, "", fmt.Sprintf(`{"data":[%s]}`, entry)}
	doc := convertDir(t, writeCapture(t, files))
	if len(doc.Schedules) != 1 || len(doc.Schedules[0].Layers) != 3 || len(doc.Skipped) != 0 {
		t.Errorf("schedules = %+v, skipped = %+v", doc.Schedules, doc.Skipped)
	}
}
