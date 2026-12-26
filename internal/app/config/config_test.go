// SPDX-License-Identifier: Apache-2.0

package config

import (
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sonphfs/excubitorhq/internal/app"
	"github.com/sonphfs/excubitorhq/internal/notify/email"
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
		c.InternalAddress != "127.0.0.1:9464" || c.LogLevel != slog.LevelInfo || c.LogText || c.DatabasePollOnly || c.IngestMaxBody != 1<<20 || c.IngestRate != 100 || c.IngestDailyBytes != 1<<30 || len(c.TrustedProxies) != 0 || c.EventRetention != 90 || c.IngestSourceType != "generic" {
		t.Errorf("defaults = %+v", c)
	}

	// Every problem is named at once, and no value is shown.
	_, err = Load(from(map[string]string{MasterKey: "short-secret", IngestToken: "short-secret", TelegramAPI: "ftp://x", LogLevel: "loud", LogFormat: "xml", DatabasePollOnly: "1", AutoMigrate: "yes", IngestMaxBody: "1023", IngestRate: "0", TrustedProxies: "proxy.example.com", EventRetention: "0", IngestSourceType: "nagios", OutboundPrivate: "127.0.0.1", BreakGlassChatID: "42"}), app.AllRoles())
	if err == nil {
		t.Fatal("wrong settings were accepted")
	}
	for _, name := range []string{DatabaseURL, MasterKey, IngestToken, TelegramBotToken, TelegramChatID, TelegramAPI, LogLevel, LogFormat, DatabasePollOnly, AutoMigrate, IngestMaxBody, IngestRate, TrustedProxies, IngestSourceType, EventRetention, OutboundPrivate, BreakGlassChatID} {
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

	complete[BreakGlassChatID] = "-7"
	if c, err := Load(from(complete), app.AllRoles()); err != nil || c.BreakGlassChatID != "-7" || c.BreakGlassToken != "1:x" {
		t.Errorf("a break-glass chat of the same bot: %+v, %v", c, err)
	}
	complete[BreakGlassToken] = "2:y"
	if c, err := Load(from(complete), app.AllRoles()); err != nil || c.BreakGlassToken != "2:y" {
		t.Errorf("a break-glass chat of another bot: %+v, %v", c, err)
	}
	delete(complete, BreakGlassChatID)
	if _, err := Load(from(complete), app.AllRoles()); err == nil || !strings.Contains(err.Error(), BreakGlassChatID) {
		t.Errorf("a break-glass bot without a chat: %v", err)
	}
	delete(complete, BreakGlassToken)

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

// EXC-213: without a secret the process refuses to start.
func TestLoadWebhook(t *testing.T) {
	secret := strings.Repeat("s_-9", 8)
	const address = "https://pager.example/x/telegram/webhook"
	for name, tt := range map[string]struct {
		address, secret string
		names           []string // of the variables in the error
	}{
		"long polling":     {"", "", nil},
		"complete":         {address, secret, nil},
		"no secret":        {address, "", []string{WebhookSecret}},
		"a short secret":   {address, secret[1:], []string{WebhookSecret}},
		"a strange secret": {address, secret + "!", []string{WebhookSecret}},
		"no address":       {"", secret, []string{WebhookURL}},
		"no TLS":           {"http://pager.example/telegram/webhook", secret, []string{WebhookURL}},
		"another path":     {"https://pager.example/", secret, []string{WebhookURL}},
	} {
		c, err := Load(from(map[string]string{DatabaseURL: "postgres://x", MasterKey: strings.Repeat("ab", 32), WebhookURL: tt.address, WebhookSecret: tt.secret}), []app.Role{app.API})
		if (err != nil) != (tt.names != nil) || c.WebhookURL != tt.address || c.WebhookSecret != tt.secret {
			t.Errorf("%s: %+v, %v", name, c, err)
		}
		for _, variable := range tt.names {
			if !strings.Contains(err.Error(), variable) || tt.secret != "" && strings.Contains(err.Error(), tt.secret) {
				t.Errorf("%s: %v", name, err)
			}
		}
	}
}

func TestLoadSlack(t *testing.T) {
	const bot, app1, secret = "xoxb-secret", "xapp-secret", "signing-secret"
	for name, tt := range map[string]struct {
		values map[string]string
		roles  []app.Role
		names  []string // of the variables in the error
	}{
		"Socket Mode":           {map[string]string{SlackBotToken: bot, SlackAppToken: app1, SlackChannelID: "C0123ABCD"}, app.AllRoles(), nil},
		"HTTP":                  {map[string]string{SlackBotToken: bot, SlackSecret: secret, SlackChannelID: "C0123ABCD"}, app.AllRoles(), nil},
		"Slack beside Telegram": {map[string]string{SlackBotToken: bot, SlackAppToken: app1, TelegramBotToken: "1:x", TelegramChatID: "42"}, app.AllRoles(), nil},
		"only sending":          {map[string]string{SlackBotToken: bot}, []app.Role{app.Notifier}, nil},
		"both ways":             {map[string]string{SlackBotToken: bot, SlackAppToken: app1, SlackSecret: secret}, []app.Role{app.API}, []string{SlackAppToken, SlackSecret}},
		"no way to hear":        {map[string]string{SlackBotToken: bot}, []app.Role{app.API}, []string{SlackAppToken, SlackSecret}},
		"no bot token":          {map[string]string{SlackAppToken: app1}, []app.Role{app.API}, []string{SlackBotToken}},
		"the wrong tokens":      {map[string]string{SlackBotToken: app1, SlackAppToken: bot}, []app.Role{app.API}, []string{SlackBotToken, SlackAppToken}},
		"the name of a channel": {map[string]string{SlackBotToken: bot, SlackAppToken: app1, SlackChannelID: "#secret"}, []app.Role{app.API}, []string{SlackChannelID}},
		"a strange address":     {map[string]string{SlackAPI: "slack.example"}, []app.Role{app.API}, []string{SlackAPI}},
	} {
		tt.values[DatabaseURL], tt.values[MasterKey], tt.values[IngestToken] = "postgres://x", strings.Repeat("ab", 32), strings.Repeat("t", 32)
		c, err := Load(from(tt.values), tt.roles)
		if (err != nil) != (tt.names != nil) || c.SlackBotToken != tt.values[SlackBotToken] {
			t.Errorf("%s: %+v, %v", name, c, err)
		}
		for _, variable := range tt.names {
			if !strings.Contains(err.Error(), variable) || strings.Contains(err.Error(), "-secret") {
				t.Errorf("%s: %v", name, err)
			}
		}
	}
}

func TestLoadSMTP(t *testing.T) {
	file := filepath.Join(t.TempDir(), "password")
	if err := os.WriteFile(file, []byte("from-a-file\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	load := func(values map[string]string) (email.Settings, error) {
		values[DatabaseURL], values[MasterKey] = "postgres://x", strings.Repeat("ab", 32)
		c, err := Load(from(values), []app.Role{app.API})
		return c.SMTP, err
	}
	if s, err := load(map[string]string{SMTPUsername: "left over"}); err != nil || s != (email.Settings{}) {
		t.Errorf("without a server: %+v, %v", s, err)
	}
	s, err := load(map[string]string{SMTPAddress: "mail.example:587", SMTPFrom: "pager@example.org", SMTPUsername: "u", SMTPPasswordFile: file})
	if want := (email.Settings{Address: "mail.example:587", Security: email.StartTLS, Username: "u", Password: "from-a-file", From: "pager@example.org", Installation: "example.org"}); err != nil || s != want {
		t.Errorf("settings %+v, %v", s, err)
	}
	s, err = load(map[string]string{SMTPAddress: "[::1]:1025", SMTPFrom: "a@b.example", SMTPSecurity: "none", InstallationName: "Pager"})
	if err != nil || s.Security != email.None || s.Installation != "Pager" {
		t.Errorf("settings %+v, %v", s, err)
	}

	for name, tt := range map[string]map[string]string{
		"no port":                 {SMTPAddress: "mail.example"},
		"no sender":               {SMTPFrom: ""},
		"a sender with a name":    {SMTPFrom: "Pager <a@b.example>"},
		"an unknown security":     {SMTPSecurity: "ssl"},
		"a user without password": {SMTPPassword: ""},
		"a password without user": {SMTPUsername: ""},
		"two passwords":           {SMTPPasswordFile: file},
		"a password without TLS":  {SMTPSecurity: "none"},
		"a file that is missing":  {SMTPPassword: "", SMTPPasswordFile: file + "x"},
	} {
		values := map[string]string{SMTPAddress: "mail.example:587", SMTPFrom: "a@b.example", SMTPUsername: "u", SMTPPassword: "short-secret"}
		for variable, value := range tt {
			values[variable] = value
		}
		if _, err := load(values); err == nil || !strings.Contains(err.Error(), "EXCUBITOR_SMTP_") || strings.Contains(err.Error(), "short-secret") {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestHelpNamesEveryVariable(t *testing.T) {
	for _, name := range []string{DatabaseURL, AutoMigrate, MasterKey, OtherMasterKeys, ListenAddress, APIAddress, IngestToken, TelegramBotToken, TelegramChatID, TelegramAPI, InternalAddress, LogLevel, LogFormat, DatabasePollOnly, IngestMaxBody, IngestRate, IngestDailyBytes, TrustedProxies, IngestSourceType, EventRetention, SMTPAddress, SMTPSecurity, SMTPUsername, SMTPPassword, SMTPPasswordFile, SMTPFrom, InstallationName, WebhookURL, WebhookSecret, OutboundPrivate} {
		if !strings.Contains(Help, name) {
			t.Errorf("the help text lacks %s", name)
		}
	}
}

func TestLoadDailyBytes(t *testing.T) {
	for text, want := range map[string]int64{"0": 0, "4194304": 4 << 20, "4194303": -1, "-1": -1, "1GB": -1} {
		c, err := Load(from(map[string]string{DatabaseURL: "postgres://x", MasterKey: strings.Repeat("5a", 32), IngestDailyBytes: text}), nil)
		if want < 0 && (err == nil || !strings.Contains(err.Error(), IngestDailyBytes)) || want >= 0 && (err != nil || c.IngestDailyBytes != want) {
			t.Errorf("%s=%s: %d, %v", IngestDailyBytes, text, c.IngestDailyBytes, err)
		}
	}
}
