// SPDX-License-Identifier: Apache-2.0

package config

import (
	"strings"
	"testing"

	"github.com/sonphfs/excubitorhq/internal/app"
)

func from(values map[string]string) func(string) string {
	return func(name string) string { return values[name] }
}

func TestLoad(t *testing.T) {
	complete := map[string]string{
		DatabaseURL: "postgres://x", IngestToken: strings.Repeat("t", 32), TelegramBotToken: "1:x", TelegramChatID: "42",
	}
	c, err := Load(from(complete), app.AllRoles())
	if err != nil {
		t.Fatal(err)
	}
	if c.ListenAddress != ":8080" || c.TelegramAPI != "https://api.telegram.org" {
		t.Errorf("defaults = %+v", c)
	}

	// Every problem is named at once, and no value is shown.
	_, err = Load(from(map[string]string{IngestToken: "short-secret", TelegramAPI: "ftp://x"}), app.AllRoles())
	if err == nil {
		t.Fatal("wrong settings were accepted")
	}
	for _, name := range []string{DatabaseURL, IngestToken, TelegramBotToken, TelegramChatID, TelegramAPI} {
		if !strings.Contains(err.Error(), name) {
			t.Errorf("the error does not name %s: %v", name, err)
		}
	}
	if strings.Contains(err.Error(), "short-secret") {
		t.Errorf("the error shows a value: %v", err)
	}

	// A role asks only for what it uses.
	if _, err := Load(from(map[string]string{DatabaseURL: "postgres://x"}), []app.Role{app.API}); err != nil {
		t.Error(err)
	}
}

func TestHelpNamesEveryVariable(t *testing.T) {
	for _, name := range []string{DatabaseURL, ListenAddress, IngestToken, TelegramBotToken, TelegramChatID, TelegramAPI} {
		if !strings.Contains(Help, name) {
			t.Errorf("the help text lacks %s", name)
		}
	}
}
