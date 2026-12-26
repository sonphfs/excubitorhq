// SPDX-License-Identifier: Apache-2.0

package expr

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"cel.dev/cel-go/cel"
)

// The limits of a condition. What it sees is small, and many of them can run
// for one alert, so their cost is far below that of a mapping, and keeps them
// short. The time allows for a machine that is overloaded, where a condition
// waits longer than it works: with too little of it an alert goes to the
// wrong people.
const (
	// MaxCondition is the length of a condition in characters.
	MaxCondition     = 2000
	maxConditionCost = 200_000
	maxConditionTime = 500 * time.Millisecond
)

// conditions is what a condition can use: the variables, and functions that
// only compute.
var conditions = sync.OnceValues(func() (*cel.Env, error) {
	return cel.NewCustomEnv(append(limits(MaxCondition),
		cel.Variable("title", cel.StringType),
		cel.Variable("severity", cel.StringType),
		cel.Variable("labels", cel.MapType(cel.StringType, cel.StringType)),
		cel.Variable("working_hours", cel.BoolType),
	)...)
})

// Facts are the variables of a condition.
type Facts struct {
	Title        string
	Severity     string
	Labels       map[string]string
	WorkingHours bool // whether the team is at work
}

// Condition is a compiled expression that is true or false. Many goroutines
// can use it at once.
type Condition struct{ expression }

// ErrNoLabel means that a condition uses a label that the alert does not have.
var ErrNoLabel = errors.New("the alert has no such label")

// CompileCondition checks a condition. The error is a CompileError if its
// author can correct it.
func CompileCondition(text string) (*Condition, error) {
	env, err := conditions()
	if err != nil {
		return nil, fmt.Errorf("prepare CEL: %w", err)
	}
	compiled, err := compile(env, text, cel.BoolType, "true or false")
	if err != nil {
		return nil, err
	}
	compiled.maxCost, compiled.maxTime = maxConditionCost, maxConditionTime
	return &Condition{compiled}, nil
}

// Met evaluates the condition. The error can be shown to its author.
func (c *Condition) Met(ctx context.Context, f Facts) (bool, error) {
	labels := f.Labels
	if labels == nil {
		labels = map[string]string{}
	}
	out, err := c.eval(ctx, map[string]any{"title": f.Title, "severity": f.Severity, "labels": labels, "working_hours": f.WorkingHours})
	if err != nil {
		reason := cut(clean(err.Error()), maxReason)
		if name, found := strings.CutPrefix(reason, "no such key: "); found {
			return false, fmt.Errorf("%w: %s", ErrNoLabel, name)
		}
		return false, errors.New(reason)
	}
	met, ok := out.Value().(bool)
	if !ok {
		return false, fmt.Errorf("the result is a %T, not true or false", out.Value())
	}
	return met, nil
}
