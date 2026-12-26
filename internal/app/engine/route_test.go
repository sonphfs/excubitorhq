// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"bytes"
	"log/slog"
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/sonphfs/excubitorhq/internal/expr"
	"github.com/sonphfs/excubitorhq/internal/routing"
	"github.com/sonphfs/excubitorhq/internal/store"
)

func TestTheRouteOfAPayload(t *testing.T) {
	t.Parallel()
	var log bytes.Buffer
	e := &Engine{Logger: slog.New(slog.NewTextHandler(&log, nil))}
	rules := []routing.Rule{
		{Condition: `labels.region == "eu"`, PolicyID: "eu"},
		{Condition: `int(labels.env) > 1`, PolicyID: "number"},
		{Condition: `severity == "critical" && !working_hours`, PolicyID: "night"},
		{Condition: `a mistake`, PolicyID: "mistake"},
		{Condition: `labels.env == "prod"`, PolicyID: "prod"},
	}
	for payload, want := range map[string]string{
		`{"title": "x", "labels": {"region": "eu"}}`:                       "eu",
		`{"title": "x", "labels": {"env": "prod"}}`:                        "night",
		`{"title": "x", "severity": "warning", "labels": {"env": "prod"}}`: "prod",
		`{"title": "x", "severity": "warning"}`:                            "",
	} {
		d := e.decide(t.Context(), store.Event{IntegrationID: "i", Payload: []byte(payload), SourceType: "generic"})
		if d.Alert == nil {
			t.Fatal(d.MappingError)
		}
		if got := d.Route(rules, false); got.PolicyID != want || (got.Rule == routing.Default) != (want == "") {
			t.Errorf("%s: %+v, want %s", payload, got, want)
		}
	}
	if text := log.String(); !strings.Contains(text, "rule=2") || !strings.Contains(text, "rule=4") || strings.Contains(text, "rule=1") || strings.Contains(text, "prod") {
		t.Errorf("log %s", text)
	}
}

// The invariant of requirement B5: whatever the rules and the alert are, the
// alert has a route, and it is the first that is met (EXC-387).
func TestNoAlertIsWithoutARoute(t *testing.T) {
	t.Parallel()
	seed := rand.Uint64() //nolint:gosec // test data

	random := rand.New(rand.NewPCG(seed, 0)) //nolint:gosec // test data
	e := &Engine{Logger: slog.New(slog.DiscardHandler)}
	pick := func(texts ...string) string { return texts[random.IntN(len(texts))] }
	// Conditions with what they should say. A label that is missing makes
	// them false, and so does one that is no number.
	type condition struct {
		text string
		met  func(a expr.Alert, atWork bool) bool
	}
	conditions := []condition{
		{`severity == "critical"`, func(a expr.Alert, _ bool) bool { return a.Severity == expr.Critical }},
		{`severity != "info"`, func(a expr.Alert, _ bool) bool { return a.Severity != expr.Info }},
		{`working_hours`, func(_ expr.Alert, atWork bool) bool { return atWork }},
		{`!working_hours && severity == "warning"`, func(a expr.Alert, atWork bool) bool { return !atWork && a.Severity == expr.Warning }},
		{`labels.env == "prod"`, func(a expr.Alert, _ bool) bool { return a.Labels["env"] == "prod" }},
		{`labels.env != "prod"`, func(a expr.Alert, _ bool) bool { env, found := a.Labels["env"]; return found && env != "prod" }},
		{`"team" in labels && labels.team.startsWith("d")`, func(a expr.Alert, _ bool) bool { return strings.HasPrefix(a.Labels["team"], "d") }},
		{`int(labels.team) > 0`, func(a expr.Alert, _ bool) bool { return a.Labels["team"] == "7" }},
		{`title.contains("disk")`, func(a expr.Alert, _ bool) bool { return strings.Contains(a.Title, "disk") }},
		{`not a condition`, func(expr.Alert, bool) bool { return false }},
		{`false`, func(expr.Alert, bool) bool { return false }},
	}
	defaults := 0
	for range 10_000 {
		a := expr.Alert{Title: pick("disk", "the disk is full", "cpu", ""), Severity: pick(expr.Critical, expr.Warning, expr.Info), Labels: map[string]string{}}
		for _, name := range []string{"env", "team"} {
			if random.IntN(3) > 0 {
				a.Labels[name] = pick("prod", "db", "7", "")
			}
		}
		atWork := random.IntN(2) == 0
		rules, want := make([]routing.Rule, random.IntN(6)), routing.Default
		for i := range rules {
			c := conditions[random.IntN(len(conditions))]
			rules[i] = routing.Rule{Condition: c.text, PolicyID: pick("p", "q")}
			if want == routing.Default && c.met(a, atWork) {
				want = i
			}
		}
		got := e.route(t.Context(), store.Event{}, a, rules, atWork)
		if got.Rule != want || (want == routing.Default) != (got.PolicyID == "") || want != routing.Default && got.PolicyID != rules[want].PolicyID {
			t.Fatalf("seed %d: %+v at work %v with %+v: %+v, want rule %d", seed, a, atWork, rules, got, want)
		}
		if want == routing.Default {
			defaults++
		}
	}
	if defaults < 1000 || defaults > 9000 {
		t.Errorf("%d of 10,000 alerts take the default route, so the test says little", defaults)
	}
}
