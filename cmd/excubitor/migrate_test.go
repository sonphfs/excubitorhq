// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"io/fs"
	"os"
	"os/exec"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/sonphfs/excubitorhq/internal/app/config"
	"github.com/sonphfs/excubitorhq/internal/platform/db"
	"github.com/sonphfs/excubitorhq/internal/platform/db/dbtest"
	"github.com/sonphfs/excubitorhq/migrations"
)

func TestMigratePreparesAnEmptyDatabase(t *testing.T) {
	url := dbtest.Empty(t)
	getenv := func(name string) string {
		if name == config.DatabaseURL {
			return url
		}
		return ""
	}
	for i, wantApplied := range []bool{true, false} {
		var stdout, stderr bytes.Buffer
		if code := run(t.Context(), []string{"migrate"}, getenv, &stdout, &stderr); code != exitOK {
			t.Fatalf("exit code %d: %s", code, stderr.String())
		}
		if got := strings.Contains(stdout.String(), "Applied 00001_inbox.sql"); got != wantApplied {
			t.Errorf("run %d: applied = %v, want %v:\n%s", i+1, got, wantApplied, stdout.String())
		}
	}

	var partitions int
	if err := dbtest.Open(t, url).QueryRow(t.Context(),
		"SELECT count(*) FROM pg_inherits WHERE inhparent = 'alert_event'::regclass").Scan(&partitions); err != nil {
		t.Fatal(err)
	}
	if partitions != 8 {
		t.Errorf("%d partitions, want today and 7 days", partitions)
	}
}

// program returns a command of the real program.
func program(t *testing.T, databaseURL string, args ...string) (command *exec.Cmd, output *bytes.Buffer) {
	t.Helper()
	command = exec.CommandContext(t.Context(), os.Args[0], args...) //nolint:gosec // this test binary itself
	command.Env = append(os.Environ(), asProgram+"=1", config.DatabaseURL+"="+databaseURL, config.MasterKey+"="+masterKey,
		config.ListenAddress+"=127.0.0.1:0", config.APIAddress+"=127.0.0.1:0", config.InternalAddress+"=127.0.0.1:0",
		config.IngestToken+"="+ingestToken, config.TelegramBotToken+"=1:made-up", config.TelegramChatID+"=42", config.TelegramAPI+"=http://127.0.0.1:1")
	output = &bytes.Buffer{}
	command.Stdout, command.Stderr = output, output
	return command, output
}

// AC-N12-01.
func TestTwoMigrationsAtOnceRunOnce(t *testing.T) {
	t.Parallel()
	url := dbtest.Empty(t)
	var commands [2]*exec.Cmd
	var outputs [2]*bytes.Buffer
	for i := range commands {
		commands[i], outputs[i] = program(t, url, "migrate")
		if err := commands[i].Start(); err != nil {
			t.Fatal(err)
		}
	}
	both := ""
	for i, command := range commands {
		if err := command.Wait(); err != nil {
			t.Errorf("process %d: %v\n%s", i, err, outputs[i])
		}
		both += outputs[i].String()
	}
	files, err := fs.Glob(migrations.FS, "*.sql")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range files {
		if n := strings.Count(both, "Applied "+name+"\n"); n != 1 {
			t.Errorf("%s was applied %d times", name, n)
		}
	}
	if strings.Count(both, "River migrations") != 1 || strings.Count(both, "up to date") != 2 {
		t.Errorf("output:\n%s", both)
	}
	var rows, versions int
	if err := dbtest.Open(t, url).QueryRow(t.Context(), "SELECT count(*), count(DISTINCT version_id) FROM goose_db_version WHERE version_id > 0").Scan(&rows, &versions); err != nil {
		t.Fatal(err)
	}
	if rows != len(files) || versions != rows {
		t.Errorf("%d rows for %d versions, want %d", rows, versions, len(files))
	}
}

// AC-N12-06.
func TestAMigrationThatCannotGetItsLockLetsAlertsPass(t *testing.T) {
	t.Parallel()
	_, telegram := startTelegram(t)
	url := dbtest.New(t)
	s := startServer(t, url, telegram, "ingest")
	reader, err := dbtest.Open(t, url).Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = reader.Rollback(t.Context()) }()
	if _, err := reader.Exec(t.Context(), "SELECT count(*) FROM alert_event"); err != nil {
		t.Fatal(err)
	}

	files := fstest.MapFS{"90001_wider.sql": {Data: []byte("-- +goose Up\nALTER TABLE alert_event ADD COLUMN wider int;")}}
	names, err := fs.Glob(migrations.FS, "*.sql")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range names {
		content, err := fs.ReadFile(migrations.FS, name)
		if err != nil {
			t.Fatal(err)
		}
		files[name] = &fstest.MapFile{Data: content}
	}
	done := make(chan error, 1)
	go func() { done <- migrate(t.Context(), url, files, func(string) {}) }()
	sent := 0
	for running := true; running; sent++ {
		select {
		case err = <-done:
			running = false
		default:
		}
		s.sendAlert(t, `{"title":"Disk is full"}`) // checks for the answer 202
	}
	if !db.IsLockTimeout(err) || !strings.Contains(err.Error(), "Run the command again") {
		t.Errorf("migrate: %v", err)
	}
	var stored int
	if err := reader.QueryRow(t.Context(), "SELECT count(*) FROM alert_event").Scan(&stored); err != nil || stored != sent {
		t.Errorf("%d events stored, %v; want %d", stored, err, sent)
	}
	if err := reader.Rollback(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := migrate(t.Context(), url, files, func(string) {}); err != nil {
		t.Errorf("the second try: %v", err)
	}
}

// AC-N12-02 on the real program, and the first half of AC-N12-03.
func TestServeRefusesASchemaThatDoesNotFit(t *testing.T) {
	t.Parallel()
	refused := func(url, text string) {
		t.Helper()
		serve, output := program(t, url, "serve")
		if err := serve.Run(); err == nil || serve.ProcessState.ExitCode() != exitFailure {
			t.Errorf("serve ended with %v", err)
		}
		if !strings.Contains(output.String(), text) {
			t.Errorf("the log lacks %q:\n%s", text, output)
		}
	}
	empty := dbtest.Empty(t)
	refused(empty, `it has the version 0, and the program needs`)
	refused(empty, `Run \"excubitor migrate\"`)
	if hasSchema(t, empty) {
		t.Error("serve changed the schema")
	}

	later := dbtest.New(t)
	if _, err := dbtest.Open(t, later).Exec(t.Context(), `INSERT INTO goose_db_version (version_id, is_applied) VALUES (90001, true);
		CREATE OR REPLACE FUNCTION schema_oldest_version() RETURNS bigint LANGUAGE sql IMMUTABLE AS 'SELECT 90001::bigint'`); err != nil {
		t.Fatal(err)
	}
	refused(later, "it has the version 90001, which needs a program for the version 90001 or later")
	migrate, output := program(t, later, "migrate")
	if err := migrate.Run(); err == nil || !strings.Contains(output.String(), "too new") {
		t.Errorf("migrate with a schema that is too new: %v\n%s", err, output)
	}
}

func hasSchema(t *testing.T, url string) (exists bool) {
	t.Helper()
	if err := dbtest.Open(t, url).QueryRow(t.Context(), "SELECT to_regclass('alert_event') IS NOT NULL").Scan(&exists); err != nil {
		t.Fatal(err)
	}
	return exists
}

// AC-N12-03.
func TestOnlyASingleProcessMigratesAtStart(t *testing.T) {
	t.Parallel()
	_, telegram := startTelegram(t)
	url := dbtest.Empty(t)
	other, err := db.Open(t.Context(), url, db.Options{Name: "ingest", MaxConns: 1}) // like a server with this role
	if err != nil {
		t.Fatal(err)
	}
	serve, output := program(t, url, "serve")
	serve.Env = append(serve.Env, config.AutoMigrate+"=true")
	if err := serve.Run(); err == nil || !strings.Contains(output.String(), "another server uses the database") {
		t.Errorf("serve next to another server: %v\n%s", err, output)
	}
	if hasSchema(t, url) {
		t.Error("serve changed the schema next to another server")
	}
	other.Close()

	s := startServer(t, url, telegram, "ingest,engine,notifier,api", config.AutoMigrate+"=true")
	s.sendAlert(t, `{"title":"Disk is full"}`)
	s.terminate(t)
}
