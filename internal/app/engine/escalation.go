// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/sonphfs/excubitorhq/internal/escalation"
	"github.com/sonphfs/excubitorhq/internal/notify"
	"github.com/sonphfs/excubitorhq/internal/schedule"
	"github.com/sonphfs/excubitorhq/internal/store"
)

// voice is how the engine speaks to people.
func (e *Engine) voice() store.Voice {
	return store.Voice{Channel: "telegram", Recipient: e.ChatID, Texts: texts{}, EmailCopies: e.EmailCopies}
}

// fire is the TimerHandler of every kind that the store knows.
func (e *Engine) fire(ctx context.Context, tx *store.Store, t store.Timer, now time.Time) error {
	return tx.Fire(ctx, e.OrganizationID, t, now, e.voice())
}

// texts words the messages T1, T2, T4 to T6 of docs/specs/messages.md.
type texts struct{}

func (texts) Page(g store.GroupDetails) string {
	c := about(g, "FIRING")
	switch {
	case g.Returned != nil:
		person := name(g.Returned.Person)
		if person == "" {
			person = "somebody"
		}
		line := "Acknowledgement by " + person + " expired at "
		if g.Returned.From == "snoozed" {
			line = "Snooze by " + person + " ended at "
		}
		c.Notes = []string{line + schedule.Local(g.Returned.At, g.TimeZone) + ".", ""}
	case g.Waited > 0:
		c.Notes = []string{"Not acknowledged for " + notify.Duration(g.Waited) + ".", ""}
	}
	c.Labels = notify.Labels(g.Labels)
	c.More = append([]notify.Field{{Name: "Escalation", Value: position(g, g.At)}}, c.More...)
	return c.Encode()
}

func (texts) Skipped(g store.GroupDetails, skipped []store.Skip) string {
	c := about(g, "")
	c.Head, c.Notes = "STEP SKIPPED", reasons(g, skipped)
	c.About = slices.DeleteFunc(c.About, func(f notify.Field) bool { return f.Name != "Service" })
	return c.Encode()
}

func (texts) Unclaimed(g store.GroupDetails, skipped []store.Skip) string {
	c := about(g, "UNCLAIMED")
	end := "No escalation policy pages anybody for this alert."
	if g.Policy != "" {
		end = fmt.Sprintf("Nobody acknowledged. Policy %s ended in loop %d of %d.", name(g.Policy), min(g.At.Loop, g.Loops), g.Loops)
	}
	c.Notes = append([]string{end}, reasons(g, skipped)...)
	return c.Encode()
}

func (texts) Gaps(g store.GapDetails) string {
	c := notify.Content{Head: "NOBODY ON CALL", Title: "Schedule " + name(g.Schedule), About: []notify.Field{{Name: "Team", Value: name(g.Team)}}}
	for _, gap := range g.Gaps {
		line := "From " + schedule.Local(gap.Start, g.TimeZone)
		if gap.Open {
			line += " on, for at least 7 days"
		} else {
			line += " to " + schedule.Local(gap.End, g.TimeZone)
		}
		c.Notes = append(c.Notes, line+".")
	}
	c.Notes = append(c.Notes, "", "An escalation skips the steps of this schedule then. An override or another layer can cover it.")
	return c.Encode()
}

// about returns the lines that most messages have.
func about(g store.GroupDetails, status string) notify.Content {
	c := notify.Content{Head: status + " " + g.Severity, Title: g.Title, More: []notify.Field{{Name: "Alert group", Value: g.ID}}}
	if g.Service != "" {
		c.About = append(c.About, notify.Field{Name: "Service", Value: g.Service})
	}
	if g.Team != "" {
		c.About = append(c.About, notify.Field{Name: "Team", Value: g.Team})
	}
	c.About = append(c.About,
		notify.Field{Name: "Started", Value: schedule.Local(g.StartedAt, g.TimeZone)},
		notify.Field{Name: "Events", Value: strconv.FormatInt(g.Events, 10)})
	return c
}

func position(g store.GroupDetails, at escalation.Position) string {
	return fmt.Sprintf("step %d of %d, loop %d of %d", at.Step, g.Steps, at.Loop, g.Loops)
}

func name(s string) string { return notify.Cut(s, notify.MaxName) }

func reasons(g store.GroupDetails, skipped []store.Skip) []string {
	var lines []string
	for _, skip := range skipped {
		var names []string
		for _, person := range skip.People {
			names = append(names, name(person))
		}
		people := strings.Join(names, ", ")
		reason := people + " has no usable paging channel"
		switch {
		case skip.Failed:
			reason = "delivery to " + people + " failed on every channel"
		case len(names) > 1:
			reason = people + " have no usable paging channel"
		case len(names) == 0 && skip.Kind == escalation.Schedule:
			reason = "nobody is on call in schedule " + name(skip.Target)
		case len(names) == 0:
			reason = "nobody is in team " + name(skip.Target)
		}
		at := position(g, skip.At)
		lines = append(lines, strings.ToUpper(at[:1])+at[1:]+": "+reason)
	}
	return lines
}
