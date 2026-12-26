// SPDX-License-Identifier: Apache-2.0

package store_test

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/sonphfs/excubitorhq/internal/platform/db"
	"github.com/sonphfs/excubitorhq/internal/routing"
	"github.com/sonphfs/excubitorhq/internal/store"
)

// A preview must say what then happens (EXC-302). Random alerts at random
// times go through random rules, first as a preview and then for real.
func TestAPreviewAgreesWithThePages(t *testing.T) {
	t.Parallel()
	seed := rand.Uint64()                    //nolint:gosec // test data
	random := rand.New(rand.NewPCG(seed, 0)) //nolint:gosec // test data
	pick := func(texts ...string) string { return texts[random.IntN(len(texts))] }
	o := newOffice(t, 0, "oncall", "dan")
	o.keepHours(t) // from minute 60 to minute 90
	policies := o.addRules(t, "a", "chat", "b", "team", "c", "eve", "d", "oncall", "e", "bob", "f", "ann")
	names := map[string]string{}
	for name, id := range o.ids {
		names[id] = name
	}
	now, outcomes := 0.0, map[string]int{}
	for i := range 60 {
		var rules []routing.Rule
		for range random.IntN(4) {
			rules = append(rules, routing.Rule{Condition: pick("critical", "warning", "info", "work", "rest", "nothing"), PolicyID: policies[random.IntN(len(policies))]})
		}
		o.setRules(t, rules)
		payload := fmt.Sprintf("alert%d %s", i, pick("firing", "warning", "info", "info"))
		decision := routed(store.Event{Payload: []byte(payload), ReceivedAt: minute(now)})
		p, err := o.Preview(t.Context(), org, store.Default.ID, decision.Alert.Severity, minute(now), decision.Route)
		if err != nil {
			t.Fatal(err)
		}
		var want []string
		for _, id := range p.First.UserIDs {
			want = append(want, names[id])
		}
		if p.First.ChatChannel != "" {
			want = append(want, names[p.First.ChatChannel])
		}
		began := now
		if !p.HeldUntil.IsZero() {
			began = p.HeldUntil.Sub(start).Minutes()
			outcomes["held"]++
		}
		if p.Route.Rule != routing.Default {
			outcomes["routed"]++
		}

		exec(t, o.pool, "DELETE FROM notification")
		o.receiveRouted(t, now, payload)
		if began > now {
			if text := o.messages(t); text != "" {
				t.Fatalf("seed %d, %s at %v, rules %v: pages before %v: %s", seed, payload, now, rules, began, text)
			}
			o.pass(t, began, began)
		}
		var got []string
		for line := range strings.Lines(o.messages(t)) {
			if words := strings.Fields(line); len(words) > 2 && words[2] == "page" {
				got = append(got, words[1])
				if words[0] != fmt.Sprint(began) || !strings.HasPrefix(words[3], fmt.Sprintf("1.%d", p.First.At.Step)) {
					t.Errorf("seed %d, %s at %v: %s, want step %v at %v", seed, payload, now, line, p.First.At, began)
				}
			}
		}
		slices.Sort(want)
		slices.Sort(got)
		if !slices.Equal(got, want) {
			t.Fatalf("seed %d, %s at %v, rules %v: pages %v, the preview said %v", seed, payload, now, rules, got, want)
		}
		o.receiveRouted(t, began, fmt.Sprintf("alert%d resolved", i))
		now = began + float64(random.IntN(400))
		if err := db.EnsurePartitions(t.Context(), o.pool, minute(now)); err != nil {
			t.Fatal(err)
		}
	}
	if outcomes["held"] < 5 || outcomes["routed"] < 10 {
		t.Errorf("seed %d: the samples say little: %v", seed, outcomes)
	}
	if _, err := o.Preview(t.Context(), org, uuid.NewString(), "critical", start, nil); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("an unknown integration: %v", err)
	}
}
