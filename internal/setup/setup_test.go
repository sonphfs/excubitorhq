// SPDX-License-Identifier: Apache-2.0

package setup

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"testing"
)

func read(t *testing.T, dir, name string) string {
	t.Helper()
	text, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	return string(text)
}

func secrets(t *testing.T, dir string) []string {
	t.Helper()
	var values []string
	for _, name := range []string{"EXCUBITOR_MASTER_KEY", "EXCUBITOR_INGEST_TOKEN", "POSTGRES_PASSWORD"} {
		found := regexp.MustCompile(`(?m)^` + name + `=([0-9a-f]{64})$`).FindStringSubmatch(read(t, dir, EnvFile))
		if found == nil {
			t.Fatalf("%s is not 32 random bytes", name)
		}
		values = append(values, found[1])
	}
	return values
}

func TestWrite(t *testing.T) {
	first, second := t.TempDir(), t.TempDir()
	for _, dir := range []string{first, second} {
		written, err := Write(dir, Options{Image: "example.com/excubitor:v1.2.3", TelegramChatID: "42"})
		if err != nil || !slices.Equal(written, []string{EnvFile, ComposeFile}) {
			t.Fatalf("Write = %v, %v", written, err)
		}
	}

	all := append(secrets(t, first), secrets(t, second)...)
	slices.Sort(all)
	if len(slices.Compact(all)) != 6 {
		t.Error("two secrets are the same")
	}
	info, err := os.Stat(filepath.Join(first, EnvFile))
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Errorf("mode of %s = %o, want 600", EnvFile, info.Mode().Perm())
	}
	if !strings.Contains(read(t, first, EnvFile), "\nEXCUBITOR_TELEGRAM_CHAT_ID=42\n") {
		t.Error("the chat is not in the file")
	}
	file := read(t, first, ComposeFile)
	if strings.Contains(file, placeholder) || strings.Count(file, "example.com/excubitor:v1.2.3") != 1 {
		t.Errorf("the image of the server is wrong:\n%s", file)
	}
}

func TestWriteNeverChangesAFile(t *testing.T) {
	dir := t.TempDir()
	if _, err := Write(dir, Options{Image: "a"}); err != nil {
		t.Fatal(err)
	}
	before := read(t, dir, EnvFile) + read(t, dir, ComposeFile)

	written, err := Write(dir, Options{Image: "b"})
	if err != nil || len(written) != 0 || read(t, dir, EnvFile)+read(t, dir, ComposeFile) != before {
		t.Errorf("a second run wrote %v, %v", written, err)
	}

	// A new version of the file, with the secrets of the installation.
	if err := os.Remove(filepath.Join(dir, ComposeFile)); err != nil {
		t.Fatal(err)
	}
	written, err = Write(dir, Options{Image: "b"})
	if err != nil || !slices.Equal(written, []string{ComposeFile}) || !strings.HasPrefix(before, read(t, dir, EnvFile)) {
		t.Errorf("without %s, Write = %v, %v", ComposeFile, written, err)
	}

	// New secrets would not fit the database that exists.
	if err := os.Remove(filepath.Join(dir, EnvFile)); err != nil {
		t.Fatal(err)
	}
	if written, err := Write(dir, Options{Image: "b"}); !errors.Is(err, ErrEnvMissing) || len(written) != 0 {
		t.Errorf("without %s, Write = %v, %v", EnvFile, written, err)
	}
}
