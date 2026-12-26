// SPDX-License-Identifier: Apache-2.0

package main

import (
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/sonphfs/excubitorhq/internal/clock"
	"github.com/sonphfs/excubitorhq/internal/store"
)

const (
	company        = "../../internal/importer/testdata/opsgenie-company.json"
	opsgenieSample = "../../schemas/opsgenie-export/example-minimal.json"
)

var integrationToken = regexp.MustCompile(`exc_int_[A-Za-z0-9_-]{20,}`)

// tokenStart is how a report names a token that was there before.
var tokenStart = regexp.MustCompile(`exc_int_\S+\.\.\.`)

// imports runs the command. Tokens in its output become TOKEN.
func (i *installation) imports(t *testing.T, want int, args ...string) (stdout, stderr string, tokens []string) {
	t.Helper()
	getenv := func(name string) string {
		return map[string]string{"EXCUBITOR_API_URL": i.url, "EXCUBITOR_API_TOKEN": i.token}[name]
	}
	var out, problems strings.Builder
	code := runImport(t.Context(), args, getenv, clock.NewFake(noon), &out, &problems)
	if code != want {
		t.Fatalf("exit code %d, want %d\n%s%s", code, want, out.String(), problems.String())
	}
	if strings.Contains(out.String()+problems.String(), i.token) {
		t.Error("the API token was printed")
	}
	tokens = integrationToken.FindAllString(out.String(), -1)
	return tokenStart.ReplaceAllString(integrationToken.ReplaceAllString(out.String(), "TOKEN"), "START..."), problems.String(), tokens
}

func save(t *testing.T, content string) (path string) {
	t.Helper()
	path = filepath.Join(t.TempDir(), "export.json")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil { //nolint:gosec // in a directory of the test
		t.Fatal(err)
	}
	return path
}

// golden compares a report with a file in testdata/import.
func golden(t *testing.T, name, got string) {
	t.Helper()
	path := filepath.Join("testdata", "import", name)
	if *updateGolden {
		if err := os.WriteFile(path, []byte(got), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	wantText(t, name, got, string(want))
}

func TestImport(t *testing.T) {
	t.Parallel()
	i := install(t)
	args := []string{"opsgenie", "-in", company, "-ingest-url", "https://oncall.example.com"}

	before := i.dump()
	stdout, stderr, tokens := i.imports(t, exitOK, append(args, "-dry-run")...)
	golden(t, "opsgenie-company-dry-run.txt", stdout+stderr)
	if i.dump() != before || len(tokens) > 0 {
		t.Error("the dry run has changed the database")
	}

	first, stderr, tokens := i.imports(t, exitOK, args...)
	golden(t, "opsgenie-company.txt", first+stderr)
	if len(tokens) != 3 {
		t.Errorf("%d tokens", len(tokens))
	}
	for _, token := range tokens {
		if _, err := i.store.IntegrationOfToken(t.Context(), token, noon); err != nil {
			t.Errorf("a token does not work: %v", err)
		}
	}

	before = i.dump()
	second, stderr, tokens := i.imports(t, exitOK, args...)
	golden(t, "opsgenie-company-again.txt", second+stderr)
	if i.dump() != before || len(tokens) > 0 {
		t.Error("the second import has changed the database")
	}

	// The admin who runs the import is in the file as an ordinary user.
	users, err := i.store.Users(t.Context(), store.Default.OrganizationID, "", 100)
	if err != nil {
		t.Fatal(err)
	}
	if users[0].Email != "ann@example.com" || users[0].Role != "admin" || users[0].Name != "ann" {
		t.Errorf("the import has changed the admin: %+v", users[0])
	}
}

// An import changes only what has changed in the source.
func TestImportAgainAfterAChange(t *testing.T) {
	t.Parallel()
	i := install(t)
	i.imports(t, exitOK, "opsgenie", "-in", company)
	content, err := os.ReadFile(company)
	if err != nil {
		t.Fatal(err)
	}
	text := replace(t, string(content), `"count": 3`, `"count": 2`, `"ends_at": "2027-01-14T07:30:00Z"`, `"ends_at": "2027-01-15T07:30:00Z"`)
	changed := save(t, text)
	stdout, _, _ := i.imports(t, exitOK, "opsgenie", "-in", changed)
	_, rest, _ := strings.Cut(stdout, "\nChanged on this server\n")
	got, _, _ := strings.Cut(rest, "\nChanged by the import")
	wantText(t, "what has changed", got, `~ escalation policy Core default
    repeat_count: "3" -> "2"
~ override Primary (Core), 2027-01-13T12:00:00Z to 2027-01-15T07:30:00Z
    override: "cid@example.com, 2027-01-13T12:00:00Z to 2027-01-14T07:30:00Z" -> "cid@example.com, 2027-01-13T12:00:00Z to 2027-01-15T07:30:00Z"
`)
}

func TestImportsThatFail(t *testing.T) {
	t.Parallel()
	i := install(t)
	content, err := os.ReadFile(opsgenieSample)
	if err != nil {
		t.Fatal(err)
	}
	broken := save(t, replace(t, string(content), `"unit": "weekly"`, `"unit": "monthly"`))
	for _, c := range []struct {
		args []string
		code int
		want string
	}{
		{nil, exitUsage, "Usage: excubitor import <source>"},
		{[]string{"nagios"}, exitUsage, `unknown source "nagios"`},
		{[]string{"opsgenie"}, exitUsage, "-in <file>"},
		{[]string{"opsgenie", "-in", broken, "-ingest-url", "example.com"}, exitUsage, "-ingest-url must be an address"},
		{[]string{"opsgenie", "-in", broken + "x"}, exitFailure, "no such file"},
		{
			[]string{"opsgenie", "-in", broken},
			exitFailure, "export.json: error: /schedules/0/layers/0/rotation/unit: must be one of: hourly, daily, weekly\nNothing was imported: 1 error.\n",
		},
	} {
		stdout, stderr, _ := i.imports(t, c.code, c.args...)
		if stdout != "" || !strings.Contains(stderr, c.want) {
			t.Errorf("%v: %s%s\nwant %s", c.args, stdout, stderr, c.want)
		}
	}
	if len(i.sent()) > 0 {
		t.Error("a request was sent")
	}

	i.token = i.newToken(t, "bob", "user")
	before := i.dump()
	if _, stderr, _ := i.imports(t, exitFailure, "opsgenie", "-in", company); !strings.Contains(stderr, "the server answered with 403 Forbidden") || !strings.HasSuffix(stderr, "Nothing was imported.\n") {
		t.Errorf("as a user who is no admin: %s", stderr)
	}
	i.token = "exc_api_wrong"
	if _, stderr, _ := i.imports(t, exitFailure, "opsgenie", "-in", company); !strings.Contains(stderr, "401 Unauthorized") {
		t.Errorf("with a wrong token: %s", stderr)
	}
	if i.dump() != before {
		t.Error("an import that failed has changed the database")
	}
}

// The import happened, but the answer got lost.
func TestImportWithoutAnAnswer(t *testing.T) {
	t.Parallel()
	i := install(t)
	i.loseAnswersOf = http.MethodPost
	_, stderr, _ := i.imports(t, exitFailure, "opsgenie", "-in", company)
	if !strings.Contains(stderr, "It is not known whether the import has happened.") {
		t.Errorf("the output is %s", stderr)
	}
	i.loseAnswersOf = ""
	stdout, _, _ := i.imports(t, exitOK, "opsgenie", "-in", company, "-dry-run")
	if !strings.Contains(stdout, "schedules                   0        0") {
		t.Errorf("the next run says\n%s", stdout)
	}
}
