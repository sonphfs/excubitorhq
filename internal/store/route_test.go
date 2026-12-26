// SPDX-License-Identifier: Apache-2.0

package store_test

import (
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/sonphfs/excubitorhq/internal/escalation"
	"github.com/sonphfs/excubitorhq/internal/routing"
	"github.com/sonphfs/excubitorhq/internal/store"
)

// routed decides like toPolicy, with conditions that are a severity, a
// title, "work" or "rest".
func routed(e store.Event) store.Decision {
	d := toPolicy(e)
	d.Route = func(rules []routing.Rule, atWork bool) routing.Choice {
		return routing.Choose(rules, func(condition string) (bool, error) {
			return condition == d.Alert.Severity || condition == d.Alert.Title || condition == map[bool]string{true: "work", false: "rest"}[atWork], nil
		})
	}
	return d
}

func (o *office) receiveRouted(t *testing.T, at float64, payload string) {
	t.Helper()
	insertAt(t, o.Store, minute(at), payload)
	if _, err := o.ProcessInbox(t.Context(), org, minute(at), 10, routed); err != nil {
		t.Fatal(err)
	}
}

// addRules creates a policy for each pair of a condition and a target, and
// puts these rules before the default policy. It returns the policies.
func (o *office) addRules(t *testing.T, pairs ...string) []string {
	t.Helper()
	var rules []routing.Rule
	var ids []string
	for i := 0; i < len(pairs); i += 2 {
		p, err := o.CreatePolicy(t.Context(), org, store.Policy{TeamID: o.schedule.TeamID, Name: pairs[i], Policy: escalation.Policy{Steps: o.steps(pairs[i+1])}}, start)
		if err != nil {
			t.Fatal(err)
		}
		rules, ids = append(rules, routing.Rule{Condition: pairs[i], PolicyID: p.ID}), append(ids, p.ID)
	}
	o.setRules(t, rules)
	return ids
}

func (o *office) setRules(t *testing.T, rules []routing.Rule) {
	t.Helper()
	if _, err := o.UpdateSource(t.Context(), org, store.Default.ID, start, func(v *store.Source) { v.Rules = rules }); err != nil {
		t.Fatal(err)
	}
}

// Requirement B5 (full routing). The default policy pages ann.
func TestAnAlertTakesTheFirstRuleThatIsMet(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		rules   []string
		payload string
		want    string
	}{
		"no rules":                   {nil, "a firing", "0 ann page 1.1"},
		"none is met":                {[]string{"warning", "bob"}, "a firing", "0 ann page 1.1"},
		"one is met":                 {[]string{"warning", "dan", "critical", "bob"}, "a firing", "0 bob page 1.1"},
		"two are met":                {[]string{"alert a", "dan", "critical", "bob"}, "a firing", "0 dan page 1.1"},
		"in working hours":           {[]string{"rest", "bob", "work", "dan"}, "a firing", "0 bob page 1.1"},
		"a rule that pages a chat":   {[]string{"critical", "chat"}, "a firing", "0 chat page 1.1"},
		"a rule that reaches nobody": {[]string{"critical", "eve"}, "a firing", "0 shared unclaimed 1.1 eve[eve]"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			o := newOffice(t, 0, "ann")
			o.keepHours(t) // from minute 60 to minute 90
			o.addRules(t, tt.rules...)
			o.receiveRouted(t, 0, tt.payload)
			o.want(t, tt.want)
		})
	}
}

// The route belongs to the time that a group fires, whatever happens to the
// rules in the meantime.
func TestAGroupKeepsItsRoute(t *testing.T) {
	t.Parallel()
	o := newOffice(t, 0, "ann")
	exec(t, o.pool, "UPDATE escalation_policy SET ack_timeout_seconds = 300")
	policies := o.addRules(t, "critical", "bob")
	exec(t, o.pool, "UPDATE escalation_policy SET ack_timeout_seconds = 600 WHERE id = $1", policies[0])
	o.receiveRouted(t, 0, "a firing")
	o.act(t, 0.5, "ack")
	if got := o.timers(t); got != "acknowledgement_expiry 10.5" { // of its own policy
		t.Error(got)
	}
	o.setRules(t, nil)
	o.pass(t, 10.5, 10.5)
	o.want(t, "0 bob page 1.1", "10.5 bob page 1.1")

	// The next time it fires, the present rules count.
	o.receiveRouted(t, 11, "a resolved")
	o.receiveRouted(t, 12, "a firing")
	o.want(t, "0 bob page 1.1", "10.5 bob page 1.1", "11 shared a resolved", "12 ann page 1.1")
}

func TestAGroupWhosePolicyIsDeletedTakesTheDefaultRoute(t *testing.T) {
	t.Parallel()
	o := newOffice(t, 0, "ann")
	policies := o.addRules(t, "critical", "bob")
	o.receiveRouted(t, 0, "a firing")
	o.act(t, 0.5, "ack")
	if err := o.DeletePolicy(t.Context(), org, policies[0]); !errors.Is(err, store.ErrInUse) {
		t.Errorf("a policy of a rule: %v", err)
	}
	o.setRules(t, nil)
	if err := o.DeletePolicy(t.Context(), org, policies[0]); err != nil {
		t.Fatal(err)
	}
	o.pass(t, 30.5, 30.5)
	o.want(t, "0 bob page 1.1", "30.5 ann page 1.1")
}

// An alert that waits for working hours keeps its route, and gets a new one
// if it becomes worse.
func TestRoutesOfAHeldAlert(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		second string
		want   []string
	}{
		"it stays":      {"a info", []string{"60 bob page 1.1"}},
		"it gets worse": {"a warning", []string{"20 dan page 1.1", "21 shared unclaimed"}},
		"far worse":     {"a firing", []string{"20 ann page 1.1", "21 shared unclaimed"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			o := newOffice(t, 0, "ann")
			o.keepHours(t)
			o.addRules(t, "info", "bob", "warning", "dan")
			o.receiveRouted(t, 10, "a info")
			o.receiveRouted(t, 20, tt.second)
			o.pass(t, 20, 60)
			o.want(t, tt.want...)
		})
	}
}

// Without a default policy, the chat of the server gets what no rule takes.
func TestRulesWithoutADefaultPolicy(t *testing.T) {
	t.Parallel()
	o := newOffice(t, 0, "ann")
	o.addRules(t, "warning", "bob")
	exec(t, o.pool, "UPDATE integration SET escalation_policy_id = NULL")
	o.receiveRouted(t, 0, "a firing")
	o.receiveRouted(t, 1, "b warning")
	o.receiveRouted(t, 2, "b resolved")
	o.want(t, "0 server a firing", "1 bob page 1.1", "2 shared b resolved")
}

func TestRulesOfAnIntegration(t *testing.T) {
	t.Parallel()
	o := newOffice(t, 0, "ann")
	o.addRules(t, "critical", "bob", "warning", "dan")
	list, err := o.Sources(t.Context(), org, "", 10)
	if err != nil || len(list) != 1 || len(list[0].Rules) != 2 || list[0].Rules[1].Condition != "warning" {
		t.Errorf("%+v, %v", list, err)
	}
	_, err = o.UpdateSource(t.Context(), org, store.Default.ID, start, func(v *store.Source) {
		v.Rules = []routing.Rule{v.Rules[0], {Condition: "x", PolicyID: uuid.NewString()}}
	})
	if at, ok := errors.AsType[*store.RuleError](err); !ok || at.Index != 1 || !errors.Is(err, store.ErrNoPolicy) {
		t.Errorf("a policy that does not exist: %v", err)
	}
	if v, err := o.Source(t.Context(), org, store.Default.ID); err != nil || len(v.Rules) != 2 || v.Rules[1].Condition != "warning" {
		t.Errorf("after the mistake: %+v, %v", v, err)
	}
}
