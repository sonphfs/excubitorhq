// SPDX-License-Identifier: Apache-2.0

// Package routing chooses the escalation policy of an alert
// (docs/specs/routing.md). It works on its arguments only (ADR-0015).
package routing

// Rule sends the alerts that meet a condition to an escalation policy.
type Rule struct {
	Condition string // in CEL
	PolicyID  string
}

// Default stands for the default route in a Choice.
const Default = -1

// Choice says where an alert goes, and why.
type Choice struct {
	Rule     int    // the index of the rule that decided, or Default
	PolicyID string // of that rule; empty for Default
	// Failures are the rules before it that could not be evaluated. They
	// count as not met.
	Failures []Failure
}

// Failure is a rule that could not be evaluated.
type Failure struct {
	Rule int
	Err  error
}

// Choose returns the first rule whose condition is met. Without one the alert
// takes the default route, so every alert has a route.
func Choose(rules []Rule, met func(condition string) (bool, error)) Choice {
	c := Choice{Rule: Default}
	for i, rule := range rules {
		yes, err := met(rule.Condition)
		if err != nil {
			c.Failures = append(c.Failures, Failure{i, err})
		} else if yes {
			c.Rule, c.PolicyID = i, rule.PolicyID
			break
		}
	}
	return c
}
