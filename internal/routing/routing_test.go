// SPDX-License-Identifier: Apache-2.0

package routing_test

import (
	"errors"
	"testing"

	"github.com/sonphfs/excubitorhq/internal/routing"
)

func TestTheFirstRuleWins(t *testing.T) {
	t.Parallel()
	met := func(condition string) (bool, error) {
		if condition == "broken" {
			return true, errors.New("no such thing")
		}
		return condition == "yes", nil
	}
	for name, tt := range map[string]struct {
		conditions []string
		rule       int
		policy     string
		failures   int
	}{
		"no rules":              {nil, routing.Default, "", 0},
		"none is met":           {[]string{"no", "no"}, routing.Default, "", 0},
		"one is met":            {[]string{"no", "yes"}, 1, "1", 0},
		"two are met":           {[]string{"yes", "yes"}, 0, "0", 0},
		"a broken one is not":   {[]string{"broken", "yes"}, 1, "1", 1},
		"all are broken":        {[]string{"broken", "broken"}, routing.Default, "", 2},
		"a broken one after it": {[]string{"yes", "broken"}, 0, "0", 0},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var rules []routing.Rule
			for i, condition := range tt.conditions {
				rules = append(rules, routing.Rule{Condition: condition, PolicyID: string(rune('0' + i))})
			}
			got := routing.Choose(rules, met)
			if got.Rule != tt.rule || got.PolicyID != tt.policy || len(got.Failures) != tt.failures {
				t.Errorf("%+v", got)
			}
		})
	}
}
