// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/sonphfs/excubitorhq/internal/escalation"
	"github.com/sonphfs/excubitorhq/internal/store"
)

// voice is how the engine speaks to people.
func (e *Engine) voice() store.Voice {
	return store.Voice{Channel: "telegram", Recipient: e.ChatID, Texts: texts{}}
}

// EscalationStep runs the step of an escalation that falls due. It is the
// TimerHandler of store.EscalationStep.
func (e *Engine) EscalationStep(ctx context.Context, tx *store.Store, t store.Timer, now time.Time) error {
	return tx.RunStep(ctx, e.OrganizationID, t, now, e.voice())
}

// texts words the messages T1, T2, T4 and T5 of docs/specs/messages.md. The
// buttons and the rest of the layout follow with EXC-216.
type texts struct{}

func (texts) Page(g store.GroupDetails) string {
	var text strings.Builder
	fmt.Fprintf(&text, "FIRING %s\n%s\n\n", g.Severity, g.Title)
	about(&text, g)
	writeLabels(&text, g.Labels)
	fmt.Fprintf(&text, "Escalation: step %d of %d, loop %d of %d\n", g.At.Step, g.Steps, g.At.Loop, g.Loops)
	text.WriteString("Alert group: " + g.ID)
	return text.String()
}

func (texts) Skipped(g store.GroupDetails, skipped []store.Skip) string {
	var text strings.Builder
	text.WriteString("STEP SKIPPED\n" + g.Title + "\n\n")
	reasons(&text, g, skipped)
	if g.Service != "" {
		text.WriteString("Service: " + g.Service + "\n")
	}
	text.WriteString("Alert group: " + g.ID)
	return text.String()
}

func (texts) Unclaimed(g store.GroupDetails, skipped []store.Skip) string {
	var text strings.Builder
	fmt.Fprintf(&text, "UNCLAIMED %s\n%s\n\n", g.Severity, g.Title)
	if g.Policy == "" {
		text.WriteString("The escalation policy was deleted before anybody acknowledged.\n")
	} else {
		fmt.Fprintf(&text, "Nobody acknowledged. Policy %s ended in loop %d of %d.\n", g.Policy, min(g.At.Loop, g.Loops), g.Loops)
	}
	reasons(&text, g, skipped)
	about(&text, g)
	text.WriteString("Alert group: " + g.ID)
	return text.String()
}

func about(text *strings.Builder, g store.GroupDetails) {
	if g.Service != "" {
		text.WriteString("Service: " + g.Service + "\n")
	}
	fmt.Fprintf(text, "Started: %s\nEvents: %d\n", g.StartedAt.UTC().Format(timeFormat), g.Events)
}

func reasons(text *strings.Builder, g store.GroupDetails, skipped []store.Skip) {
	for _, skip := range skipped {
		reason := strings.Join(skip.People, ", ") + " has no usable paging channel"
		switch {
		case skip.Failed:
			reason = "delivery to " + strings.Join(skip.People, ", ") + " failed on every channel"
		case len(skip.People) > 1:
			reason = strings.Join(skip.People, ", ") + " have no usable paging channel"
		case len(skip.People) == 0 && skip.Kind == escalation.Schedule:
			reason = "nobody is on call in schedule " + skip.Target
		case len(skip.People) == 0:
			reason = "nobody is in team " + skip.Target
		}
		fmt.Fprintf(text, "Step %d of %d, loop %d of %d: %s\n", skip.At.Step, g.Steps, skip.At.Loop, g.Loops, reason)
	}
}

func writeLabels(text *strings.Builder, all map[string]string) {
	if len(all) == 0 {
		return
	}
	var labels []string
	for _, name := range slices.Sorted(maps.Keys(all)) {
		labels = append(labels, name+"="+all[name])
	}
	text.WriteString("Labels: " + strings.Join(labels, ", ") + "\n")
}
