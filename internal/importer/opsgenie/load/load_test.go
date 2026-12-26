// SPDX-License-Identifier: Apache-2.0

package load_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/santhosh-tekuri/jsonschema/v6"

	"github.com/sonphfs/excubitorhq/internal/importer"
	"github.com/sonphfs/excubitorhq/internal/importer/opsgenie/load"
)

const (
	example = "../../../../schemas/opsgenie-export/example-minimal.json"
	account = "../convert/testdata/account.json"
	rules   = "../../../../docs/specs/import-opsgenie.md"
)

var now = time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)

func read(t *testing.T, path string) []byte {
	t.Helper()
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return content
}

func same(t *testing.T, name, got, want string) {
	t.Helper()
	if got, want = strings.TrimSpace(got), strings.TrimSpace(want); got != want {
		t.Errorf("%s:\n%s\nwant\n%s", name, got, want)
	}
}

func report(r importer.Report) string {
	var words []string
	for _, l := range r.Changed {
		words = append(words, "~ "+l.String())
	}
	for _, l := range r.Skipped {
		words = append(words, "- "+l.String())
	}
	return strings.Join(words, "\n")
}

// imports reads a document that has no mistakes.
func imports(t *testing.T, content []byte) importer.Result {
	t.Helper()
	model, mistakes := load.Model(content)
	if len(mistakes) > 0 {
		t.Fatalf("mistakes: %v", mistakes)
	}
	return importer.Convert(model, "Imported", now)
}

// The two documents of milestone M0: the example of the format, and what
// the converter makes of its own test account.
func TestTheDocumentsOfTheExport(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ path, objects, report string }{
		{example, "users 2, teams 1, schedules 1, overrides 0, policies 1, services 1, integrations 1", `~ escalation_policy "example-escalation" (escalation-1): step 2 paged the admins of a team and now pages all members
~ integration "example-integration" (integration-1): it pages by the only escalation policy of its team, because the routing rules of the team are not in the export
~ integration "example-integration" (integration-1): this project does not know the type API. It is now generic and needs a mapping for the format of its alerts
~ integration "example-integration" (integration-1): its filters and rules are not in the export, so every alert is accepted
~ integration: integrations in which an alert could choose who is paged: 1. Here the escalation policy decides
~ user "Example User Two" (user-2): it has no time zone and gets UTC
- contact "Example User One" (in user-1): people add their contact methods here themselves: email, sms
- on_call_history: history is not carried over. Schedules and time ranges: 1
- schedule_layer (layer-3 in schedule-1): the export has left it out: The rotation type "custom" is not one of hourly, daily or weekly.
- schedule_layer "weekday-nights" (layer-2 in schedule-1): a turn of nobody cannot be imported
- schedule_override (in schedule-1): overrides that are over: 1`},
		{account, "users 2, teams 1, schedules 0, overrides 0, policies 2, services 1, integrations 1", `~ escalation_policy "default" (e1): step 2 paged people even after an acknowledgement. Here it does not
~ escalation_policy "default" (e1): step 2 paged the admins of a team and now pages all members
~ integration "monitoring" (i1): it has responders and no escalation policy, so it gets one with a step for each of them
~ integration "monitoring" (i1): this project does not know the type API. It is now generic and needs a mapping for the format of its alerts
~ integration "monitoring" (i1): its filters and rules are not in the export, so every alert is accepted
~ integration: integrations in which an alert could choose who is paged: 1. Here the escalation policy decides
~ user "User Two" (u2): it has no time zone and gets UTC
- contact "User One" (in u1): people add their contact methods here themselves: email, mobile_push, other
- integration "mail" (i2): it is turned off in the source
- on_call_history: history is not carried over. Schedules and time ranges: 1
- schedule_layer "weekly" (r1 in s1): a turn of nobody cannot be imported
- schedule_layer "nights" (r2 in s1): a turn of the type team cannot be imported
- schedule_layer (r3 in s1): it has no participants
- schedule "primary" (s1): it has no rotation that can be imported
- escalation_step "step 1" (in e1): the schedule s1 is not imported
- escalation_policy "empty" (e2): it has no step that can be imported`},
	} {
		r := imports(t, read(t, c.path))
		v := r.Change.Configuration
		same(t, c.path, fmt.Sprintf("users %d, teams %d, schedules %d, overrides %d, policies %d, services %d, integrations %d",
			len(v.Users), len(v.Teams), len(v.Schedules), len(r.Change.Overrides), len(v.Policies), len(v.Services), len(v.Integrations)), c.objects)
		same(t, "the report of "+c.path, report(r.Report), c.report)
	}
}

// change calls visit for each value of a document, which is another one
// during the call.
func change(v any, pointer string, visit func(pointer string, value any)) {
	wrong := []any{nil, true, json.Number("-1"), json.Number("1.5"), "", "x", []any{}, map[string]any{}}
	switch v := v.(type) {
	case map[string]any:
		for _, key := range slices.Sorted(maps.Keys(v)) {
			old := v[key]
			change(old, pointer+"/"+key, visit)
			for _, w := range wrong {
				v[key] = w
				visit(pointer+"/"+key, w)
			}
			delete(v, key)
			visit(pointer+"/"+key, "nothing")
			v[key] = old
		}
	case []any:
		for i, old := range v {
			change(old, fmt.Sprintf("%s/%d", pointer, i), visit)
			for _, w := range wrong {
				v[i] = w
				visit(fmt.Sprintf("%s/%d", pointer, i), w)
			}
			v[i] = old
		}
	}
}

// The importer accepts what the schema accepts. It refuses what the schema
// refuses, unless it does not read the field or takes null and an empty text
// for a field that is left out.
func TestTheImporterAndTheSchemaAgree(t *testing.T) {
	t.Parallel()
	compiler := jsonschema.NewCompiler()
	compiler.AssertFormat()
	schema := compiler.MustCompile("../../../../schemas/opsgenie-export/v1.schema.json")
	notRead := regexp.MustCompile(`^/(exported_at|source/(api_base_url|capture_manifest_sha256|tool/.*)|on_call_history/.*|users/\d+/(created_at|time_zone|account_role/.*|contacts/\d+/(id|address))|schedules/\d+/(time_zone|overrides/\d+/layer_ids/\d+)|skipped/\d+/(type|parent_id|source_file))$`)
	// The schema says this in words only.
	stricter := regexp.MustCompile(`/(target|responders/\d+|participants/\d+|participant)/id$|/restrictions/\d+/(start|end)_weekday$`)
	document, err := jsonschema.UnmarshalJSON(bytes.NewReader(read(t, example)))
	if err != nil {
		t.Fatal(err)
	}
	cases, refused := 0, 0
	change(document, "", func(pointer string, value any) {
		cases++
		content, err := json.Marshal(document)
		if err != nil {
			t.Fatal(err)
		}
		_, mistakes := load.Model(content)
		invalid := schema.Validate(document)
		if len(mistakes) > 0 {
			refused++
		}
		lenient := notRead.MatchString(pointer) || value == nil || value == "" ||
			value == "nothing" && stricter.MatchString(pointer) // nobody has no identifier
		if len(mistakes) > 0 && invalid == nil && !stricter.MatchString(pointer) || len(mistakes) == 0 && invalid != nil && !lenient {
			t.Errorf("%s: the importer says %v, the schema %v", pointer, mistakes, invalid)
		}
	})
	t.Logf("%d of %d documents refused", refused, cases)
	if refused < 500 {
		t.Error("too few cases to prove anything")
	}
}

func TestDocumentsThatAreRefused(t *testing.T) {
	t.Parallel()
	good := string(read(t, example))
	for name, c := range map[string]struct{ old, new, want string }{
		"damaged":         {`"users": [`, `"users": [,`, `line 14, column 13: not a JSON document: invalid character ',' looking for beginning of value`},
		"another version": {`"schema_version": "1.0"`, `"schema_version": "2.0"`, `/schema_version: is "2.0"; this version reads 1.x`},
		"another system":  {`"system": "opsgenie"`, `"system": "other"`, `/source/system: must be opsgenie`},
		"a missing key":   {`"name": "example-team",`, ``, `/teams/0: has no name`},
		"a wrong type":    {`"delay_minutes": 10`, `"delay_minutes": "10"`, `/escalation_policies/0/steps/1/delay_minutes: must be a whole number`},
		"a wrong time":    {`"starts_at": "2026-06-01T07:00:00Z"`, `"starts_at": "2026-06-31T07:00:00Z"`, `/schedules/0/layers/0/starts_at: must be a time in UTC like 2027-03-14T09:30:00Z`},
		"a wrong hour":    {`"start_time": "18:00"`, `"start_time": "24:00"`, `/schedules/0/layers/1/restrictions/0/start_time: must be a time like 09:30`},
		"one weekday":     {`"start_weekday": "monday",`, ``, `/schedules/0/layers/1/restrictions/0: must have both weekdays or none`},
		"an identifier twice": {`"id": "user-2",
      "login_email"`, `"id": "user-1",
      "login_email"`, `/users/1/id: is the identifier of another one in this list`},
	} {
		if !strings.Contains(good, c.old) {
			t.Errorf("%s: the example has no %q", name, c.old)
			continue
		}
		model, mistakes := load.Model([]byte(strings.Replace(good, c.old, c.new, 1)))
		var words []string
		for _, m := range mistakes {
			words = append(words, m.String())
		}
		same(t, name, strings.Join(words, "\n"), c.want)
		if len(model.Users) > 0 {
			t.Errorf("%s: there is a model", name)
		}
	}
	for name, content := range map[string]string{"nothing": "", "half of it": good[:len(good)/2], "a list": "[]", "two documents": good + good} {
		if _, mistakes := load.Model([]byte(content)); len(mistakes) != 1 {
			t.Errorf("%s: %v", name, mistakes)
		}
	}
}

func TestAFieldOfALaterVersion(t *testing.T) {
	t.Parallel()
	content := strings.ReplaceAll(string(read(t, example)), `"display_name"`, `"shoe_size": 42, "display_name"`)
	content = strings.Replace(content, `"schema_version": "1.0"`, `"schema_version": "1.7"`, 1)
	if got := report(imports(t, []byte(content)).Report); strings.Count(got, "shoe_size") != 1 || !strings.Contains(got, `- field "/users/*/shoe_size": this version does not know it`) {
		t.Errorf("the report is\n%s", got)
	}
}

// Every field of the format has to be on the page that says what becomes of
// it.
func TestThePageHasEveryField(t *testing.T) {
	t.Parallel()
	var schema struct {
		Properties map[string]any `json:"properties"`
		Defs       map[string]struct {
			Properties map[string]any `json:"properties"`
		} `json:"$defs"`
	}
	if err := json.Unmarshal(read(t, "../../../../schemas/opsgenie-export/v1.schema.json"), &schema); err != nil {
		t.Fatal(err)
	}
	text := string(read(t, rules))
	need := func(where string, properties map[string]any) {
		for _, name := range slices.Sorted(maps.Keys(properties)) {
			if !regexp.MustCompile("`[a-z_.\\[\\]]*\\b" + name + "\\b[a-z_.\\[\\]]*`").MatchString(text) {
				t.Errorf("%s has no row for %s of %s", rules, name, where)
			}
		}
	}
	need("the document", schema.Properties)
	for name, d := range schema.Defs {
		if !strings.HasPrefix(name, "on_call_") {
			need(name, d.Properties)
		}
	}
}
