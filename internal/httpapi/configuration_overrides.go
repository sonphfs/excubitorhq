// SPDX-License-Identifier: Apache-2.0

package httpapi

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/sonphfs/excubitorhq/internal/escalation"
	"github.com/sonphfs/excubitorhq/internal/httpapi/gen"
	"github.com/sonphfs/excubitorhq/internal/store"
)

// overrideOf returns an override without its user. The database keeps
// microseconds.
func overrideOf(v gen.ConfigurationOverride) store.Override {
	return store.Override{Start: v.Start.UTC().Truncate(time.Microsecond), End: v.End.UTC().Truncate(time.Microsecond)}
}

func overlap(a, b store.Override) bool { return a.Start.Before(b.End) && b.Start.Before(a.End) }

func (c *configurator) checkOverrides(overrides []gen.ConfigurationOverride) {
	seen := map[scheduleKey][]store.Override{}
	for i, v := range overrides {
		pointer, o, key := "/overrides/"+strconv.Itoa(i), overrideOf(v), scheduleKey{v.Team, v.Schedule}
		if _, found := c.schedules[key]; !found {
			c.fields.add(pointer+"/schedule", fmt.Sprintf("the team %.100q has no schedule with the name %.100q", v.Team, v.Schedule))
		}
		c.reference(pointer+"/user", escalation.User, v.User, "")
		switch {
		case !o.End.After(o.Start):
			c.fields.add(pointer+"/end", "must be after start")
		case !o.End.After(c.now):
			c.fields.add(pointer+"/end", "must be in the future")
		}
		for _, other := range seen[key] {
			if overlap(o, other) {
				c.fields.add(pointer, "overlaps another override of the same schedule in this list")
				break
			}
		}
		seen[key] = append(seen[key], o)
	}
}

// writeOverrides creates the overrides that do not exist. One that is in the
// way of a new one goes, so that a source can move or extend an override.
// What has taken place of it stays in the log.
func (c *configurator) writeOverrides(overrides []gen.ConfigurationOverride) error {
	present := map[string][]store.Override{} // by schedule, without what this request adds
	for _, v := range overrides {
		key, o := scheduleKey{v.Team, v.Schedule}, overrideOf(v)
		scheduleID := c.schedules[key].ID
		o.UserID = c.id(escalation.User, v.User, "")
		if _, read := present[scheduleID]; !read {
			rows, err := c.tx.Overrides(c.ctx, c.organization, scheduleID, c.now, everything)
			if err != nil {
				return err
			}
			present[scheduleID] = rows
		}
		result := gen.ConfigurationObject{
			Type: gen.ConfigurationObjectTypeOverride, Action: gen.Created, Changes: []gen.ConfigurationFieldChange{},
			Name: fmt.Sprintf("%s, %s", key, span(o)),
		}
		var id string
		var kept []store.Override
		var replaced []string
		for _, old := range present[scheduleID] {
			switch {
			case old.UserID == o.UserID && old.Start.Equal(o.Start) && old.End.Equal(o.End):
				id, result.Action = old.ID, gen.Unchanged
				kept = append(kept, old)
			case overlap(old, o):
				if err := c.tx.DeleteOverride(c.ctx, c.organization, scheduleID, old.ID, c.now); err != nil {
					return err
				}
				replaced = append(replaced, c.names[old.UserID]+", "+span(old))
			default:
				kept = append(kept, old)
			}
		}
		present[scheduleID] = kept
		if id == "" {
			created, err := c.tx.CreateOverride(c.ctx, c.organization, scheduleID, o, c.now)
			if err != nil {
				return err
			}
			id = created.ID
		}
		if len(replaced) > 0 {
			result.Action = gen.Updated
			result.Changes = append(result.Changes, gen.ConfigurationFieldChange{
				Field: "override", Before: strings.Join(replaced, "; "), After: c.names[o.UserID] + ", " + span(o),
			})
		}
		c.result.Objects = append(c.result.Objects, result)
		c.note(result, id)
	}
	return nil
}

func span(o store.Override) string {
	return o.Start.Format(time.RFC3339) + " to " + o.End.Format(time.RFC3339)
}
