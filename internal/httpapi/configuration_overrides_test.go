// SPDX-License-Identifier: Apache-2.0

package httpapi_test

import (
	"bytes"
	"encoding/json"
	"testing"
	"time"

	"go.yaml.in/yaml/v3"

	"github.com/sonphfs/excubitorhq/internal/apiclient"
)

// cover is an override of the schedule Primary by hours from now.
func cover(user string, from, to int) map[string]any {
	hour := func(h int) string {
		return at.Truncate(time.Hour).Add(time.Duration(h) * time.Hour).Format(time.RFC3339)
	}
	return map[string]any{"team": "Core", "schedule": "Primary", "user": user, "start": hour(from), "end": hour(to)}
}

func sendOverrides(t *testing.T, c *apiclient.ClientWithResponses, preview bool, overrides ...map[string]any) *apiclient.ApplyConfigurationResponse {
	t.Helper()
	var body any
	if err := yaml.Unmarshal([]byte(configuration), &body); err != nil {
		t.Fatal(err)
	}
	request := must(json.Marshal(map[string]any{"configuration": body, "overrides": overrides, "preview": preview}))
	return must(c.ApplyConfigurationWithBodyWithResponse(t.Context(), "application/json", bytes.NewReader(request)))
}

func TestApplyOverrides(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ann := f.client(t, "ann")
	apply(t, ann, configuration, false)
	name := func(from, to int) string {
		o := cover("", from, to)
		return "Primary (Core), " + o["start"].(string) + " to " + o["end"].(string)
	}
	send := func(preview bool, overrides ...map[string]any) []string {
		t.Helper()
		answer := sendOverrides(t, ann, preview, overrides...)
		if answer.JSON200 == nil {
			t.Fatalf("status %d: %s", answer.StatusCode(), answer.Body)
		}
		return actions(*answer.JSON200)
	}
	stored := func() (found []string) {
		t.Helper()
		schedules := must(ann.ListSchedulesWithResponse(t.Context(), nil)).JSON200.Items
		for _, o := range must(ann.ListOverridesWithResponse(t.Context(), schedules[0].Id, nil)).JSON200.Items {
			found = append(found, o.Start.Format(time.RFC3339)+" "+o.End.Format(time.RFC3339))
		}
		return found
	}
	times := func(pairs ...int) (want []string) {
		for i := 0; i < len(pairs); i += 2 {
			o := cover("", pairs[i], pairs[i+1])
			want = append(want, o["start"].(string)+" "+o["end"].(string))
		}
		return want
	}

	first, second := cover("Bob@example.com", -1, 2), cover("cid@example.com", 4, 6)
	created := []string{"created override " + name(-1, 2), "created override " + name(4, 6)}
	before := f.dump()
	same(t, "a preview", send(true, first, second), created)
	same(t, "the database after a preview", f.dump(), before)
	same(t, "the first time", send(false, first, second), created)
	before = f.dump()
	same(t, "the second time", send(false, first, second), []string{})
	same(t, "the database after the second time", f.dump(), before)
	same(t, "without overrides", actions(apply(t, ann, configuration, false)), []string{})
	same(t, "the overrides", stored(), times(-1, 2, 4, 6))

	// Two new ones share the time of an old one.
	same(t, "a source that has changed", send(false, first, cover("ann@example.com", 3, 5), cover("cid@example.com", 5, 7)), []string{
		"updated override " + name(3, 5),
		"  override: cid@example.com, " + name(4, 6)[len("Primary (Core), "):] + " -> ann@example.com, " + name(3, 5)[len("Primary (Core), "):],
		"created override " + name(5, 7),
	})
	same(t, "the overrides after it", stored(), times(-1, 2, 3, 5, 5, 7))
}

func TestOverridesWithMistakes(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ann := f.client(t, "ann")
	with := func(key, value string) map[string]any {
		o := cover("bob@example.com", 1, 2)
		o[key] = value
		return o
	}
	before := f.dump()
	for name, c := range map[string]struct {
		overrides []map[string]any
		want      string
	}{
		"no such schedule": {[]map[string]any{with("schedule", "Backup")}, "/overrides/0/schedule"},
		"no such team":     {[]map[string]any{with("team", "Other")}, "/overrides/0/schedule"},
		"no such user":     {[]map[string]any{with("user", "eve@example.com")}, "/overrides/0/user"},
		"no time":          {[]map[string]any{cover("bob@example.com", 2, 2)}, "/overrides/0/end"},
		"over":             {[]map[string]any{cover("bob@example.com", -3, -2)}, "/overrides/0/end"},
		"twice":            {[]map[string]any{cover("bob@example.com", 1, 3), cover("cid@example.com", 2, 4)}, "/overrides/1"},
	} {
		answer := sendOverrides(t, ann, false, c.overrides...)
		if answer.ApplicationproblemJSON422 == nil {
			t.Errorf("%s: status %d: %s", name, answer.StatusCode(), answer.Body)
			continue
		}
		same(t, name, pointers(answer.ApplicationproblemJSON422), c.want)
	}
	same(t, "the database after all of them", f.dump(), before)
}
