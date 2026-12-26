// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/sonphfs/excubitorhq/internal/app/config"
)

func TestRun(t *testing.T) {
	tests := []struct {
		name       string
		args       []string
		wantCode   int
		wantStdout string
		wantStderr string
	}{
		{name: "version", args: []string{"version"}, wantCode: 0, wantStdout: "excubitor "},
		{name: "version flag", args: []string{"--version"}, wantCode: 0, wantStdout: "excubitor "},
		{name: "help", args: []string{"help"}, wantCode: 0, wantStdout: "Usage: excubitor"},
		{name: "no arguments", args: nil, wantCode: 2, wantStderr: "Usage: excubitor"},
		{name: "opsgenie without a command", args: []string{"opsgenie"}, wantCode: 2, wantStderr: "Usage: excubitor opsgenie"},
		{name: "opsgenie help", args: []string{"opsgenie", "help"}, wantCode: 0, wantStdout: "Usage: excubitor opsgenie"},
		{name: "unknown opsgenie command", args: []string{"opsgenie", "nope"}, wantCode: 2, wantStderr: `unknown command "nope"`},
		{name: "capture help", args: []string{"opsgenie", "capture", "-h"}, wantCode: 0, wantStderr: "OPSGENIE_API_KEY"},
		{name: "capture without a directory", args: []string{"opsgenie", "capture"}, wantCode: 2, wantStderr: "-out"},
		{name: "capture without a key", args: []string{"opsgenie", "capture", "-out", "x"}, wantCode: 2, wantStderr: "OPSGENIE_API_KEY"},
		{name: "capture takes no key flag", args: []string{"opsgenie", "capture", "-api-key", "x"}, wantCode: 2, wantStderr: "not defined"},
		{name: "capture cannot skip TLS checks", args: []string{"opsgenie", "capture", "-insecure"}, wantCode: 2, wantStderr: "not defined"},
		{name: "convert help", args: []string{"opsgenie", "convert", "-h"}, wantCode: 0, wantStderr: "no network"},
		{name: "convert without flags", args: []string{"opsgenie", "convert"}, wantCode: 2, wantStderr: "-in"},
		{name: "convert without a capture", args: []string{"opsgenie", "convert", "-in", "nowhere", "-out", "x"}, wantCode: 1, wantStderr: "nowhere"},
		{name: "apply help", args: []string{"apply", "-h"}, wantCode: 0, wantStderr: "EXCUBITOR_API_TOKEN"},
		{name: "apply without a file", args: []string{"apply"}, wantCode: 2, wantStderr: "-file"},
		{name: "apply without a token", args: []string{"apply", "-file", "x"}, wantCode: 2, wantStderr: "EXCUBITOR_API_TOKEN"},
		{name: "apply takes no token flag", args: []string{"apply", "-token", "x"}, wantCode: 2, wantStderr: "not defined"},
		{name: "apply with a stray argument", args: []string{"apply", "-file", "x", "y"}, wantCode: 2, wantStderr: "-file"},
		{name: "serve help", args: []string{"serve", "-h"}, wantCode: 0, wantStderr: "EXCUBITOR_INGEST_TOKEN"},
		{name: "serve without settings", args: []string{"serve"}, wantCode: 2, wantStderr: "EXCUBITOR_DATABASE_URL"},
		{name: "serve with an unknown role", args: []string{"serve", "--roles", "worker"}, wantCode: 2, wantStderr: `unknown role "worker"`},
		{name: "serve without a role", args: []string{"serve", "--roles="}, wantCode: 2, wantStderr: "unknown role"},
		{name: "serve with a stray argument", args: []string{"serve", "api"}, wantCode: 2, wantStderr: "unexpected argument"},
		{name: "migrate help", args: []string{"migrate", "-h"}, wantCode: 0, wantStderr: "EXCUBITOR_DATABASE_URL"},
		{name: "migrate without a database", args: []string{"migrate"}, wantCode: 2, wantStderr: "EXCUBITOR_DATABASE_URL"},
		{name: "migrate with a stray argument", args: []string{"migrate", "down"}, wantCode: 2, wantStderr: "unexpected argument"},
		{name: "healthcheck help", args: []string{"healthcheck", "-h"}, wantCode: 0, wantStderr: "EXCUBITOR_INTERNAL_ADDRESS"},
		{name: "healthcheck with a stray argument", args: []string{"healthcheck", "ready"}, wantCode: 2, wantStderr: "unexpected argument"},
		{name: "AC-N16-01: serve without a master key", args: []string{"serve"}, wantCode: 2, wantStderr: "EXCUBITOR_MASTER_KEY is not set"},
		{name: "keys without a command", args: []string{"keys"}, wantCode: 2, wantStderr: "Usage:"},
		{name: "keys help", args: []string{"keys", "help"}, wantCode: 0, wantStderr: "EXCUBITOR_OTHER_MASTER_KEYS"},
		{name: "unknown keys command", args: []string{"keys", "delete"}, wantCode: 2, wantStderr: `unknown command "delete"`},
		{name: "keys with a stray argument", args: []string{"keys", "new", "2"}, wantCode: 2, wantStderr: "unexpected argument"},
		{name: "rotate without settings", args: []string{"keys", "rotate"}, wantCode: 2, wantStderr: "EXCUBITOR_DATABASE_URL"},
		{name: "unknown command", args: []string{"nope"}, wantCode: 2, wantStderr: `unknown command "nope"`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer

			code := run(t.Context(), tt.args, func(string) string { return "" }, &stdout, &stderr)

			if code != tt.wantCode {
				t.Errorf("exit code = %d, want %d", code, tt.wantCode)
			}
			if !strings.Contains(stdout.String(), tt.wantStdout) {
				t.Errorf("stdout = %q, want it to contain %q", stdout.String(), tt.wantStdout)
			}
			if !strings.Contains(stderr.String(), tt.wantStderr) {
				t.Errorf("stderr = %q, want it to contain %q", stderr.String(), tt.wantStderr)
			}
		})
	}
}

func TestCaptureRejectsAnUnknownRegion(t *testing.T) {
	var stdout, stderr bytes.Buffer
	args := []string{"opsgenie", "capture", "-region", "mars", "-out", t.TempDir() + "/capture"}
	key := func(string) string { return "test-key-value" }

	code := run(t.Context(), args, key, &stdout, &stderr)

	if code != 1 || !strings.Contains(stderr.String(), `unknown region "mars"`) {
		t.Fatalf("exit code = %d, stderr = %q", code, stderr.String())
	}
	if !strings.Contains(stderr.String(), "personal data") {
		t.Errorf("stderr = %q, want the personal data warning", stderr.String())
	}
	if strings.Contains(stdout.String()+stderr.String(), "test-key-value") {
		t.Error("the output holds the API key")
	}
}

func TestConvertWritesAPrivateFileAndAReport(t *testing.T) {
	in := t.TempDir()
	manifest := `{"format_version":"1.0","api_base_url":"https://api.opsgenie.com","started_at":"2027-01-31T12:00:00Z",
		"failures":[{"kind":"team_list","request":"/v2/teams","error":"the API answered 403 Forbidden"}]}`
	if err := os.WriteFile(filepath.Join(in, "manifest.json"), []byte(manifest), 0o600); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "export.json")
	args := []string{"opsgenie", "convert", "-in", in, "-out", out}
	noEnv := func(string) string { return "" }

	var stdout, stderr bytes.Buffer
	if code := run(t.Context(), args, noEnv, &stdout, &stderr); code != 0 {
		t.Fatalf("exit code = %d, stderr = %s", code, stderr.String())
	}

	var doc map[string]any
	content, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(content, &doc); err != nil || doc["schema_version"] != "1.0" {
		t.Errorf("document = %s, error %v", content, err)
	}
	report, err := os.ReadFile(out + ".report.txt")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(report), "/v2/teams") || stdout.String() != string(report) {
		t.Errorf("report = %s\nstdout = %s", report, stdout.String())
	}
	if runtime.GOOS != "windows" {
		for _, path := range []string{out, out + ".report.txt"} {
			if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0o600 {
				t.Errorf("%s: mode %v, error %v, want 0600", path, info.Mode(), err)
			}
		}
	}

	// A second run does not overwrite the first result.
	if code := run(t.Context(), args, noEnv, &stdout, &stderr); code != 1 || !strings.Contains(stderr.String(), "exists") {
		t.Errorf("second run: exit code = %d, stderr = %s", code, stderr.String())
	}

	// An existing -out is found before a report is written.
	other := filepath.Join(t.TempDir(), "other.txt")
	if code := run(t.Context(), append(args, "-report", other), noEnv, &stdout, &stderr); code != 1 {
		t.Errorf("run with an existing -out: exit code = %d", code)
	}
	if _, err := os.Stat(other); !os.IsNotExist(err) {
		t.Errorf("the failed run left a report: %v", err)
	}
}

func TestServeRunsTheChosenRolesUntilStopped(t *testing.T) {
	ctx, stop := context.WithCancel(t.Context())
	stop()
	getenv := func(name string) string {
		return map[string]string{config.DatabaseURL: "postgres://127.0.0.1:1/x", config.MasterKey: strings.Repeat("5a", 32), config.TelegramChatID: "42", config.InternalAddress: "127.0.0.1:0"}[name]
	}
	var stderr bytes.Buffer
	if code := run(ctx, []string{"serve", "--roles", "engine,api"}, getenv, nil, &stderr); code != exitOK {
		t.Fatalf("exit code %d, want 0", code)
	}

	started := map[string]bool{}
	for line := range strings.Lines(stderr.String()) {
		var entry struct{ Msg, Role string }
		if err := json.Unmarshal([]byte(line), &entry); err != nil {
			t.Fatalf("not a JSON log line: %s", line)
		}
		if entry.Msg == "role started" {
			started[entry.Role] = true
		}
	}
	if len(started) != 3 || !started["engine"] || !started["api"] || !started[string(mainRole)] {
		t.Errorf("started roles = %v, want engine, api and main", started)
	}
}
