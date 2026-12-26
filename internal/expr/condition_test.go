// SPDX-License-Identifier: Apache-2.0

package expr

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
)

func TestAConditionChoosesAlerts(t *testing.T) {
	t.Parallel()
	facts := Facts{Title: "Disk is full", Severity: Warning, Labels: map[string]string{"env": "prod", "team-name": "db"}, WorkingHours: true}
	for condition, want := range map[string]bool{
		`true`:                             true,
		`severity == "warning"`:            true,
		`severity in ["critical", "info"]`: false,
		`labels.env == "prod" && severity != "info"`:     true,
		`labels["team-name"].startsWith("web")`:          false,
		`"region" in labels`:                             false,
		`has(labels.env)`:                                true,
		`labels.?region.orValue("eu") == "eu"`:           true,
		`severity == "warning" || labels.region == "eu"`: true,
		`labels.region == "eu" || severity == "warning"`: true,
		`title.matches("(?i)disk") && working_hours`:     true,
		`labels.exists(name, labels[name] == "db")`:      true,
		`!working_hours`:                                 false,
	} {
		c, err := CompileCondition(condition)
		if err != nil {
			t.Errorf("%s: %v", condition, err)
			continue
		}
		if got, err := c.Met(t.Context(), facts); err != nil || got != want {
			t.Errorf("%s: %v, %v; want %v", condition, got, err, want)
		}
	}
}

func TestAConditionWithAMissingLabelIsNotMet(t *testing.T) {
	t.Parallel()
	for _, condition := range []string{`labels.region == "eu"`, `labels.region != "eu"`, `labels["region"].size() > 0`} {
		c, err := CompileCondition(condition)
		if err != nil {
			t.Fatal(err)
		}
		for _, facts := range []Facts{{}, {Labels: map[string]string{"env": "prod"}}} {
			if got, err := c.Met(t.Context(), facts); got || !errors.Is(err, ErrNoLabel) || !strings.Contains(err.Error(), "region") {
				t.Errorf("%s: %v, %v", condition, got, err)
			}
		}
	}
}

func TestConditionsThatAreRefused(t *testing.T) {
	t.Parallel()
	for condition, reason := range map[string]string{
		``:                                   "mismatched input",
		`severity`:                           "the result must be true or false, not string",
		`payload.name == "x"`:                "undeclared reference to 'payload'",
		`severity == 1`:                      "no matching overload",
		`labels.env = "prod"`:                "token recognition error",
		`Alert{title: "x"}.title == "x"`:     "undeclared reference",
		`title.replace("a", title) == title`: "undeclared reference to 'replace'",
		`"` + strings.Repeat("x", MaxCondition) + `" == title`: "size exceeds limit",
	} {
		_, err := CompileCondition(condition)
		if mistake, ok := errors.AsType[*CompileError](err); !ok || !strings.Contains(mistake.Reason, reason) {
			t.Errorf("%.60s: got %.200v, want %q", condition, err, reason)
		}
	}
}

// On a machine that is overloaded the time can be over before a condition
// has begun. One that comes to a result has a result.
func TestAConditionThatIsLateCounts(t *testing.T) {
	t.Parallel()
	for condition, want := range map[string]string{
		`working_hours`: "true <nil>",
		`labels.exists(name, labels[name] == "db")`: "false " + errTooMuchWork.Error(),
	} {
		c, err := CompileCondition(condition)
		if err != nil {
			t.Fatal(err)
		}
		c.maxTime = 1
		met, err := c.Met(t.Context(), Facts{WorkingHours: true, Labels: map[string]string{"team": "db"}})
		if got := fmt.Sprint(met, " ", err); got != want {
			t.Errorf("%s: %s, want %s", condition, got, want)
		}
	}
}

// It fails under the race detector if a mistake is described without a lock.
func TestManyGoroutinesCompileAtOnce(t *testing.T) {
	t.Parallel()
	var running sync.WaitGroup
	for range 8 {
		running.Go(func() {
			if _, err := CompileCondition(`Alert{title: "x"}.title == "x"`); err == nil {
				t.Error("a mistake is accepted")
			}
			if _, err := CompileCondition(`labels.exists(name, name == "x")`); err != nil {
				t.Error(err)
			}
		})
	}
	running.Wait()
}

// The largest labels that an alert can have, and work that never ends.
func TestAHostileConditionIsStopped(t *testing.T) {
	t.Parallel()
	facts := Facts{Labels: map[string]string{}}
	for i := range maxLabels {
		facts.Labels[strings.Repeat(string(rune('a'+i%26)), i+1)] = strings.Repeat("x", maxLabelValue)
	}
	for _, condition := range []string{
		`labels.all(a, labels.all(b, labels.all(c, labels.all(d, labels[a] + labels[b] + labels[c] + labels[d] != ""))))`,
		`labels.all(a, labels.all(b, !labels[a].matches("(.*a.*a){10}b")))`,
	} {
		c, err := CompileCondition(condition)
		if err != nil {
			t.Fatal(err)
		}
		if got, err := c.Met(t.Context(), facts); got || err == nil {
			t.Errorf("%s: %v, %v", condition, got, err)
		}
	}
}
