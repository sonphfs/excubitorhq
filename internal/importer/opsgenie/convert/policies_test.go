// SPDX-License-Identifier: Apache-2.0

package convert

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestConvertEscalations(t *testing.T) {
	doc := convertDir(t, writeCapture(t, account()))
	check(t, "escalation policies", doc.EscalationPolicies, []EscalationPolicy{
		{
			ID: "e1", Name: "default", Description: "First", OwnerTeamID: ptr("t1"),
			Steps: []Step{
				{
					Position: 0, DelayMinutes: 0, Condition: "if_not_acknowledged", TargetSelection: "on_call",
					Target: Participant{Type: "schedule", ID: ptr("s1"), Name: "primary"},
				},
				{
					Position: 1, DelayMinutes: 120, Condition: "if_not_closed", TargetSelection: "team_admins",
					Target: Participant{Type: "team", ID: ptr("t1"), Name: "team-one"},
				},
			},
			Repeat: &Repeat{WaitMinutes: 5, Count: 2, ResetRecipientStates: ptr(true), CloseAlertAfterAll: ptr(false)},
		},
		{ID: "e2", Name: "empty", Steps: []Step{}},
	})
}

func TestConvertIntegrations(t *testing.T) {
	doc := convertDir(t, writeCapture(t, account()))
	check(t, "integrations", doc.Integrations, []Integration{
		{
			ID: "i1", Name: "monitoring", Type: "API", Enabled: true, OwnerTeamID: ptr("t1"),
			Global: ptr(false), SuppressNotifications: ptr(false),
			IgnoreRespondersFromPayload: ptr(true), IgnoreTeamsFromPayload: ptr(false),
			Responders: []Participant{
				{Type: "team", ID: ptr("t1"), Name: "team-one"},
				{Type: "user", ID: ptr("u2"), Name: "two@example.com"},
			},
			HasUnconvertedRules: true,
		},
		{ID: "i2", Name: "mail", Type: "Email", Enabled: false},
	})
	check(t, "skipped", doc.Skipped, []Skipped{})
}

func TestPoliciesThatCannotBeConverted(t *testing.T) {
	const file = "escalations/e1.json"
	rule := func(fields string) string { return `{"data":{"id":"e1","rules":[{` + fields + `}]}}` }
	step := func(reason string) Skipped {
		return Skipped{Type: "escalation_step", ID: "entry 0", ParentID: "e1", Reason: reason}
	}
	const recipient = `"recipient":{"type":"user","id":"u1"}`
	const delay = `"delay":{"timeAmount":1,"timeUnit":"minutes"}`

	checkBroken(t, map[string]broken{
		"no name":        {file, `{"data":{"name":""}}`, Skipped{Type: "escalation_policy", ID: "e1", Reason: "no name"}},
		"condition":      {file, rule(`"condition":"if-raining",` + delay + `,` + recipient), step(`"if-raining"`)},
		"notify type":    {file, rule(`"notifyType":"random",` + delay + `,` + recipient), step(`"random"`)},
		"delay unit":     {file, rule(`"delay":{"timeAmount":1,"timeUnit":"moons"},` + recipient), step(`"moons"`)},
		"no delay":       {file, rule(recipient), step("delay")},
		"huge delay":     {file, rule(`"delay":{"timeAmount":9000000000000000000,"timeUnit":"days"},` + recipient), step("out of range")},
		"no recipient":   {file, rule(delay), step("recipient")},
		"recipient type": {file, rule(delay + `,"recipient":{"type":"escalation","id":"e2"}`), step("not a user, schedule or team")},
		"repeat": {
			file, `{"data":{"id":"e1","repeat":{"waitInterval":-1}}}`,
			Skipped{Type: "other", ID: "repeat", ParentID: "e1", Reason: "negative"},
		},
		"integration without a type": {
			"integrations/i1.json", `{"data":{"name":"monitoring","type":""}}`,
			Skipped{Type: "integration", ID: "i1", Reason: "no type"},
		},
		"responder nobody knows": {
			"integrations/i1.json", `{"data":{"name":"monitoring","responders":[{"type":"team","name":"ghosts"}]}}`,
			Skipped{Type: "other", ID: "responder entry 0", ParentID: "i1", Reason: "no id"},
		},
	})
}

func TestANameThatTwoObjectsShareIsNotResolved(t *testing.T) {
	c := &converter{doc: &Document{Teams: []Team{{ID: "t1", Name: "twins"}, {ID: "t2", Name: "twins"}}}}
	got := c.responders(object{id: "i1"}, []byte(`[{"type":"team","name":"twins"}]`), c.names())
	if len(got) != 0 || len(c.doc.Skipped) != 1 {
		t.Errorf("responders = %+v, skipped = %+v, want the responder skipped", got, c.doc.Skipped)
	}
}

func TestSecretsOfAnIntegrationAreNotCopied(t *testing.T) {
	files := account()
	f := files["integrations/i1.json"]
	f.body = `{"data":{"name":"monitoring","apiKey":"a-secret-value","password":"a-secret-value"}}`
	files["integrations/i1.json"] = f
	doc := convertDir(t, writeCapture(t, files))
	if len(doc.Integrations) != 2 {
		t.Fatalf("integrations = %+v", doc.Integrations)
	}
	content, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(content), "a-secret-value") {
		t.Errorf("the document holds the secret: %s", content)
	}
}
