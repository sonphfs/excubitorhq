// SPDX-License-Identifier: Apache-2.0

package convert

import (
	"strings"
	"testing"
)

func TestReportHasOneLinePerSkippedObject(t *testing.T) {
	files := account()
	f := files["users/u2.json"]
	f.body = `{"data":{"id":"u2","userContacts":[{"id":"c8","contactMethod":"sms"},{"id":"c9\n\u001b[2J"}]}}`
	files["users/u2.json"] = f
	doc := convertDir(t, writeCapture(t, files))

	report := doc.Report()

	if len(doc.Skipped) != 2 {
		t.Fatalf("skipped = %+v, want two contacts", doc.Skipped)
	}
	_, list, ok := strings.Cut(report, "Not converted: 2\n")
	if !ok {
		t.Fatalf("the report does not count the skipped objects:\n%s", report)
	}
	list, _, _ = strings.Cut(list, "\n\n")
	want := "- contact c8 (in u2, file users/u2.json): The contact has no address.\n" +
		`- contact "c9\n\x1b[2J" (in u2, file users/u2.json): The contact has no address.`
	if list != want {
		t.Errorf("lines =\n%s\nwant\n%s", list, want)
	}
	for _, text := range []string{
		"personal data", "users               2 (contacts: 3)", "teams               1 (members: 2)",
		"schedules           1 (layers: 3, overrides: 2)", "escalation policies 2 (steps: 2)", "integrations        2",
	} {
		if !strings.Contains(report, text) {
			t.Errorf("the report does not contain %q:\n%s", text, report)
		}
	}
}
