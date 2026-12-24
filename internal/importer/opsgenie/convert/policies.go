// SPDX-License-Identifier: Apache-2.0

package convert

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/sonphfs/excubitorhq/internal/importer/opsgenie"
)

// escalations converts escalation policies (backlog task EXC-140).
func (c *converter) escalations() {
	for _, o := range c.objects("escalation_policy", opsgenie.KindEscalationList, opsgenie.KindEscalation) {
		var src struct {
			Name        string `json:"name"`
			Description string `json:"description"`
			OwnerTeam   struct {
				ID string `json:"id"`
			} `json:"ownerTeam"`
			Rules  json.RawMessage `json:"rules"`
			Repeat json.RawMessage `json:"repeat"`
		}
		err := o.into(&src)
		if err == nil && src.Name == "" {
			err = errors.New("has no name")
		}
		if err != nil {
			c.skip(Skipped{Type: "escalation_policy", ID: o.id, SourceFile: o.path, Reason: "The escalation " + err.Error() + "."})
			continue
		}
		repeat, err := convertRepeat(src.Repeat)
		if err != nil {
			c.skip(Skipped{Type: "other", ID: "repeat", ParentID: o.id, SourceFile: o.path, Reason: "The repeat setting " + err.Error() + "."})
		}
		c.doc.EscalationPolicies = append(c.doc.EscalationPolicies, EscalationPolicy{
			ID:          o.id,
			Name:        src.Name,
			Description: src.Description,
			OwnerTeamID: optionalID(src.OwnerTeam.ID),
			Steps:       c.steps(o, src.Rules),
			Repeat:      repeat,
		})
	}
}

func (c *converter) steps(o object, raw json.RawMessage) []Step {
	steps := []Step{}
	entries, err := decode[[]json.RawMessage](raw)
	if err != nil {
		c.skip(Skipped{Type: "escalation_step", ID: "all steps", ParentID: o.id, SourceFile: o.path, Reason: "The rule list " + err.Error() + "."})
	}
	for i, entry := range entries {
		step, err := convertStep(i, entry)
		if err != nil {
			c.skip(Skipped{Type: "escalation_step", ID: position(i), ParentID: o.id, SourceFile: o.path, Reason: "The rule " + err.Error() + "."})
			continue
		}
		steps = append(steps, step)
	}
	return steps
}

var (
	conditions = map[string]string{
		"":              "if_not_acknowledged", // the documented default
		"if-not-acked":  "if_not_acknowledged",
		"if-not-closed": "if_not_closed",
	}
	selections = map[string]string{
		"":         "on_call", // the documented default
		"default":  "on_call",
		"next":     "next_on_call",
		"previous": "previous_on_call",
		"users":    "team_members",
		"admins":   "team_admins",
		"all":      "team_all",
	}
	minutesPerUnit = map[string]int{"": 1, "minutes": 1, "hours": 60, "days": 24 * 60}
)

// maxDelay is far above any useful delay and keeps the conversion to minutes
// from overflowing.
const maxDelay = 1_000_000

func convertStep(index int, raw json.RawMessage) (Step, error) {
	src, err := decode[struct {
		Condition  string `json:"condition"`
		NotifyType string `json:"notifyType"`
		Delay      struct {
			Amount *int   `json:"timeAmount"`
			Unit   string `json:"timeUnit"`
		} `json:"delay"`
		Recipient json.RawMessage `json:"recipient"`
	}](raw)
	if err != nil {
		return Step{}, err
	}
	step := Step{Position: index}
	var ok bool
	if step.Condition, ok = conditions[src.Condition]; !ok {
		return step, fmt.Errorf("has the unknown condition %q", src.Condition)
	}
	if step.TargetSelection, ok = selections[src.NotifyType]; !ok {
		return step, fmt.Errorf("has the unknown notify type %q", src.NotifyType)
	}
	perUnit, ok := minutesPerUnit[src.Delay.Unit]
	if !ok {
		return step, fmt.Errorf("has a delay in the unknown unit %q", src.Delay.Unit)
	}
	if src.Delay.Amount == nil || *src.Delay.Amount < 0 || *src.Delay.Amount > maxDelay {
		return step, errors.New("has a delay that is missing or out of range")
	}
	step.DelayMinutes = *src.Delay.Amount * perUnit
	if step.Target, err = convertParticipant(src.Recipient); err != nil {
		return step, fmt.Errorf("has a recipient that %w", err)
	}
	if step.Target.Type != "user" && step.Target.Type != "schedule" && step.Target.Type != "team" {
		return step, fmt.Errorf("has a recipient of the type %q, which is not a user, schedule or team", step.Target.Type)
	}
	return step, nil
}

func convertRepeat(raw json.RawMessage) (*Repeat, error) {
	src, err := decode[*struct {
		Wait  int   `json:"waitInterval"`
		Count *int  `json:"count"`
		Reset *bool `json:"resetRecipientStates"`
		Close *bool `json:"closeAlertAfterAll"`
	}](raw)
	if err != nil || src == nil {
		return nil, err
	}
	count := 1 // the documented default
	if src.Count != nil {
		count = *src.Count
	}
	if src.Wait < 0 || count < 0 {
		return nil, errors.New("holds a negative number")
	}
	return &Repeat{WaitMinutes: src.Wait, Count: count, ResetRecipientStates: src.Reset, CloseAlertAfterAll: src.Close}, nil
}

// integrations converts integrations (backlog task EXC-140). It runs last,
// because a responder can refer to any other object by its name.
func (c *converter) integrations() {
	names := c.names()
	for _, o := range c.objects("integration", opsgenie.KindIntegrationList, opsgenie.KindIntegration) {
		var src struct {
			Name             string          `json:"name"`
			Type             string          `json:"type"`
			Enabled          *bool           `json:"enabled"`
			TeamID           string          `json:"teamId"`
			Global           *bool           `json:"isGlobal"`
			Suppress         *bool           `json:"suppressNotifications"`
			IgnoreResponders *bool           `json:"ignoreRespondersFromPayload"`
			IgnoreTeams      *bool           `json:"ignoreTeamsFromPayload"`
			Responders       json.RawMessage `json:"responders"`
		}
		err := o.into(&src)
		switch {
		case err != nil:
		case src.Name == "":
			err = errors.New("has no name")
		case src.Type == "":
			err = errors.New("has no type")
		case src.Enabled == nil:
			err = errors.New("does not say whether it is enabled")
		}
		if err != nil {
			c.skip(Skipped{Type: "integration", ID: o.id, SourceFile: o.path, Reason: "The integration " + err.Error() + "."})
			continue
		}
		c.doc.Integrations = append(c.doc.Integrations, Integration{
			ID:                          o.id,
			Name:                        src.Name,
			Type:                        src.Type,
			Enabled:                     *src.Enabled,
			OwnerTeamID:                 optionalID(src.TeamID),
			Global:                      src.Global,
			SuppressNotifications:       src.Suppress,
			IgnoreRespondersFromPayload: src.IgnoreResponders,
			IgnoreTeamsFromPayload:      src.IgnoreTeams,
			Responders:                  c.responders(o, src.Responders, names),
			HasUnconvertedRules: holdsRules(o.fields["alertFilter"]) ||
				holdsRules(o.fields["alertActions"]) || holdsRules(o.fields["sendAlertActions"]),
		})
	}
}

// holdsRules reports whether a field is present and not empty.
func holdsRules(raw json.RawMessage) bool {
	switch string(bytes.TrimSpace(raw)) {
	case "", "null", "false", "[]", "{}", `""`:
		return false
	}
	return true
}

// reference is the type and the name of an object.
type reference struct{ kind, name string }

// names maps the name of every converted object to its id. A name that two
// objects share maps to an empty id, because it does not say which is meant.
func (c *converter) names() map[reference]string {
	names := make(map[reference]string)
	add := func(kind, name, id string) {
		r := reference{kind, name}
		if _, ok := names[r]; ok {
			id = ""
		}
		names[r] = id
	}
	for _, u := range c.doc.Users {
		add("user", u.LoginEmail, u.ID)
	}
	for _, t := range c.doc.Teams {
		add("team", t.Name, t.ID)
	}
	for _, s := range c.doc.Schedules {
		add("schedule", s.Name, s.ID)
	}
	for _, p := range c.doc.EscalationPolicies {
		add("escalation_policy", p.Name, p.ID)
	}
	return names
}

func (c *converter) responders(o object, raw json.RawMessage, names map[reference]string) []Participant {
	var responders []Participant
	entries, err := decode[[]json.RawMessage](raw)
	if err != nil {
		c.skip(Skipped{Type: "other", ID: "all responders", ParentID: o.id, SourceFile: o.path, Reason: "The responder list " + err.Error() + "."})
	}
	for i, entry := range entries {
		p, err := convertParticipant(entry)
		if errors.Is(err, errNoID) {
			if p.ID = optionalID(names[reference{p.Type, p.Name}]); p.ID != nil {
				err = nil
			}
		}
		if err != nil {
			c.skip(Skipped{Type: "other", ID: "responder " + position(i), ParentID: o.id, SourceFile: o.path, Reason: "The responder " + err.Error() + "."})
			continue
		}
		responders = append(responders, p)
	}
	return responders
}
