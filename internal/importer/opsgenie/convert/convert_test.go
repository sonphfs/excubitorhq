// SPDX-License-Identifier: Apache-2.0

package convert

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/santhosh-tekuri/jsonschema/v6"

	"github.com/sonphfs/excubitorhq/internal/importer/opsgenie"
)

// stored is one response of a hand-made capture. The data is invented; the
// shape follows the public API documentation of the source.
type stored struct {
	kind opsgenie.Kind
	id   string
	body string
}

// account returns a capture of a small account, by file name.
func account() map[string]stored {
	return map[string]stored{
		"users/list-0001.json": {opsgenie.KindUserList, "", `{"totalCount":2,"data":[
			{"id":"u1","username":"one@example.com","fullName":"User One"},
			{"id":"u2","username":"two@example.com","fullName":"User Two"}]}`},
		"users/u1.json": {opsgenie.KindUser, "u1", `{"data":{
			"id":"u1","username":"one@example.com","fullName":"User One",
			"role":{"id":"Admin","name":"Admin"},"timeZone":"Europe/Berlin","locale":"en_US",
			"blocked":false,"verified":true,"tags":["example"],"createdAt":"2026-01-01T02:00:00.5+02:00",
			"userAddress":{"city":"Nowhere"},"skypeUsername":"nobody",
			"userContacts":[
				{"id":"c1","contactMethod":"email","to":"one@example.com","enabled":true},
				{"id":"c2","contactMethod":"mobile","to":"a phone","enabled":false},
				{"id":"c3","contactMethod":"pigeon","to":"the roof","enabled":true}]}}`},
		"users/u2.json":   {opsgenie.KindUser, "u2", `{"data":{"id":"u2","username":"two@example.com","fullName":"User Two"}}`},
		"teams/list.json": {opsgenie.KindTeamList, "", `{"data":[{"id":"t1","name":"team-one","description":"First"}]}`},
		"teams/t1.json": {opsgenie.KindTeam, "t1", `{"data":{"id":"t1","name":"team-one","description":"First","members":[
			{"user":{"id":"u1","username":"one@example.com"},"role":"admin"},
			{"user":{"id":"u2","username":"two@example.com"},"role":"user"}]}}`},
		"schedules/list.json": {opsgenie.KindScheduleList, "", `{"data":[{"id":"s1","name":"primary"}]}`},
		"schedules/s1.json": {opsgenie.KindSchedule, "s1", `{"data":{
			"id":"s1","name":"primary","description":"Main","timezone":"Europe/Berlin","enabled":true,
			"ownerTeam":{"id":"t1","name":"team-one"},
			"rotations":[
				{"id":"r1","name":"weekly","startDate":"2026-06-01T09:00:00+02:00","type":"weekly","length":2,
				 "participants":[{"type":"user","id":"u1","username":"one@example.com"},{"type":"none"},{"type":"escalation","id":"e1","name":"default"}]},
				{"id":"r2","name":"nights","startDate":"2026-06-01T07:00:00Z","endDate":"2027-06-01T07:00:00Z","type":"daily",
				 "participants":[{"type":"team","id":"t1","name":"team-one"}],
				 "timeRestriction":{"type":"weekday-and-time-of-day","restrictions":[
					{"startDay":"monday","startHour":18,"startMin":30,"endDay":"tuesday","endHour":8,"endMin":0}]}},
				{"id":"r3","startDate":"2026-06-01T07:00:00Z","type":"hourly","length":12,"participants":[],
				 "timeRestriction":{"type":"time-of-day","restriction":{"startHour":22,"startMin":0,"endHour":0,"endMin":0}}}]}}`},
		"overrides/s1.json": {opsgenie.KindOverrideList, "s1", `{"data":[
			{"alias":"o1","user":{"type":"user","id":"u2","username":"two@example.com"},"startDate":"2026-12-24T09:00:00Z","endDate":"2026-12-25T09:00:00Z","rotations":[{"id":"r1","name":"weekly"}]},
			{"alias":"o2","user":{"type":"none"},"startDate":"2026-12-31T00:00:00Z","endDate":"2027-01-01T00:00:00Z","rotations":[]}]}`},
		"escalations/list.json": {opsgenie.KindEscalationList, "", `{"data":[{"id":"e1","name":"default"},{"id":"e2","name":"empty","rules":[]}]}`},
		"escalations/e1.json": {opsgenie.KindEscalation, "e1", `{"data":{
			"id":"e1","name":"default","description":"First","ownerTeam":{"id":"t1","name":"team-one"},
			"rules":[
				{"condition":"if-not-acked","notifyType":"default","delay":{"timeAmount":0,"timeUnit":"minutes"},"recipient":{"type":"schedule","id":"s1","name":"primary"}},
				{"condition":"if-not-closed","notifyType":"admins","delay":{"timeAmount":2,"timeUnit":"hours"},"recipient":{"type":"team","id":"t1","name":"team-one"}}],
			"repeat":{"waitInterval":5,"count":2,"resetRecipientStates":true,"closeAlertAfterAll":false}}}`},
		"integrations/list.json": {opsgenie.KindIntegrationList, "", `{"data":[
			{"id":"i1","name":"monitoring","type":"API","enabled":true,"teamId":"t1"},
			{"id":"i2","name":"mail","type":"Email","enabled":false}]}`},
		"integrations/i1.json": {opsgenie.KindIntegration, "i1", `{"data":{
			"name":"monitoring","type":"API","enabled":true,"isGlobal":false,"suppressNotifications":false,
			"ignoreRespondersFromPayload":true,"ignoreTeamsFromPayload":false,
			"alertFilter":{"conditionMatchType":"match-all"},"alertActions":["create"],
			"responders":[{"type":"team","id":"t1","name":"team-one"},{"type":"user","username":"two@example.com"}]}}`},
	}
}

// writeCapture writes a capture directory and returns its path.
func writeCapture(t *testing.T, files map[string]stored, failures ...opsgenie.Failure) string {
	t.Helper()
	dir := t.TempDir()
	m := opsgenie.Manifest{
		FormatVersion: opsgenie.ManifestVersion,
		APIBaseURL:    "https://api.opsgenie.com",
		StartedAt:     time.Date(2027, 1, 31, 12, 0, 0, 0, time.UTC),
		Failures:      failures,
	}
	for _, path := range slices.Sorted(maps.Keys(files)) {
		f := files[path]
		sum := sha256.Sum256([]byte(f.body))
		m.Files = append(m.Files, opsgenie.File{Path: path, Kind: f.kind, ObjectID: f.id, SHA256: hex.EncodeToString(sum[:])})
		write(t, dir, path, []byte(f.body))
	}
	content, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	write(t, dir, opsgenie.ManifestName, content)
	return dir
}

func write(t *testing.T, dir, path string, content []byte) {
	t.Helper()
	full := filepath.Join(dir, filepath.FromSlash(path))
	if err := os.MkdirAll(filepath.Dir(full), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, content, 0o600); err != nil {
		t.Fatal(err)
	}
}

func convertDir(t *testing.T, dir string) *Document {
	t.Helper()
	doc, err := Convert(Options{Dir: dir, ExportedAt: time.Date(2027, 2, 1, 0, 0, 0, 0, time.UTC), ToolVersion: "test"})
	if err != nil {
		t.Fatal(err)
	}
	validate(t, doc)
	return doc
}

var schema = func() *jsonschema.Schema {
	c := jsonschema.NewCompiler()
	c.AssertFormat()
	return c.MustCompile("../../../../schemas/opsgenie-export/v1.schema.json")
}()

func validate(t *testing.T, doc *Document) {
	t.Helper()
	content, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	value, err := jsonschema.UnmarshalJSON(bytes.NewReader(content))
	if err != nil {
		t.Fatal(err)
	}
	if err := schema.Validate(value); err != nil {
		t.Fatalf("the document breaks the schema: %v\n%s", err, content)
	}
}

func ptr[T any](v T) *T { return &v }

func check(t *testing.T, what string, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		g, _ := json.MarshalIndent(got, "", "  ")
		w, _ := json.MarshalIndent(want, "", "  ")
		t.Errorf("%s =\n%s\nwant\n%s", what, g, w)
	}
}

func TestTheExampleOfTheFormatIsValid(t *testing.T) {
	content, err := os.ReadFile("../../../../schemas/opsgenie-export/example-minimal.json")
	if err != nil {
		t.Fatal(err)
	}
	value, err := jsonschema.UnmarshalJSON(bytes.NewReader(content))
	if err != nil {
		t.Fatal(err)
	}
	if err := schema.Validate(value); err != nil {
		t.Fatal(err)
	}
}

func TestConvertUsersAndTeams(t *testing.T) {
	doc := convertDir(t, writeCapture(t, account()))

	check(t, "users", doc.Users, []User{
		{
			ID: "u1", LoginEmail: "one@example.com", DisplayName: "User One",
			AccountRole: &AccountRole{ID: ptr("Admin"), Name: "Admin"},
			TimeZone:    "Europe/Berlin", Locale: "en_US", Blocked: ptr(false), Verified: ptr(true),
			Tags: []string{"example"}, CreatedAt: "2026-01-01T00:00:00.5Z",
			Contacts: []Contact{
				{ID: "c1", Channel: "email", SourceChannel: "email", Address: "one@example.com", Enabled: ptr(true)},
				{ID: "c2", Channel: "mobile_push", SourceChannel: "mobile", Address: "a phone", Enabled: ptr(false)},
				{ID: "c3", Channel: "other", SourceChannel: "pigeon", Address: "the roof", Enabled: ptr(true)},
			},
		},
		{ID: "u2", LoginEmail: "two@example.com", DisplayName: "User Two", Contacts: []Contact{}},
	})
	check(t, "teams", doc.Teams, []Team{{
		ID: "t1", Name: "team-one", Description: "First",
		Members: []TeamMember{
			{UserID: "u1", Role: "admin", SourceRole: "admin"},
			{UserID: "u2", Role: "member", SourceRole: "user"},
		},
	}})
	check(t, "skipped", doc.Skipped, []Skipped{})
	if doc.Source.CapturedAt != "2027-01-31T12:00:00Z" || doc.ExportedAt != "2027-02-01T00:00:00Z" {
		t.Errorf("source = %+v, exported at %s", doc.Source, doc.ExportedAt)
	}
}

// broken is a capture with one response replaced, and what must be reported.
type broken struct {
	path, body string
	want       Skipped
}

func checkBroken(t *testing.T, tests map[string]broken) {
	t.Helper()
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			files := account()
			f, ok := files[tt.path]
			if !ok {
				t.Fatalf("no file %s", tt.path)
			}
			f.body = tt.body
			files[tt.path] = f
			doc := convertDir(t, writeCapture(t, files))
			for _, s := range doc.Skipped {
				if s.Type == tt.want.Type && s.ID == tt.want.ID && s.ParentID == tt.want.ParentID && strings.Contains(s.Reason, tt.want.Reason) {
					return
				}
			}
			t.Errorf("skipped = %+v\nwant an entry like %+v", doc.Skipped, tt.want)
		})
	}
}

func TestDirectoryObjectsThatCannotBeConverted(t *testing.T) {
	checkBroken(t, map[string]broken{
		"user without a name":  {"users/u2.json", `{"data":{"username":""}}`, Skipped{Type: "user", ID: "u2", Reason: "no user name"}},
		"user with odd values": {"users/u2.json", `{"data":{"fullName":7}}`, Skipped{Type: "user", ID: "u2", Reason: `"fullName"`}},
		"creation time": {
			"users/u2.json", `{"data":{"id":"u2","createdAt":"yesterday"}}`,
			Skipped{Type: "other", ID: "createdAt", ParentID: "u2", Reason: "not a timestamp"},
		},
		"contact without an address": {
			"users/u2.json", `{"data":{"id":"u2","userContacts":[{"id":"c9","contactMethod":"sms"}]}}`,
			Skipped{Type: "contact", ID: "c9", ParentID: "u2", Reason: "no address"},
		},
		"contact list of the wrong type": {
			"users/u2.json", `{"data":{"id":"u2","userContacts":"none"}}`,
			Skipped{Type: "contact", ID: "all contacts", ParentID: "u2"},
		},
		"list entry without an id": {
			"users/list-0001.json", `{"data":[{"username":"x"}]}`,
			Skipped{Type: "user", ID: "entry 0", Reason: "no usable id"},
		},
		"list of the wrong type": {"teams/list.json", `{"data":3}`, Skipped{Type: "other", ID: "teams/list.json"}},
		"response without data":  {"teams/t1.json", `{}`, Skipped{Type: "other", ID: "teams/t1.json", ParentID: "t1"}},
		"response about something else": {
			"teams/t1.json", `{"data":{"a":1}}`,
			Skipped{Type: "other", ID: "teams/t1.json", ParentID: "t1", Reason: "no field in common"},
		},
		"response is not an object": {"teams/t1.json", `[]`, Skipped{Type: "other", ID: "teams/t1.json", ParentID: "t1"}},
		"team without a name":       {"teams/t1.json", `{"data":{"name":""}}`, Skipped{Type: "team", ID: "t1", Reason: "no name"}},
		"member who is unknown": {
			"teams/t1.json", `{"data":{"id":"t1","members":[{"user":{"id":"ghost"},"role":"user"}]}}`,
			Skipped{Type: "team_member", ID: "ghost", ParentID: "t1", Reason: "not in the converted users"},
		},
		"member list of the wrong type": {
			"teams/t1.json", `{"data":{"id":"t1","members":1}}`,
			Skipped{Type: "team_member", ID: "all members", ParentID: "t1"},
		},
	})
}

func TestFailedRequestsOfTheCaptureAreReported(t *testing.T) {
	files := account()
	delete(files, "users/u1.json")
	doc := convertDir(t, writeCapture(t, files, opsgenie.Failure{
		Kind: opsgenie.KindUser, ObjectID: "u1", Request: "/v2/users/u1", Error: "the API answered 403 Forbidden",
	}))
	check(t, "skipped", doc.Skipped, []Skipped{{
		ID: "/v2/users/u1", Type: "other", ParentID: "u1",
		Reason: "The raw capture does not hold this response: the API answered 403 Forbidden.",
	}})
	if len(doc.Users) != 2 || doc.Users[0].ID != "u1" {
		t.Errorf("users = %+v, want u1 from the list response", doc.Users)
	}
}

func TestConvertRefusesADamagedCapture(t *testing.T) {
	tests := map[string]struct {
		damage func(dir string) error
		want   string
	}{
		"changed file": {func(dir string) error {
			return os.WriteFile(filepath.Join(dir, "users", "u1.json"), []byte(`{}`), 0o600)
		}, "changed after"},
		"missing file": {func(dir string) error { return os.Remove(filepath.Join(dir, "users", "u1.json")) }, "damaged"},
		"no manifest":  {func(dir string) error { return os.Remove(filepath.Join(dir, opsgenie.ManifestName)) }, "not a raw capture"},
		"other version": {func(dir string) error {
			return os.WriteFile(filepath.Join(dir, opsgenie.ManifestName), []byte(`{"format_version":"2.0"}`), 0o600)
		}, `"2.0"`},
		"escaping path": {func(dir string) error {
			return os.WriteFile(filepath.Join(dir, opsgenie.ManifestName), []byte(`{"format_version":"1.0","files":[{"path":"../../etc/passwd"}]}`), 0o600)
		}, "damaged"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			dir := writeCapture(t, account())
			if err := tt.damage(dir); err != nil {
				t.Fatal(err)
			}
			_, err := Convert(Options{Dir: dir})
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("Convert() error = %v, want it to contain %q", err, tt.want)
			}
		})
	}
}

// objectCount counts the objects of a document, nested ones included.
func objectCount(d *Document) int {
	n := len(d.Users) + len(d.Teams) + len(d.Schedules) + len(d.EscalationPolicies) + len(d.Integrations)
	for _, u := range d.Users {
		n += len(u.Contacts)
	}
	for _, team := range d.Teams {
		n += len(team.Members)
	}
	for _, s := range d.Schedules {
		n += len(s.Layers) + len(s.Overrides)
	}
	for _, p := range d.EscalationPolicies {
		n += len(p.Steps)
	}
	for _, i := range d.Integrations {
		n += len(i.Responders)
	}
	return n
}

// TestNothingIsDroppedSilently replaces every value of the capture, one at a
// time, by a value of another type. Whatever that breaks, the document must
// stay valid, and an object that disappears must leave a line in Skipped.
func TestNothingIsDroppedSilently(t *testing.T) {
	files := account()
	whole := convertDir(t, writeCapture(t, files))
	for path, file := range files {
		t.Run(path, func(t *testing.T) {
			t.Parallel()
			var body any
			if err := json.Unmarshal([]byte(file.body), &body); err != nil {
				t.Fatal(err)
			}
			mutate(body, func(where string, set func(any)) {
				for _, replacement := range []any{12345, "zzz", []any{true}, map[string]any{"a": 1}, nil} {
					set(replacement)
					changed, err := json.Marshal(body)
					if err != nil {
						t.Fatal(err)
					}
					mutated := maps.Clone(files)
					mutated[path] = stored{file.kind, file.id, string(changed)}
					doc := convertDir(t, writeCapture(t, mutated))
					// A null stands for "none", so it may remove objects.
					if replacement != nil && objectCount(doc) < objectCount(whole) && len(doc.Skipped) == 0 {
						t.Errorf("%s = %v removed an object without a report", where, replacement)
					}
				}
			})
		})
	}
}

// mutate calls visit for every value below v, with a function that replaces
// it. The original value is put back afterwards.
func mutate(v any, visit func(where string, set func(any))) {
	switch v := v.(type) {
	case map[string]any:
		for _, key := range slices.Sorted(maps.Keys(v)) {
			old := v[key]
			mutate(old, func(where string, set func(any)) { visit(key+"."+where, set) })
			visit(key, func(n any) { v[key] = n })
			v[key] = old
		}
	case []any:
		for i, old := range v {
			mutate(old, func(where string, set func(any)) { visit(fmt.Sprintf("%d.%s", i, where), set) })
			visit(fmt.Sprint(i), func(n any) { v[i] = n })
			v[i] = old
		}
	}
}

func TestTheConverterCannotUseTheNetwork(t *testing.T) {
	out, err := exec.Command("go", "list", "-deps", ".").Output()
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range strings.Fields(string(out)) {
		if name == "net" || strings.HasPrefix(name, "net/") {
			t.Errorf("the package depends on %s", name)
		}
	}
}

// The tests of the import read this document too.
func TestTheExampleAccount(t *testing.T) {
	const path = "testdata/account.json"
	doc := convertHistory(t, withHistory(map[string]string{"2026-12.json": timeline("2026-12-01T00:00:00Z", "2027-01-01T00:00:00Z",
		period("2026-12-21T08:00:00Z", "2026-12-28T08:00:00Z", "default", one))}), day(12, 1), day(12, 31))
	got, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	got = append(got, '\n')
	if os.Getenv("EXCUBITOR_UPDATE_TESTDATA") != "" {
		if err := os.WriteFile(path, got, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("%s is out of date. Run this test with EXCUBITOR_UPDATE_TESTDATA=1 and look at the difference", path)
	}
}
