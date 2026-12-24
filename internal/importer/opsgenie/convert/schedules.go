// SPDX-License-Identifier: Apache-2.0

package convert

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/sonphfs/excubitorhq/internal/importer/opsgenie"
)

// schedules converts schedules with their rotations and overrides (backlog
// task EXC-139).
func (c *converter) schedules() {
	overrides := make(map[string][]response)
	for _, r := range c.responses[opsgenie.KindOverrideList] {
		overrides[r.objectID] = append(overrides[r.objectID], r)
	}

	for _, o := range c.objects("schedule", opsgenie.KindScheduleList, opsgenie.KindSchedule) {
		var src struct {
			Name        string `json:"name"`
			Description string `json:"description"`
			TimeZone    string `json:"timezone"`
			Enabled     *bool  `json:"enabled"`
			OwnerTeam   struct {
				ID string `json:"id"`
			} `json:"ownerTeam"`
			Rotations json.RawMessage `json:"rotations"`
		}
		err := o.into(&src)
		switch {
		case err != nil:
		case src.Name == "":
			err = errors.New("has no name")
		case src.TimeZone == "":
			err = errors.New("has no time zone")
		case src.Enabled == nil:
			err = errors.New("does not say whether it is enabled")
		}
		if err != nil {
			c.skip(Skipped{Type: "schedule", ID: o.id, SourceFile: o.path, Reason: "The schedule " + err.Error() + "."})
			continue
		}
		c.doc.Schedules = append(c.doc.Schedules, Schedule{
			ID:          o.id,
			Name:        src.Name,
			Description: src.Description,
			TimeZone:    src.TimeZone,
			Enabled:     *src.Enabled,
			OwnerTeamID: optionalID(src.OwnerTeam.ID),
			// In the source every rotation adds its own on-call person.
			LayerCombination: "union",
			Layers:           c.layers(o, src.Rotations),
			Overrides:        c.overrides(o.id, overrides[o.id]),
		})
		delete(overrides, o.id)
	}

	// Overrides whose schedule was not converted.
	for _, r := range c.responses[opsgenie.KindOverrideList] {
		if _, left := overrides[r.objectID]; !left {
			continue
		}
		if entries, err := decode[[]json.RawMessage](r.data); err != nil || len(entries) > 0 {
			c.skip(Skipped{Type: "schedule_override", ID: "all overrides", ParentID: r.objectID, SourceFile: r.path, Reason: "The schedule of these overrides was not converted."})
		}
	}
}

// layers converts rotations. A rotation is converted whole or not at all:
// without one of its participants or windows it would page the wrong person.
func (c *converter) layers(o object, raw json.RawMessage) []Layer {
	layers := []Layer{}
	entries, err := decode[[]json.RawMessage](raw)
	if err != nil {
		c.skip(Skipped{Type: "schedule_layer", ID: "all layers", ParentID: o.id, SourceFile: o.path, Reason: "The rotation list " + err.Error() + "."})
	}
	for i, entry := range entries {
		id, layer, err := convertLayer(i, entry)
		if err != nil {
			c.skip(Skipped{Type: "schedule_layer", ID: orPosition(id, i), ParentID: o.id, SourceFile: o.path, Reason: "The rotation " + err.Error() + "."})
			continue
		}
		layers = append(layers, layer)
	}
	return layers
}

func convertLayer(index int, raw json.RawMessage) (id string, layer Layer, err error) {
	src, err := decode[struct {
		ID           string            `json:"id"`
		Name         string            `json:"name"`
		StartDate    string            `json:"startDate"`
		EndDate      string            `json:"endDate"`
		Type         string            `json:"type"`
		Length       *int              `json:"length"`
		Participants []json.RawMessage `json:"participants"`
		Restriction  json.RawMessage   `json:"timeRestriction"`
	}](raw)
	if err != nil {
		return src.ID, layer, err
	}
	if src.ID == "" {
		return "", layer, errors.New("has no id")
	}
	if !slices.Contains([]string{"hourly", "daily", "weekly"}, src.Type) {
		return src.ID, layer, fmt.Errorf("has the type %q, which is not one of hourly, daily or weekly", src.Type)
	}
	layer = Layer{
		ID: src.ID, Name: src.Name, Position: index,
		Rotation:     Rotation{Unit: src.Type, Length: 1},
		Participants: []Participant{},
	}
	if src.Length != nil {
		layer.Rotation.Length = *src.Length
	}
	if layer.Rotation.Length < 1 {
		return src.ID, layer, errors.New("has a length below 1")
	}
	var ok bool
	if layer.StartsAt, ok = parseTime(src.StartDate); !ok {
		return src.ID, layer, errors.New("has no usable start date")
	}
	if src.EndDate != "" {
		end, ok := parseTime(src.EndDate)
		if !ok {
			return src.ID, layer, errors.New("has an end date that is not a timestamp")
		}
		layer.EndsAt = &end
	}
	for i, entry := range src.Participants {
		p, err := convertParticipant(entry)
		if err != nil {
			return src.ID, layer, fmt.Errorf("has a participant (%s) that %w", position(i), err)
		}
		layer.Participants = append(layer.Participants, p)
	}
	layer.Restrictions, err = convertRestriction(src.Restriction)
	return src.ID, layer, err
}

var participantTypes = map[string]string{
	"user":       "user",
	"team":       "team",
	"schedule":   "schedule",
	"escalation": "escalation_policy",
	"none":       "nobody",
}

func convertParticipant(raw json.RawMessage) (Participant, error) {
	src, err := decode[struct {
		Type     string `json:"type"`
		ID       string `json:"id"`
		Name     string `json:"name"`
		Username string `json:"username"`
	}](raw)
	if err != nil {
		return Participant{}, err
	}
	kind, ok := participantTypes[src.Type]
	if !ok {
		return Participant{}, fmt.Errorf("has the unknown type %q", src.Type)
	}
	if kind == "nobody" {
		return Participant{Type: kind}, nil
	}
	name := src.Name
	if name == "" {
		name = src.Username
	}
	p := Participant{Type: kind, ID: optionalID(src.ID), Name: name}
	if p.ID == nil {
		return p, errNoID
	}
	return p, nil
}

// errNoID is returned with an otherwise usable participant, so that a caller
// can look the object up by its name.
var errNoID = errors.New("has no id")

var weekdays = []string{"monday", "tuesday", "wednesday", "thursday", "friday", "saturday", "sunday"}

// window is a time restriction of the source.
type window struct {
	StartDay  string `json:"startDay"`
	StartHour *int   `json:"startHour"`
	StartMin  int    `json:"startMin"`
	EndDay    string `json:"endDay"`
	EndHour   *int   `json:"endHour"`
	EndMin    int    `json:"endMin"`
}

// convertRestriction reads the windows of a rotation. The pages of the
// source disagree on whether they are in "restriction" as one object or in
// "restrictions" as a list, so both names accept both shapes.
func convertRestriction(raw json.RawMessage) ([]Restriction, error) {
	windows := []Restriction{}
	src, err := decode[*struct {
		Type         string          `json:"type"`
		Restriction  json.RawMessage `json:"restriction"`
		Restrictions json.RawMessage `json:"restrictions"`
	}](raw)
	if err != nil {
		return nil, fmt.Errorf("has a time restriction that %w", err)
	}
	if src == nil {
		return windows, nil
	}
	weekly := src.Type == "weekday-and-time-of-day"
	if !weekly && src.Type != "time-of-day" {
		return nil, fmt.Errorf("has a time restriction of the unknown type %q", src.Type)
	}
	for _, field := range []json.RawMessage{src.Restriction, src.Restrictions} {
		list, err := decode[[]window](field)
		if err != nil {
			one, oneErr := decode[window](field)
			if oneErr != nil {
				return nil, fmt.Errorf("has a time restriction that %w", oneErr)
			}
			list = []window{one}
		}
		for _, w := range list {
			r, err := convertWindow(w, weekly)
			if err != nil {
				return nil, err
			}
			windows = append(windows, r)
		}
	}
	if len(windows) == 0 {
		return nil, errors.New("has a time restriction without a window")
	}
	return windows, nil
}

func convertWindow(w window, weekly bool) (Restriction, error) {
	start, startOK := timeOfDay(w.StartHour, w.StartMin)
	end, endOK := timeOfDay(w.EndHour, w.EndMin)
	if !startOK || !endOK {
		return Restriction{}, errors.New("has a time restriction with a time that is missing or out of range")
	}
	r := Restriction{StartTime: start, EndTime: end}
	if weekly {
		if !slices.Contains(weekdays, w.StartDay) || !slices.Contains(weekdays, w.EndDay) {
			return Restriction{}, errors.New("has a time restriction with an unknown weekday")
		}
		r.StartWeekday, r.EndWeekday = w.StartDay, w.EndDay
	}
	return r, nil
}

func timeOfDay(hour *int, minute int) (string, bool) {
	if hour == nil || *hour < 0 || *hour > 23 || minute < 0 || minute > 59 {
		return "", false
	}
	return fmt.Sprintf("%02d:%02d", *hour, minute), true
}

func (c *converter) overrides(scheduleID string, lists []response) []Override {
	overrides := []Override{}
	for _, r := range lists {
		entries, err := decode[[]json.RawMessage](r.data)
		if err != nil {
			c.skip(Skipped{Type: "schedule_override", ID: "all overrides", ParentID: scheduleID, SourceFile: r.path, Reason: "The override list " + err.Error() + "."})
			continue
		}
		for i, entry := range entries {
			id, override, err := convertOverride(entry)
			if err != nil {
				c.skip(Skipped{Type: "schedule_override", ID: orPosition(id, i), ParentID: scheduleID, SourceFile: r.path, Reason: "The override " + err.Error() + "."})
				continue
			}
			overrides = append(overrides, override)
		}
	}
	return overrides
}

func convertOverride(raw json.RawMessage) (id string, override Override, err error) {
	src, err := decode[struct {
		Alias     string          `json:"alias"`
		User      json.RawMessage `json:"user"`
		StartDate string          `json:"startDate"`
		EndDate   string          `json:"endDate"`
		Rotations []struct {
			ID string `json:"id"`
		} `json:"rotations"`
	}](raw)
	if err != nil {
		return src.Alias, override, err
	}
	if src.Alias == "" {
		return "", override, errors.New("has no alias")
	}
	override = Override{ID: src.Alias, LayerIDs: []string{}}
	if override.Participant, err = convertParticipant(src.User); err != nil {
		return src.Alias, override, fmt.Errorf("names a person who %w", err)
	}
	var startOK, endOK bool
	override.StartsAt, startOK = parseTime(src.StartDate)
	override.EndsAt, endOK = parseTime(src.EndDate)
	if !startOK || !endOK {
		return src.Alias, override, errors.New("has no usable start or end date")
	}
	for _, rotation := range src.Rotations {
		// An empty list means every layer, so a lost entry would widen the
		// override instead of narrowing it.
		if rotation.ID == "" {
			return src.Alias, override, errors.New("applies to a rotation without an id")
		}
		override.LayerIDs = append(override.LayerIDs, rotation.ID)
	}
	return src.Alias, override, nil
}
