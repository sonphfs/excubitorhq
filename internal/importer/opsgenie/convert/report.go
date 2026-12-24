// SPDX-License-Identifier: Apache-2.0

package convert

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"
)

// Report returns the conversion report as plain text: what was converted,
// and one line with a reason for everything that was not.
func (d *Document) Report() string {
	var b strings.Builder
	fmt.Fprintf(&b, "Opsgenie conversion report\n\n")
	fmt.Fprintf(&b, "WARNING: the capture and the converted file hold personal data (names, email\n"+
		"addresses, phone numbers). Keep them private.\n\n")
	fmt.Fprintf(&b, "Source:    %s, captured %s\n", d.Source.APIBaseURL, d.Source.CapturedAt)
	fmt.Fprintf(&b, "Converted: %s\n\n", d.ExportedAt)

	contacts, members, layers, overrides, steps := 0, 0, 0, 0, 0
	for _, u := range d.Users {
		contacts += len(u.Contacts)
	}
	for _, t := range d.Teams {
		members += len(t.Members)
	}
	for _, s := range d.Schedules {
		layers += len(s.Layers)
		overrides += len(s.Overrides)
	}
	for _, p := range d.EscalationPolicies {
		steps += len(p.Steps)
	}
	fmt.Fprintf(&b, "users               %d (contacts: %d)\n", len(d.Users), contacts)
	fmt.Fprintf(&b, "teams               %d (members: %d)\n", len(d.Teams), members)
	fmt.Fprintf(&b, "schedules           %d (layers: %d, overrides: %d)\n", len(d.Schedules), layers, overrides)
	fmt.Fprintf(&b, "escalation policies %d (steps: %d)\n", len(d.EscalationPolicies), steps)
	fmt.Fprintf(&b, "integrations        %d\n", len(d.Integrations))
	if d.OnCallHistory == nil {
		fmt.Fprintf(&b, "on-call history     not asked for (flag -history-from); it stays in the raw capture\n\n")
	} else {
		periods := 0
		for _, h := range *d.OnCallHistory {
			periods += len(h.Periods)
		}
		fmt.Fprintf(&b, "on-call history     %d time ranges (periods: %d)\n\n", len(*d.OnCallHistory), periods)
	}

	fmt.Fprintf(&b, "Not converted: %d\n", len(d.Skipped))
	for _, s := range d.Skipped {
		fmt.Fprintf(&b, "- %s\n", s.line())
	}
	fmt.Fprintf(&b, "\nNever converted by this version, and kept in the raw capture only: alert\n"+
		"filters and actions of integrations, postal addresses, Skype names and free-form\n"+
		"details of users.\n")
	return b.String()
}

func (s Skipped) line() string {
	var where []string
	if s.ParentID != "" {
		where = append(where, "in "+printable(s.ParentID))
	}
	if s.SourceFile != "" {
		where = append(where, "file "+printable(s.SourceFile))
	}
	place := ""
	if len(where) > 0 {
		place = " (" + strings.Join(where, ", ") + ")"
	}
	return fmt.Sprintf("%s %s%s: %s", s.Type, printable(s.ID), place, printable(s.Reason))
}

// printable quotes a text from the source that could break the line or send
// control codes to a terminal.
func printable(s string) string {
	if strings.ContainsFunc(s, func(r rune) bool { return !unicode.IsPrint(r) }) {
		return strconv.Quote(s)
	}
	return s
}
