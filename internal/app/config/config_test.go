// SPDX-License-Identifier: Apache-2.0

package config

import (
	"log/slog"
	"strings"
	"testing"

	"github.com/sonphfs/excubitorhq/internal/app"
)

func from(values map[string]string) func(string) string {
	return func(name string) string { return values[name] }
}

func TestLoad(t *testing.T) {
	complete := map[string]string{
		DatabaseURL: "postgres://x", MasterKey: strings.Repeat("5a", 32), IngestToken: strings.Repeat("t", 32), TelegramBotToken: "1:x", TelegramChatID: "42",
	}
	c, err := Load(from(complete), app.AllRoles())
	if err != nil {
		t.Fatal(err)
	}
	if c.ListenAddress != ":8080" || c.APIAddress != "127.0.0.1:8082" || c.TelegramAPI != "https://api.telegram.org" ||
		c.InternalAddress != "127.0.0.1:9464" || c.LogLevel != slog.LevelInfo || c.LogText || c.DatabasePollOnly || c.IngestMaxBody != 1<<20 || c.EventRetention != 90 || c.IngestSourceType != "generic" {
		t.Errorf("defaults = %+v", c)
	}

	// Every problem is named at once, and no value is shown.
	_, err = Load(from(map[string]string{MasterKey: "short-secret", IngestToken: "short-secret", TelegramAPI: "ftp://x", LogLevel: "loud", LogFormat: "xml", DatabasePollOnly: "1", AutoMigrate: "yes", IngestMaxBody: "1023", EventRetention: "0", IngestSourceType: "nagios"}), app.AllRoles())
	if err == nil {
		t.Fatal("wrong settings were accepted")
	}
	for _, name := range []string{DatabaseURL, MasterKey, IngestToken, TelegramBotToken, TelegramChatID, TelegramAPI, LogLevel, LogFormat, DatabasePollOnly, AutoMigrate, IngestMaxBody, IngestSourceType, EventRetention} {
		if !strings.Contains(err.Error(), name) {
			t.Errorf("the error does not name %s: %v", name, err)
		}
	}
	if strings.Contains(err.Error(), "short-secret") {
		t.Errorf("the error shows a value: %v", err)
	}

	complete[LogLevel], complete[LogFormat], complete[DatabasePollOnly], complete[IngestSourceType] = "debug", "text", "true", "grafana"
	if c, err := Load(from(complete), app.AllRoles()); err != nil || c.LogLevel != slog.LevelDebug || !c.LogText || !c.DatabasePollOnly || c.IngestSourceType != "grafana" {
		t.Errorf("settings = %+v, %v", c, err)
	}

	complete[AutoMigrate] = "true"
	if _, err := Load(from(complete), app.AllRoles()); err == nil || !strings.Contains(err.Error(), "PgBouncer") {
		t.Errorf("a migration at start through PgBouncer: %v", err)
	}
	complete[DatabasePollOnly] = "false"
	if c, err := Load(from(complete), app.AllRoles()); err != nil || !c.AutoMigrate {
		t.Errorf("a migration at start: %+v, %v", c, err)
	}
	if _, err := Load(from(complete), []app.Role{app.Ingest, app.Engine, app.Notifier}); err == nil || !strings.Contains(err.Error(), "all roles") {
		t.Errorf("a migration at start of some roles: %v", err)
	}
	delete(complete, AutoMigrate)

	for text, ok := range map[string]bool{"1024": true, "16777216": true, "16777217": false, "1MB": false, "-1": false, "99999999999999999999": false} {
		complete[IngestMaxBody] = text
		if _, err := Load(from(complete), app.AllRoles()); (err == nil) != ok {
			t.Errorf("a body limit of %s: %v", text, err)
		}
	}

	// A role asks only for what it uses, and every role for the master key.
	if _, err := Load(from(map[string]string{DatabaseURL: "postgres://x", MasterKey: complete[MasterKey]}), []app.Role{app.API}); err != nil {
		t.Error(err)
	}
	for _, role := range app.AllRoles() {
		delete(complete, MasterKey)
		if _, err := Load(from(complete), []app.Role{role}); err == nil || !strings.Contains(err.Error(), MasterKey+" is not set") {
			t.Errorf("%s without a master key: %v", role, err)
		}
	}
}

func TestHelpNamesEveryVariable(t *testing.T) {
	for _, name := range []string{DatabaseURL, AutoMigrate, MasterKey, OtherMasterKeys, ListenAddress, APIAddress, IngestToken, TelegramBotToken, TelegramChatID, TelegramAPI, InternalAddress, LogLevel, LogFormat, DatabasePollOnly, IngestMaxBody, IngestSourceType, EventRetention} {
		if !strings.Contains(Help, name) {
			t.Errorf("the help text lacks %s", name)
		}
	}
}
