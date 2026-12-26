// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/sonphfs/excubitorhq/internal/app/config"
	"github.com/sonphfs/excubitorhq/internal/platform/db/dbtest"
	"github.com/sonphfs/excubitorhq/internal/platform/secret"
)

// The operator changes the key as docs/running.md says, and forgets steps.
func TestChangingTheMasterKey(t *testing.T) {
	t.Parallel()
	_, telegram := startTelegram(t)
	database := dbtest.New(t)
	var made bytes.Buffer
	if code := run(t.Context(), []string{"keys", "new"}, os.Getenv, &made, &made); code != exitOK {
		t.Fatalf("keys new: %s", made.String())
	}
	first, second := strings.TrimSpace(made.String()), secret.NewKey()

	startServer(t, database, telegram, "api", config.MasterKey+"="+first).terminate(t)

	// serve returns the log of a server that refuses to run.
	refused := func(current, others string) string {
		t.Helper()
		command := exec.CommandContext(t.Context(), os.Args[0], "serve", "--roles", "engine,api") //nolint:gosec // this test binary itself
		command.Env = append(os.Environ(), asProgram+"=1", config.DatabaseURL+"="+database, config.APIAddress+"=127.0.0.1:0", config.InternalAddress+"=127.0.0.1:0",
			config.TelegramChatID+"=42", config.MasterKey+"="+current, config.OtherMasterKeys+"="+others)
		log, err := command.CombinedOutput()
		if err == nil || command.ProcessState.ExitCode() != exitFailure {
			t.Errorf("the server ended with %v:\n%s", err, log)
		}
		if strings.Contains(string(log), current) {
			t.Error("the log shows a master key")
		}
		return string(log)
	}
	rotate := func(current, others string) (int, string) {
		t.Helper()
		var out bytes.Buffer
		code := run(t.Context(), []string{"keys", "rotate"}, func(name string) string {
			return map[string]string{config.DatabaseURL: database, config.MasterKey: current, config.OtherMasterKeys: others}[name]
		}, &out, &out)
		return code, out.String()
	}

	if log := refused(second, ""); !strings.Contains(log, "the database needs another master key") || !strings.Contains(log, config.OtherMasterKeys) {
		t.Errorf("the log does not say what is wrong:\n%s", log)
	}
	if code, out := rotate(second, ""); code != exitFailure || !strings.Contains(out, config.OtherMasterKeys) {
		t.Errorf("rotate without the old key: %d, %s", code, out)
	}
	startServer(t, database, telegram, "api", config.MasterKey+"="+second, config.OtherMasterKeys+"="+first).terminate(t)
	for _, want := range []string{"master key: 1.", "master key: 0."} {
		if code, out := rotate(second, first); code != exitOK || !strings.Contains(out, want) {
			t.Errorf("rotate: %d, %s, want %q", code, out, want)
		}
	}
	startServer(t, database, telegram, "api", config.MasterKey+"="+second).terminate(t)
	refused(first, "")
}
