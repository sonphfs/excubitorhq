// SPDX-License-Identifier: Apache-2.0

package configfile_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/sonphfs/excubitorhq/internal/configfile"
)

func list(mistakes []configfile.Mistake) string {
	var lines []string
	for _, m := range mistakes {
		lines = append(lines, fmt.Sprintf("%d:%d: %s", m.Line, m.Column, m))
	}
	return strings.Join(lines, "\n")
}

func TestTextsAreTakenAsTheyAreWritten(t *testing.T) {
	file, mistakes := configfile.Read([]byte(`version: 1
chat_channels:
  - {provider: telegram, chat_id: -1000000000001, title: 007}
schedules:
  - name: yes
    team: "null"
    time_zone: UTC
    rotation:
      type: daily
      handover_time: 09:30
      start_date: 2026-01-05
      participants: [ann@example.com]
services:
  - name: 1.10
    team: 'null'
    tier: ""
`))
	if len(mistakes) > 0 {
		t.Fatal(list(mistakes))
	}
	c := file.Configuration
	chat, plan, service := (*c.ChatChannels)[0], (*c.Schedules)[0], (*c.Services)[0]
	got := []string{
		chat.ChatId, chat.Title, plan.Name, plan.Team, plan.Rotation.HandoverTime, plan.Rotation.StartDate, plan.Rotation.Participants[0],
		service.Name, service.Team, *service.Tier,
	}
	want := []string{"-1000000000001", "007", "yes", "null", "09:30", "2026-01-05", "ann@example.com", "1.10", "null", ""}
	if strings.Join(got, "|") != strings.Join(want, "|") || c.Version != 1 {
		t.Errorf("got %q, want %q", got, want)
	}
	if c.Users != nil || service.RunbookUrl != nil {
		t.Error("a key that is left out has a value")
	}
}

func TestTheShapeOfAFile(t *testing.T) {
	const user = "version: 1\nusers:\n  - email: ann@example.com\n    name: Ann\n    role: admin\n    time_zone: UTC\n"
	for _, tt := range []struct{ name, content, want string }{
		{"empty", "", "1:1: the file is empty"},
		{"only a comment", "# nothing\n", "1:1: the file is empty"},
		{"a null", "---\n", "2:1: must be a mapping with keys"},
		{"a list", "- version: 1\n", "1:1: must be a mapping with keys"},
		{"no version", "users: []\n", "1:1: version: is missing"},
		{"another version, with other keys", "people: []\nversion: 2\n", "2:10: version: must be 1"},
		{"a version that is a list", "version: [1]\n", "1:10: version: must be a whole number"},
		{"bad indentation", "version: 1\nusers:\n  - email: a\n   name: b\n", "4:1: not valid YAML: did not find expected '-' indicator"},
		{"a tab", "version: 1\nusers:\n\t- email: a\n", "3:1: not valid YAML: found character that cannot start any token"},
		{"an open quote", "version: 1\nusers:\n  - email: \"a\n", "3:1: not valid YAML: found unexpected end of stream"},
		{"an open bracket", "version: 1\nusers: [\n", "2:1: not valid YAML: did not find expected node content"},
		{"a bracket that does not fit", "version: 1\nusers: [\n  {\n    a: b\n  ]\n\n  # end\n", "5:1: not valid YAML: did not find expected ',' or '}'"},
		{"a missing comma", "version: 1\nusers:\n  - {a: b\n     c: d}\nteams: []\n", "4:1: not valid YAML: did not find expected ',' or '}'"},
		{"a key that is indented too little", "version: 1\nteams:\n    - name: A\n      members: []\n  x:\nusers: []\n", "5:1: not valid YAML: did not find expected key"},
		{"a list item far from the start of the list", "version: 1\nusers:\n" + strings.Repeat("  - email: a\n", 50) + "   - email: \u00e9\n" + strings.Repeat("  - email: b\n", 50), "53:1: not valid YAML: did not find expected '-' indicator"},
		{"two colons", "version: 1\nusers: a: b\n", "2:1: not valid YAML: mapping values are not allowed in this context"},
		{"two colons in the first line", "users: a: b\n", "1:1: not valid YAML: mapping values are not allowed in this context"},
		{"two documents", "version: 1\n---\nversion: 1\n", "2:1: a second document starts here; the file can have only one"},
		{"not UTF-8", "version: 1\n# caf\xe9\n", "2:6: the file is not UTF-8"},
		{"a control character", "version: 1\n# \x1b[31m\n", "2:3: the control character U+001B is not allowed"},
		{"too large", "version: 1\n#" + strings.Repeat("x", configfile.MaxSize), "1:1: the file is larger than 1 MiB"},
		{"an unknown key", user + "    password: x\n", "7:5: users[0].password: unknown key"},
		{"an unknown block", "version: 1\nuser: []\n", "2:1: user: unknown key"},
		{"a strange key", "version: 1\n\"a\\nb\": 1\n", `2:1: "a\nb": unknown key`},
		{"a key that is a list", "version: 1\n? [a]\n: 1\n", `2:3: "": unknown key`},
		{"a merge", user + "    <<: {name: Bob}\n", "7:5: users[0].<<: unknown key"},
		{"a key twice", user + "    name: Bob\n", "7:5: users[0].name: the key is there twice"},
		{"an anchor", "version: 1\nteams: &a []\n", "2:8: teams: an anchor is not allowed"},
		{"an alias", "version: 1\nteams: &a []\nusers: *a\n", "2:8: teams: an anchor is not allowed\n3:8: users: an alias is not allowed; write the value here"},
		{"a tag", "version: 1\nteams: !!seq []\n", "2:8: teams: a tag is not allowed"},
		{"a block without a value", "version: 1\nteams:\n", "2:7: teams: must be a list"},
		{"a text that is a list", "version: 1\nteams:\n  - name: [a]\n    members: []\n", "3:11: teams[0].name: must be a text"},
		{"a text without a value", "version: 1\nteams:\n  - name:\n    members: []\n", "3:10: teams[0].name: must be a text"},
		{
			"numbers", "version: 1\nescalation_policies:\n  - name: A\n    team: B\n    repeat_count: two\n    ack_timeout_minutes: 99999999999\n    steps:\n      - {wait_minutes: 1.5, target: {}}\n",
			"5:19: escalation_policies[0].repeat_count: must be a whole number\n6:26: escalation_policies[0].ack_timeout_minutes: must be a whole number\n8:24: escalation_policies[0].steps[0].wait_minutes: must be a whole number",
		},
		{"several missing keys", "version: 1\nteams:\n  - name: A\n  - members: []\n", "3:5: teams[0].members: is missing\n4:5: teams[1].name: is missing"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			file, mistakes := configfile.Read([]byte(tt.content))
			want := strings.ReplaceAll(tt.want, "users[0].<<:", `users[0]."<<":`)
			if got := list(mistakes); got != want {
				t.Errorf("got\n%s\nwant\n%s", got, want)
			}
			if file != nil {
				t.Error("a file with mistakes was returned")
			}
		})
	}
}

func TestLocate(t *testing.T) {
	file, mistakes := configfile.Read([]byte(`version: 1
integrations:
  - name: Block
    service: A
    escalation_policy: B
    source_type: generic
    mapping_expression: |

      Alert{
        title: payload.x,
      }
  - name: Folded
    service: A
    escalation_policy: B
    source_type: generic
    mapping_expression: >
      Alert{
      }
  - {name: Flow, service: A, escalation_policy: B, source_type: generic}
`))
	if len(mistakes) > 0 {
		t.Fatal(list(mistakes))
	}
	for _, tt := range []struct{ pointer, message, want string }{
		{"/integrations/0/name", "no", "3:11: integrations[0].name: no"},
		{"/integrations/1", "no", "12:5: integrations[1]: no"},
		{"/integrations/2/mapping_expression", "no", "19:5: integrations[2].mapping_expression: no"},
		{"/integrations/9/name", "no", "3:3: integrations[9].name: no"},
		{"/users/0/name", "no", "1:1: users[0].name: no"},
		{"", "no", "1:1: no"},
		{"/integrations/0/mapping_expression", "line 3, column 10: bad", "10:16: integrations[0].mapping_expression: bad"},
		{"/integrations/0/mapping_expression", "line 1, column 1: bad", "8:1: integrations[0].mapping_expression: bad"},
		{"/integrations/0/mapping_expression", "line 99, column 1: bad", "7:25: integrations[0].mapping_expression: line 99, column 1: bad"},
		{"/integrations/1/mapping_expression", "line 1, column 7: bad", "16:25: integrations[1].mapping_expression: line 1, column 7: bad"},
	} {
		if got := list([]configfile.Mistake{file.Locate(tt.pointer, tt.message)}); got != tt.want {
			t.Errorf("%s: got %q, want %q", tt.pointer, got, tt.want)
		}
	}
}

// Whatever is in a file, reading it must end with a file or with mistakes
// that have a place.
func FuzzRead(f *testing.F) {
	f.Add([]byte("version: 1\nusers:\n  - {email: a, name: b}\n"))
	f.Add([]byte("version: 1\nintegrations:\n  - name: |2\n     a\n"))
	f.Add([]byte("&a [*a, {? [b] : !!int 1}]\n---\n"))
	f.Fuzz(func(t *testing.T, content []byte) {
		file, mistakes := configfile.Read(content)
		if (file == nil) == (len(mistakes) == 0) {
			t.Fatalf("a file: %t, mistakes: %d", file != nil, len(mistakes))
		}
		for _, m := range mistakes {
			if m.Line < 1 || m.Column < 1 || strings.ContainsAny(m.String(), "\n\x1b") {
				t.Errorf("%d:%d: %q", m.Line, m.Column, m)
			}
		}
	})
}
