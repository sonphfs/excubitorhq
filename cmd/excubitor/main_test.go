// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"strings"
	"testing"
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
