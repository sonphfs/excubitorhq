// SPDX-License-Identifier: Apache-2.0

package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const onCallCompany = "../../internal/importer/grafanaoncall/testdata/company.json"

func TestImportFromGrafanaOnCall(t *testing.T) {
	t.Parallel()
	i := install(t)
	args := []string{"grafana-oncall", "-in", onCallCompany, "-ingest-url", "https://excubitor.example.com"}

	before := i.dump()
	dry, _, tokens := i.imports(t, exitOK, append(args, "-dry-run")...)
	if i.dump() != before || len(tokens) > 0 || !strings.Contains(dry, "Data default") {
		t.Errorf("the dry run has changed the database, or says\n%s", dry)
	}

	first, stderr, tokens := i.imports(t, exitOK, args...)
	golden(t, "grafana-oncall-company.txt", first+stderr)
	if len(tokens) == 0 {
		t.Error("no new webhook URLs")
	}
	for _, token := range tokens {
		if _, err := i.store.IntegrationOfToken(t.Context(), token, noon); err != nil {
			t.Errorf("a token does not work: %v", err)
		}
	}

	before = i.dump()
	second, _, tokens := i.imports(t, exitOK, args...)
	if i.dump() != before || len(tokens) > 0 || strings.Contains(second, "Changed on this server") {
		t.Errorf("the second import has changed the database, or says\n%s", second)
	}

	content, err := os.ReadFile(onCallCompany)
	if err != nil {
		t.Fatal(err)
	}
	broken := save(t, strings.ReplaceAll(string(content), `"type": "rolling_users"`, `"type": "rolling"`))
	if _, stderr, _ := i.imports(t, exitFailure, "grafana-oncall", "-in", broken); !strings.Contains(stderr, "/type: must be one of: single_event") || i.dump() != before {
		t.Errorf("a broken file: %s", stderr)
	}
}

func TestGrafanaOnCallCapture(t *testing.T) {
	t.Parallel()
	const token = "made-up-key-of-the-old-system" //nolint:gosec // as it says
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != token {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		if r.URL.Path == "/old/api/v1/webhooks/" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		fmt.Fprint(w, `{"next": null, "results": []}`)
	}))
	t.Cleanup(server.Close)
	capture := func(want int, key string, args ...string) (stdout, stderr string) {
		t.Helper()
		var out, problems strings.Builder
		getenv := func(name string) string { return map[string]string{onCallTokenVariable: key}[name] }
		if code := run(t.Context(), append([]string{"grafana-oncall"}, args...), getenv, &out, &problems); code != want {
			t.Fatalf("%v: exit code %d, want %d\n%s%s", args, code, want, out.String(), problems.String())
		}
		if key != "" && strings.Contains(out.String()+problems.String(), key) {
			t.Error("the token was printed")
		}
		return out.String(), problems.String()
	}
	path := filepath.Join(t.TempDir(), "oncall.json")

	for _, c := range []struct {
		key  string
		args []string
		want string
	}{
		{token, nil, "Usage: excubitor grafana-oncall <command>"},
		{token, []string{"export"}, `unknown command "export"`},
		{token, []string{"capture", "-out", path}, "-url <address>"},
		{token, []string{"capture", "-url", server.URL}, "-out <file>"},
		{"", []string{"capture", "-url", server.URL, "-out", path}, "set the environment variable GRAFANA_ONCALL_TOKEN"},
	} {
		if _, stderr := capture(exitUsage, c.key, c.args...); !strings.Contains(stderr, c.want) {
			t.Errorf("%v: %s\nwant %s", c.args, stderr, c.want)
		}
	}

	if _, stderr := capture(exitFailure, "wrong-key", "capture", "-url", server.URL+"/old", "-out", path); !strings.Contains(stderr, "the API rejects the token") {
		t.Errorf("a wrong token: %s", stderr)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("a capture that failed has left a file: %v", err)
	}

	// One list is missing: the file is there, and the exit code says so.
	_, stderr := capture(exitFailure, token, "capture", "-url", server.URL+"/old", "-out", path)
	if !strings.Contains(stderr, "WARNING: the file holds personal data") || !strings.Contains(stderr, "1 list could not be read") {
		t.Errorf("the output is %s", stderr)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Errorf("the file has the mode %v", info.Mode())
	}
	content, err := os.ReadFile(path)
	if err != nil || strings.Contains(string(content), token) || !strings.Contains(string(content), `"list": "webhooks"`) {
		t.Errorf("%v, the file is %s", err, content)
	}
	if _, stderr := capture(exitFailure, token, "capture", "-url", server.URL+"/old", "-out", path); !strings.Contains(stderr, "file exists") {
		t.Errorf("a file that is there: %s", stderr)
	}
}
