// SPDX-License-Identifier: Apache-2.0

package load

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/sonphfs/excubitorhq/internal/importer"
	"github.com/sonphfs/excubitorhq/internal/importer/opsgenie/convert"
)

func (l *loader) schedule(pointer string, s convert.Schedule) string {
	l.filled(pointer+"/name", s.Name)
	l.oneOf(pointer+"/layer_combination", s.LayerCombination, "union", "priority")
	schedule := importer.Schedule{ID: s.ID, Name: s.Name, TeamID: text(s.OwnerTeamID), TimeZone: s.TimeZone, Additive: s.LayerCombination == "union"}
	zone, err := time.LoadLocation(s.TimeZone)
	if err != nil || s.TimeZone == "" || s.TimeZone == "Local" {
		zone = time.UTC // Convert says so
	}
	each(l, pointer+"/layers", s.Layers, func(pointer string, v convert.Layer) string {
		for _, layer := range l.layer(pointer, v, zone) {
			if layer.Level = v.Position; schedule.Additive {
				layer.Level = 0
			}
			schedule.Layers = append(schedule.Layers, layer)
		}
		return v.ID
	})
	each(l, pointer+"/overrides", s.Overrides, func(pointer string, v convert.Override) string {
		l.participant(pointer+"/participant", v.Participant)
		o := importer.Override{ID: v.ID, UserID: text(v.Participant.ID), LayerIDs: v.LayerIDs}
		o.Start, o.End = l.instant(pointer+"/starts_at", v.StartsAt), l.instant(pointer+"/ends_at", v.EndsAt)
		if v.Participant.Type != "user" {
			o.Problem = notAPerson(v.Participant.Type)
		}
		schedule.Overrides = append(schedule.Overrides, o)
		return v.ID
	})
	if !s.Enabled {
		l.report().Skip("schedule", s.Name, s.ID, "", "it is turned off in the source")
		return s.ID
	}
	l.model.Schedules = append(l.model.Schedules, schedule)
	return s.ID
}

func notAPerson(kind string) string {
	if kind == "nobody" {
		return "a turn of nobody cannot be imported"
	}
	return "a turn of the type " + kind + " cannot be imported"
}

// layer returns one layer, or several for turns of some hours.
func (l *loader) layer(pointer string, v convert.Layer, zone *time.Location) []importer.Layer {
	l.notNegative(pointer+"/position", v.Position)
	l.oneOf(pointer+"/rotation/unit", v.Rotation.Unit, "hourly", "daily", "weekly")
	if v.Rotation.Length < 1 {
		l.mistake(pointer+"/rotation/length", "must be at least 1")
	}
	layer := importer.Layer{ID: v.ID, Name: v.Name, Weekly: v.Rotation.Unit == "weekly", Interval: v.Rotation.Length, Start: l.instant(pointer+"/starts_at", v.StartsAt)}
	if v.EndsAt != nil {
		layer.End = l.instant(pointer+"/ends_at", *v.EndsAt)
	}
	for i, p := range v.Participants {
		l.participant(fmt.Sprintf("%s/participants/%d", pointer, i), p)
		if p.Type != "user" && layer.Problem == "" {
			layer.Problem = notAPerson(p.Type)
		}
		layer.Turns = append(layer.Turns, []string{text(p.ID)})
	}
	for i, r := range v.Restrictions {
		layer.Windows = append(layer.Windows, l.windows(fmt.Sprintf("%s/restrictions/%d", pointer, i), r)...)
	}
	if exact := layer.Start.Truncate(time.Minute); !exact.Equal(layer.Start) {
		layer.Start = exact
		l.report().Change("schedule_layer", v.Name, v.ID, "its turns changed some seconds after the minute and now change at the minute")
	}
	if v.Rotation.Unit != "hourly" || len(l.mistakes) > 0 || layer.Problem != "" || len(layer.Turns) == 0 {
		return []importer.Layer{layer}
	}
	layers, problem := importer.Hours(layer, v.Rotation.Length, zone)
	if problem != "" {
		layer.Problem = problem
		return []importer.Layer{layer}
	}
	if changesClocks(zone, layer.Start) {
		l.report().Change("schedule_layer", v.Name, v.ID, "its turns of hours change at the same local times all year")
	}
	return layers
}

func changesClocks(zone *time.Location, at time.Time) bool {
	_, first := at.In(zone).Zone()
	for month := range 12 {
		if _, offset := at.AddDate(0, month, 0).In(zone).Zone(); offset != first {
			return true
		}
	}
	return false
}

var weekdays = []string{"sunday", "monday", "tuesday", "wednesday", "thursday", "friday", "saturday"}

func (l *loader) windows(pointer string, r convert.Restriction) []importer.Window {
	minutes := func(key, value string) int {
		at, err := time.Parse("15:04", value)
		if err != nil || len(value) != len("15:04") {
			l.mistake(pointer+"/"+key, "must be a time like 09:30")
		}
		return at.Hour()*60 + at.Minute()
	}
	weekday := func(key, value string) time.Weekday {
		if value != "" {
			l.oneOf(pointer+"/"+key, value, weekdays...)
		}
		return time.Weekday(max(slices.Index(weekdays, strings.ToLower(value)), 0))
	}
	if (r.StartWeekday == "") != (r.EndWeekday == "") {
		l.mistake(pointer, "must have both weekdays or none")
	}
	return importer.Windows(r.StartWeekday != "", weekday("start_weekday", r.StartWeekday), minutes("start_time", r.StartTime),
		weekday("end_weekday", r.EndWeekday), minutes("end_time", r.EndTime))
}
