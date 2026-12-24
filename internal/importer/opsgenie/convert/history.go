// SPDX-License-Identifier: Apache-2.0

package convert

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"time"

	"github.com/sonphfs/excubitorhq/internal/importer/opsgenie"
)

// span is the time from Start up to, but not including, End.
type span struct{ Start, End time.Time }

func (s span) empty() bool { return !s.Start.Before(s.End) }

func (s span) clip(to span) span {
	if s.Start.Before(to.Start) {
		s.Start = to.Start
	}
	if s.End.After(to.End) {
		s.End = to.End
	}
	return s
}

func (s span) String() string { return formatTime(s.Start) + "/" + formatTime(s.End) }

// onCall is a period before its times are written as text.
type onCall struct {
	span
	period OnCallPeriod
	key    string // equal for periods that differ in their times only
}

// history converts who was on call in the chosen time (backlog task
// EXC-144). The capture holds one timeline per schedule and month, and
// neighbors can overlap, so equal periods that touch are joined.
func (c *converter) history(chosen span) {
	c.doc.OnCallHistory = &[]OnCallHistory{}
	timelines := make(map[string][]response)
	for _, r := range c.responses[opsgenie.KindTimeline] {
		timelines[r.objectID] = append(timelines[r.objectID], r)
	}

	for _, schedule := range c.doc.Schedules {
		var covered []span
		var periods []onCall
		for _, r := range timelines[schedule.ID] {
			s, found := c.timeline(schedule.ID, r, chosen)
			if !s.empty() {
				covered = append(covered, s)
				periods = append(periods, found...)
			}
		}
		delete(timelines, schedule.ID)

		covered = joinSpans(covered)
		for _, gap := range gaps(chosen, covered) {
			c.skip(Skipped{Type: "on_call_period", ID: gap.String(), ParentID: schedule.ID, Reason: "The raw capture holds no usable timeline for this time."})
		}
		periods = joinPeriods(periods)
		for _, s := range covered {
			entry := OnCallHistory{ScheduleID: schedule.ID, RangeStart: formatTime(s.Start), RangeEnd: formatTime(s.End), Periods: []OnCallPeriod{}}
			for _, p := range periods {
				if part := p.clip(s); !part.empty() {
					p.period.StartsAt, p.period.EndsAt = formatTime(part.Start), formatTime(part.End)
					entry.Periods = append(entry.Periods, p.period)
				}
			}
			*c.doc.OnCallHistory = append(*c.doc.OnCallHistory, entry)
		}
	}

	for _, r := range c.responses[opsgenie.KindTimeline] {
		if _, left := timelines[r.objectID]; left {
			c.skip(Skipped{Type: "on_call_period", ID: "all periods", ParentID: r.objectID, SourceFile: r.path, Reason: "The schedule of this timeline was not converted."})
		}
	}
}

// timeline reads one response. It returns the part of the chosen time that
// the response covers, and the periods in it.
func (c *converter) timeline(scheduleID string, r response, chosen span) (span, []onCall) {
	src, err := decode[struct {
		StartDate     string `json:"startDate"`
		EndDate       string `json:"endDate"`
		FinalTimeline *struct {
			Rotations []struct {
				ID      string            `json:"id"`
				Periods []json.RawMessage `json:"periods"`
			} `json:"rotations"`
		} `json:"finalTimeline"`
	}](r.data)
	var covered span
	if err == nil && (src.FinalTimeline == nil || src.FinalTimeline.Rotations == nil) {
		err = errors.New("has no final timeline with rotations")
	}
	if err == nil {
		covered, err = parseSpan(src.StartDate, src.EndDate)
	}
	if err != nil {
		c.skip(Skipped{Type: "on_call_period", ID: "all periods", ParentID: scheduleID, SourceFile: r.path, Reason: "The timeline " + err.Error() + "."})
		return span{}, nil
	}

	covered = covered.clip(chosen)
	var periods []onCall
	for i, rotation := range src.FinalTimeline.Rotations {
		if rotation.ID == "" && rotation.Periods == nil {
			c.skip(Skipped{Type: "on_call_period", ID: "all periods of rotation " + strconv.Itoa(i), ParentID: scheduleID, SourceFile: r.path, Reason: "The rotation has neither an id nor periods."})
		}
		for i, raw := range rotation.Periods {
			p, err := convertPeriod(rotation.ID, raw)
			if err != nil {
				id := position(i)
				if rotation.ID != "" {
					id += " of rotation " + rotation.ID
				}
				c.skip(Skipped{Type: "on_call_period", ID: id, ParentID: scheduleID, SourceFile: r.path, Reason: "The period " + err.Error() + "."})
				continue
			}
			if p.span = p.clip(covered); !p.empty() {
				periods = append(periods, p)
			}
		}
	}
	return covered, periods
}

var periodKinds = map[string]string{"default": "rotation", "override": "override", "forwarding": "forwarding"}

func convertPeriod(layerID string, raw json.RawMessage) (onCall, error) {
	src, err := decode[struct {
		StartDate string          `json:"startDate"`
		EndDate   string          `json:"endDate"`
		Type      string          `json:"type"`
		Recipient json.RawMessage `json:"recipient"`
		FromUser  json.RawMessage `json:"fromUser"`
		Flattened []struct {
			ID   string `json:"id"`
			Type string `json:"type"`
		} `json:"flattenedRecipients"`
	}](raw)
	if err != nil {
		return onCall{}, err
	}
	p := onCall{period: OnCallPeriod{Kind: periodKinds[src.Type], LayerID: optionalID(layerID)}}
	if p.period.Kind == "" {
		p.period.Kind = "other"
	}
	if p.span, err = parseSpan(src.StartDate, src.EndDate); err != nil {
		return onCall{}, err
	}
	if p.period.OnCall, err = convertParticipant(src.Recipient); err != nil {
		return onCall{}, fmt.Errorf("names a recipient who %w", err)
	}
	if len(src.FromUser) > 0 && string(src.FromUser) != "null" {
		from, err := convertParticipant(src.FromUser)
		if err != nil {
			return onCall{}, fmt.Errorf("was forwarded by someone who %w", err)
		}
		p.period.ForwardedFrom = &from
	}
	for _, r := range src.Flattened {
		if r.ID == "" || r.Type != "user" {
			return onCall{}, errors.New("lists a resolved recipient that is not a user with an id")
		}
		p.period.ResolvedUserIDs = append(p.period.ResolvedUserIDs, r.ID)
	}
	key, err := json.Marshal(p.period)
	p.key = string(key)
	return p, err
}

func parseSpan(start, end string) (span, error) {
	from, fromOK := parseInstant(start)
	to, toOK := parseInstant(end)
	if !fromOK || !toOK {
		return span{}, errors.New("has no usable start or end date")
	}
	if s := (span{from, to}); !s.empty() {
		return s, nil
	}
	return span{}, errors.New("does not end after its start")
}

func joinSpans(spans []span) []span {
	slices.SortFunc(spans, func(a, b span) int { return a.Start.Compare(b.Start) })
	var joined []span
	for _, s := range spans {
		if last := len(joined) - 1; last >= 0 && !s.Start.After(joined[last].End) {
			joined[last].End = later(joined[last].End, s.End)
			continue
		}
		joined = append(joined, s)
	}
	return joined
}

// joinPeriods joins equal periods that overlap or touch and sorts the
// result by start, then by layer.
func joinPeriods(periods []onCall) []onCall {
	slices.SortFunc(periods, func(a, b onCall) int {
		return cmp.Or(cmp.Compare(a.key, b.key), a.Start.Compare(b.Start))
	})
	var joined []onCall
	for _, p := range periods {
		if last := len(joined) - 1; last >= 0 && joined[last].key == p.key && !p.Start.After(joined[last].End) {
			joined[last].End = later(joined[last].End, p.End)
			continue
		}
		joined = append(joined, p)
	}
	slices.SortStableFunc(joined, func(a, b onCall) int { return a.Start.Compare(b.Start) })
	return joined
}

// gaps returns the parts of whole that the sorted, separate spans leave out.
func gaps(whole span, covered []span) []span {
	var missing []span
	for _, s := range covered {
		if gap := (span{whole.Start, s.Start}); !gap.empty() {
			missing = append(missing, gap)
		}
		whole.Start = s.End
	}
	if !whole.empty() {
		missing = append(missing, whole)
	}
	return missing
}

func later(a, b time.Time) time.Time {
	if b.After(a) {
		return b
	}
	return a
}
