// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sonphfs/excubitorhq/internal/app/config"
	"github.com/sonphfs/excubitorhq/internal/setup"
	"github.com/sonphfs/excubitorhq/internal/version"
)

func TestInit(t *testing.T) {
	settings := map[string]string{}
	initialize := func(args ...string) (code int, stdout, stderr string) {
		var out, errOut bytes.Buffer
		code = run(t.Context(), append([]string{"init"}, args...), func(name string) string { return settings[name] }, &out, &errOut)
		return code, out.String(), errOut.String()
	}
	dir := t.TempDir()

	// A build that is not a release has no image of its own.
	if code, _, stderr := initialize("-dir", dir); code != exitUsage || !strings.Contains(stderr, "-image") {
		t.Errorf("development build: exit code = %d, stderr = %q", code, stderr)
	}

	old := version.Version
	t.Cleanup(func() { version.Version = old })
	version.Version = "v1.2.3"
	settings[config.TelegramChatID] = "42\nEXCUBITOR_LOG_LEVEL=debug"
	if code, _, _ := initialize("-dir", dir); code != exitUsage {
		t.Errorf("a value with a line break: exit code = %d", code)
	}
	settings[config.TelegramChatID] = "42"
	code, stdout, stderr := initialize("-dir", dir)
	if code != exitOK || !strings.Contains(stdout, "Fill in") || !strings.Contains(stdout, "docker compose up") {
		t.Fatalf("exit code = %d, stdout = %q, stderr = %q", code, stdout, stderr)
	}
	file, err := os.ReadFile(filepath.Join(dir, setup.ComposeFile))
	if err != nil || !strings.Contains(string(file), " ghcr.io/sonphfs/excubitorhq:v1.2.3\n") {
		t.Errorf("the image is not the one of the release: %v\n%s", err, file)
	}

	if code, stdout, _ := initialize("-dir", dir); code != exitOK || !strings.Contains(stdout, "Nothing changed") {
		t.Errorf("second run: exit code = %d, stdout = %q", code, stdout)
	}
	if err := os.Remove(filepath.Join(dir, setup.EnvFile)); err != nil {
		t.Fatal(err)
	}
	if code, _, stderr := initialize("-dir", dir); code != exitFailure || !strings.Contains(stderr, "Put the file back") {
		t.Errorf("without .env: exit code = %d, stderr = %q", code, stderr)
	}
	if code, _, _ := initialize("-dir", filepath.Join(dir, "missing")); code != exitFailure {
		t.Errorf("no such directory: exit code = %d", code)
	}
}
