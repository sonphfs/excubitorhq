// SPDX-License-Identifier: Apache-2.0

package store

import (
	"context"
	"time"

	"github.com/sonphfs/excubitorhq/internal/escalation"
	"github.com/sonphfs/excubitorhq/internal/routing"
)

// Preview says what an alert that starts to fire would cause.
type Preview struct {
	Route    routing.Choice
	PolicyID string // empty for an integration without a default route
	// HeldUntil is when the escalation begins, if the alert waits for the
	// working hours of the team. It is zero otherwise.
	HeldUntil time.Time
	// First is what the escalation does when it begins. At is empty if it
	// reaches nobody.
	First escalation.Plan
}

// Preview works out whom a new alert of an integration would page at an
// instant that is not past. It follows the same rules as saveDecision and
// changes nothing. The function route chooses the rule, as in a Decision.
func (s *Store) Preview(ctx context.Context, organizationID, integrationID, severity string, at time.Time, route func(rules []routing.Rule, atWork bool) routing.Choice) (Preview, error) {
	from, err := s.Source(ctx, organizationID, integrationID)
	if err != nil {
		return Preview{}, err
	}
	work, err := s.nextWork(ctx, organizationID, integrationID, at)
	if err != nil {
		return Preview{}, translate(err)
	}
	p := Preview{Route: route(from.Rules, work.Equal(at)), PolicyID: from.PolicyID}
	if p.Route.Rule != routing.Default {
		p.PolicyID = p.Route.PolicyID
	}
	if severity == lowSeverity && work.After(at) {
		p.HeldUntil, at = work, work
	}
	var policy Policy
	if p.PolicyID != "" {
		if policy, err = s.Policy(ctx, organizationID, p.PolicyID); err != nil {
			return Preview{}, err
		}
	}
	people := &directory{people: map[string]person{}}
	p.First, err = escalation.Advance(policy.Policy, escalation.First, false, func(step escalation.Step) (escalation.Reach, error) {
		return s.reach(ctx, organizationID, step, at, people)
	})
	if err != nil {
		return Preview{}, translate(err)
	}
	return p, nil
}
