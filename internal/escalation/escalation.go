// SPDX-License-Identifier: Apache-2.0

// Package escalation decides whom an alert group pages next. It only
// computes: the caller reads the policy, finds the people of a step, and
// stores the result. The codes E01 to E34 are the rows of
// docs/specs/escalation-decision-table.md.
package escalation

import "time"

// The limits of a policy (requirement B4).
const (
	MinWait   = time.Minute
	MaxWait   = time.Hour
	MaxRepeat = 5
)

// TargetKind says what a step points to.
type TargetKind string

// The targets of a step.
const (
	Schedule    TargetKind = "schedule" // who is on call at the moment of the step
	User        TargetKind = "user"
	Team        TargetKind = "team" // every member
	ChatChannel TargetKind = "chat_channel"
)

// Policy is a list of steps. A run goes through it once, and Repeat times
// more while nobody acknowledges.
type Policy struct {
	Repeat int
	Steps  []Step
}

// Step pages its target and then waits for an acknowledgement.
type Step struct {
	Kind     TargetKind
	TargetID string
	Wait     time.Duration
}

// Position is a place in a run. Both numbers start at 1. A step after the
// last one stands for the end of the loop.
type Position struct {
	Loop int
	Step int
}

// First is where a run begins.
var First = Position{Loop: 1, Step: 1}

// Reach is what a target means at one moment.
type Reach struct {
	UserIDs     []string // people with a usable paging channel
	Unreachable []string // people without one
	ChatChannel string   // set if the target is a chat channel
}

// Notice tells the shared channel of the team that a step did not page
// everybody it should. Nobody is on call if UserIDs is empty.
type Notice struct {
	At      Position
	UserIDs []string // those who have no usable paging channel
}

// Plan is what has to happen now, and when to ask again.
type Plan struct {
	// The step that pages, and whom. At is empty if none does.
	At          Position
	UserIDs     []string
	ChatChannel string

	Notices []Notice

	// Exhausted means that the run is over and nobody acknowledged.
	// Otherwise Next falls due after Wait.
	Exhausted bool
	Next      Position
	Wait      time.Duration
}

// Advance runs a policy from the step at which falls due, until a step pages
// somebody or the run is over. Paged says whether an earlier step of the
// same loop has paged somebody. Reach finds the people of a step.
func Advance(p Policy, at Position, paged bool, reach func(Step) (Reach, error)) (Plan, error) {
	var plan Plan
	for ; ; at.Step++ {
		if at.Step > len(p.Steps) { // also if the policy became shorter (E34)
			// Another loop that pages nobody would not help (E13).
			if !paged || at.Loop > p.Repeat {
				plan.Exhausted = true
				return plan, nil
			}
			at, paged = Position{Loop: at.Loop + 1, Step: 1}, false
		}
		step := p.Steps[at.Step-1]
		found, err := reach(step)
		if err != nil {
			return Plan{}, err
		}
		works := found.ChatChannel != "" || len(found.UserIDs) > 0
		if !works || len(found.Unreachable) > 0 {
			plan.Notices = append(plan.Notices, Notice{At: at, UserIDs: found.Unreachable})
		}
		if works {
			plan.At, plan.UserIDs, plan.ChatChannel = at, found.UserIDs, found.ChatChannel
			plan.Next, plan.Wait = Position{Loop: at.Loop, Step: at.Step + 1}, step.Wait
			return plan, nil
		}
	}
}
