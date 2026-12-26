// SPDX-License-Identifier: Apache-2.0

// Package config reads the settings of the server from environment
// variables. Secrets are never flags, which the process list would show.
package config

import (
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/mail"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/sonphfs/excubitorhq/internal/app"
	"github.com/sonphfs/excubitorhq/internal/chat"
	"github.com/sonphfs/excubitorhq/internal/expr"
	"github.com/sonphfs/excubitorhq/internal/notify/email"
	"github.com/sonphfs/excubitorhq/internal/notify/slack"
	"github.com/sonphfs/excubitorhq/internal/notify/telegram"
	"github.com/sonphfs/excubitorhq/internal/platform/clientip"
	"github.com/sonphfs/excubitorhq/internal/platform/outbound"
	"github.com/sonphfs/excubitorhq/internal/platform/secret"
)

// The environment variables.
const (
	DatabaseURL      = "EXCUBITOR_DATABASE_URL"
	DatabasePollOnly = "EXCUBITOR_DATABASE_POLL_ONLY"
	AutoMigrate      = "EXCUBITOR_AUTO_MIGRATE"
	MasterKey        = "EXCUBITOR_MASTER_KEY"
	OtherMasterKeys  = "EXCUBITOR_OTHER_MASTER_KEYS"
	ListenAddress    = "EXCUBITOR_LISTEN_ADDRESS"
	APIAddress       = "EXCUBITOR_API_ADDRESS"
	IngestToken      = "EXCUBITOR_INGEST_TOKEN" //nolint:gosec // the name of the variable, not a token
	IngestSourceType = "EXCUBITOR_INGEST_SOURCE_TYPE"
	IngestMaxBody    = "EXCUBITOR_INGEST_MAX_BODY_BYTES"
	IngestRate       = "EXCUBITOR_INGEST_RATE_PER_SECOND"
	IngestDailyBytes = "EXCUBITOR_INGEST_DAILY_BYTES"
	TrustedProxies   = "EXCUBITOR_TRUSTED_PROXIES"
	EventRetention   = "EXCUBITOR_EVENT_RETENTION_DAYS"
	TelegramBotToken = "EXCUBITOR_TELEGRAM_BOT_TOKEN" //nolint:gosec // the name of the variable, not a token
	TelegramChatID   = "EXCUBITOR_TELEGRAM_CHAT_ID"
	TelegramAPI      = "EXCUBITOR_TELEGRAM_API_URL"
	BreakGlassChatID = "EXCUBITOR_BREAK_GLASS_CHAT_ID"
	BreakGlassToken  = "EXCUBITOR_BREAK_GLASS_BOT_TOKEN" //nolint:gosec // a name, not a token
	SlackBotToken    = "EXCUBITOR_SLACK_BOT_TOKEN"       //nolint:gosec // the name of the variable, not a token
	SlackAppToken    = "EXCUBITOR_SLACK_APP_TOKEN"       //nolint:gosec // the name of the variable, not a token
	SlackSecret      = "EXCUBITOR_SLACK_SIGNING_SECRET"  //nolint:gosec // the name of the variable, not a secret
	SlackChannelID   = "EXCUBITOR_SLACK_CHANNEL_ID"
	SlackAPI         = "EXCUBITOR_SLACK_API_URL"
	OutboundPrivate  = "EXCUBITOR_OUTBOUND_PRIVATE_NETWORKS"
	WebhookURL       = "EXCUBITOR_TELEGRAM_WEBHOOK_URL"
	WebhookSecret    = "EXCUBITOR_TELEGRAM_WEBHOOK_SECRET" //nolint:gosec // the name of the variable, not a secret
	SMTPAddress      = "EXCUBITOR_SMTP_ADDRESS"
	SMTPSecurity     = "EXCUBITOR_SMTP_SECURITY"
	SMTPUsername     = "EXCUBITOR_SMTP_USERNAME"
	SMTPPassword     = "EXCUBITOR_SMTP_PASSWORD"      //nolint:gosec // the name of the variable, not a password
	SMTPPasswordFile = "EXCUBITOR_SMTP_PASSWORD_FILE" //nolint:gosec // the name of the variable, not a password
	SMTPFrom         = "EXCUBITOR_SMTP_FROM"
	InstallationName = "EXCUBITOR_INSTALLATION_NAME"
	InternalAddress  = "EXCUBITOR_INTERNAL_ADDRESS"
	LogLevel         = "EXCUBITOR_LOG_LEVEL"
	LogFormat        = "EXCUBITOR_LOG_FORMAT"
)

// Help lists the variables for the usage text of a command.
var Help = "  " + DatabaseURL + "\n    \tPostgreSQL, for example postgres://user:password@localhost:5432/excubitor\n" +
	"  " + DatabasePollOnly + "\n    \ttrue if the database is behind PgBouncer in transaction mode (default \"false\")\n" +
	"  " + AutoMigrate + "\n    \ttrue to upgrade the schema at start, if this is the only process (default\n    \t\"false\"). Otherwise run \"excubitor migrate\"\n" +
	"  " + MasterKey + "\n    \tkey that encrypts the secrets in the database, 64 hexadecimal digits.\n    \t\"excubitor keys new\" makes one. Keep a copy: nothing else can read them\n" +
	"  " + OtherMasterKeys + "\n    \tfurther keys that can only decrypt, separated by commas, while you change the key\n" +
	"  " + IngestToken + "\n    \ttoken that alert sources send, at least 32 characters (role ingest)\n" +
	"  " + IngestSourceType + "\n    \tpreset that reads the alerts sent with this token: " + strings.Join(expr.Presets(), ", ") + "\n    \t(default \"generic\")\n" +
	"  " + IngestMaxBody + "\n    \tlargest payload of an alert source, from 1024 to 16777216 (default \"1048576\", 1 MiB)\n" +
	"  " + IngestRate + "\n    \trequests that each integration may send, from 1 to 100000 (default \"100\")\n" +
	"  " + IngestDailyBytes + "\n    \tbytes in the database that the alerts of each integration may use on a UTC\n    \tday, 0 for no limit\n    \t(default \"1073741824\", 1 GiB)\n" +
	"  " + TrustedProxies + "\n    \tnetworks and addresses of proxies whose X-Forwarded-For is true, separated by\n    \tcommas (roles ingest and api)\n" +
	"  " + EventRetention + "\n    \tdays to keep received payloads, from 1 to 3650 (default \"90\", role engine).\n    \tOlder ones are deleted for good\n" +
	"  " + TelegramBotToken + "\n    \ttoken of the Telegram bot (role notifier). The role api needs it to let\n    \tpeople link their accounts\n" +
	"  " + TelegramChatID + "\n    \tTelegram chat for alerts without an escalation policy (role engine)\n" +
	"  " + WebhookURL + "\n    \tpublic https address of " + chat.WebhookPath + " on the REST API (role api). With it Telegram\n    \tdelivers what people send to the bot. Without it the server asks Telegram (default)\n" +
	"  " + WebhookSecret + "\n    \tsecret that Telegram sends with each delivery, 32 to 256 letters, digits, _ and -.\n    \tThe webhook needs it\n" +
	"  " + SlackBotToken + "\n    \ttoken of the Slack app, xoxb-... (roles notifier and api)\n" +
	"  " + SlackAppToken + "\n    \ttoken for Socket Mode, xapp-... (role api). With it the server gets what people do\n    \tin Slack without a public address\n" +
	"  " + SlackSecret + "\n    \tsigning secret of the Slack app (role api), in place of the token for Socket Mode.\n    \tSlack then sends requests to " + chat.SlackPath + " on the REST API\n" +
	"  " + SlackChannelID + "\n    \tSlack channel for alerts without an escalation policy (role engine), if there is\n    \tno Telegram chat for them\n" +
	"  " + SMTPAddress + "\n    \tmail server, for example smtp.example.com:587 (roles engine and notifier).\n    \tWithout it nobody gets a copy of a page by email\n" +
	"  " + SMTPSecurity + "\n    \tstarttls, tls, or none for a server on the same machine (default \"starttls\")\n" +
	"  " + SMTPUsername + "\n    \tto sign in at the mail server; empty if it asks for nothing\n" +
	"  " + SMTPPassword + ", " + SMTPPasswordFile + "\n    \tthe password, or a file that holds it\n" +
	"  " + SMTPFrom + "\n    \taddress of the sender of an email\n" +
	"  " + InstallationName + "\n    \tname of this server in an email (default: the domain of the sender)\n" +
	"  " + ListenAddress + "\n    \taddress of the server for alert sources (default \":8080\")\n" +
	"  " + APIAddress + "\n    \taddress of the REST API (role api, default \"127.0.0.1:8082\").\n    \tPut a proxy with TLS in front of it: a browser sends the session over HTTPS only\n" +
	"  " + InternalAddress + "\n    \taddress of /healthz, /readyz and /metrics (default \"127.0.0.1:9464\").\n    \tIt has no password: keep it on a private network\n" +
	"  " + TelegramAPI + "\n    \taddress of the Bot API (default \"" + telegram.DefaultAPI + "\")\n" +
	"  " + BreakGlassChatID + "\n    \tTelegram chat that hears of it when paging is down because PostgreSQL cannot be\n    \tused. Without it only the log does\n" +
	"  " + BreakGlassToken + "\n    \ttoken of another bot for that chat (default: the bot of the server)\n" +
	"  " + SlackAPI + "\n    \taddress of the Slack API (default \"" + slack.DefaultAPI + "\")\n" +
	"  " + OutboundPrivate + "\n    \tprivate networks that the server may send requests to, separated by commas,\n    \tfor example 10.1.0.0/16,192.168.7.9 (default: none)\n" +
	"  " + LogLevel + "\n    \tdebug, info, warn or error (default \"info\")\n" +
	"  " + LogFormat + "\n    \tjson or text (default \"json\")\n"

// DefaultInternalAddress is where the internal listener is when
// InternalAddress is not set.
const DefaultInternalAddress = "127.0.0.1:9464"

const (
	minTokenLength = 32
	minBody        = 1 << 10
	defaultBody    = 1 << 20
	maxBody        = 16 << 20

	defaultRate = 100 // a second
	maxRate     = 100_000

	defaultDailyBytes = 1 << 30

	defaultRetention = 90 // days
	maxRetention     = 3650
)

// Config holds the settings of one process.
type Config struct {
	DatabaseURL      string
	DatabasePollOnly bool
	AutoMigrate      bool
	MasterKeys       secret.Keys
	ListenAddress    string
	APIAddress       string
	IngestToken      string
	IngestSourceType string
	IngestMaxBody    int64
	IngestRate       int   // requests a second for each integration
	IngestDailyBytes int64 // for each integration; 0 for no limit
	TrustedProxies   clientip.Proxies
	EventRetention   int // days
	TelegramBotToken string
	TelegramChatID   string
	TelegramAPI      string
	BreakGlassChatID string // empty without a break-glass channel
	BreakGlassToken  string // set if the chat is
	WebhookURL       string // empty for long polling
	WebhookSecret    string
	SlackBotToken    string // empty without Slack
	SlackAppToken    string // empty for HTTP mode
	SlackSecret      string // empty for Socket Mode
	SlackChannelID   string
	SlackAPI         string
	Outbound         outbound.Policy
	SMTP             email.Settings // without an address there is no email
	InternalAddress  string
	LogLevel         slog.Level
	LogText          bool
}

// Load reads and checks what the chosen roles need. The error names every
// problem at once and never shows a value.
func Load(getenv func(string) string, roles []app.Role) (Config, error) {
	c := Config{
		DatabaseURL:      getenv(DatabaseURL),
		ListenAddress:    getenv(ListenAddress),
		APIAddress:       getenv(APIAddress),
		IngestToken:      getenv(IngestToken),
		IngestSourceType: getenv(IngestSourceType),
		IngestMaxBody:    defaultBody,
		IngestRate:       defaultRate,
		IngestDailyBytes: defaultDailyBytes,
		EventRetention:   defaultRetention,
		TelegramBotToken: getenv(TelegramBotToken),
		TelegramChatID:   getenv(TelegramChatID),
		BreakGlassChatID: getenv(BreakGlassChatID),
		BreakGlassToken:  getenv(BreakGlassToken),
		TelegramAPI:      getenv(TelegramAPI),
		WebhookURL:       getenv(WebhookURL),
		WebhookSecret:    getenv(WebhookSecret),
		SlackBotToken:    getenv(SlackBotToken),
		SlackAppToken:    getenv(SlackAppToken),
		SlackSecret:      getenv(SlackSecret),
		SlackChannelID:   getenv(SlackChannelID),
		SlackAPI:         getenv(SlackAPI),
		InternalAddress:  getenv(InternalAddress),
	}
	if c.ListenAddress == "" {
		c.ListenAddress = ":8080"
	}
	if c.APIAddress == "" {
		c.APIAddress = "127.0.0.1:8082"
	}
	if c.InternalAddress == "" {
		c.InternalAddress = DefaultInternalAddress
	}
	if c.TelegramAPI == "" {
		c.TelegramAPI = telegram.DefaultAPI
	}
	if c.SlackAPI == "" {
		c.SlackAPI = slack.DefaultAPI
	}

	var problems []error
	var err error
	if getenv(MasterKey) == "" {
		problems = append(problems, fmt.Errorf("%s is not set. \"excubitor keys new\" makes a key for a new installation; an existing one needs the key it had", MasterKey))
	} else if c.MasterKeys, err = secret.ParseKeys(getenv(MasterKey), getenv(OtherMasterKeys)); err != nil {
		problems = append(problems, fmt.Errorf("%s or %s is wrong: %w", MasterKey, OtherMasterKeys, err))
	}
	require := func(value, name string, role app.Role) {
		if value == "" && slices.Contains(roles, role) {
			problems = append(problems, fmt.Errorf("the role %s needs %s", role, name))
		}
	}
	if c.DatabaseURL == "" {
		problems = append(problems, fmt.Errorf("%s is not set", DatabaseURL))
	}
	require(c.IngestToken, IngestToken, app.Ingest)
	require(c.TelegramChatID+c.SlackChannelID, TelegramChatID+" or "+SlackChannelID, app.Engine)
	require(c.TelegramBotToken+c.SlackBotToken, TelegramBotToken+" or "+SlackBotToken, app.Notifier)
	if c.IngestToken != "" && len(c.IngestToken) < minTokenLength {
		problems = append(problems, fmt.Errorf("%s must have at least %d characters", IngestToken, minTokenLength))
	}
	if c.IngestSourceType == "" {
		c.IngestSourceType = "generic"
	}
	if _, found := expr.Preset(c.IngestSourceType); !found {
		problems = append(problems, fmt.Errorf("%s must be one of: %s", IngestSourceType, strings.Join(expr.Presets(), ", ")))
	}
	if text := getenv(IngestMaxBody); text != "" {
		var err error
		if c.IngestMaxBody, err = strconv.ParseInt(text, 10, 64); err != nil || c.IngestMaxBody < minBody || c.IngestMaxBody > maxBody {
			problems = append(problems, fmt.Errorf("%s must be a number from %d to %d", IngestMaxBody, minBody, maxBody))
		}
	}
	if text := getenv(IngestRate); text != "" {
		var err error
		if c.IngestRate, err = strconv.Atoi(text); err != nil || c.IngestRate < 1 || c.IngestRate > maxRate {
			problems = append(problems, fmt.Errorf("%s must be a number from 1 to %d", IngestRate, maxRate))
		}
	}
	if text := getenv(IngestDailyBytes); text != "" {
		var err error
		// With less, a few large alerts would be all of a day.
		if c.IngestDailyBytes, err = strconv.ParseInt(text, 10, 64); err != nil || c.IngestDailyBytes != 0 && c.IngestDailyBytes < 4*c.IngestMaxBody {
			problems = append(problems, fmt.Errorf("%s must be 0 or at least 4 times %s", IngestDailyBytes, IngestMaxBody))
		}
	}
	if c.TrustedProxies, err = clientip.Parse(getenv(TrustedProxies)); err != nil {
		problems = append(problems, fmt.Errorf("%s: %w", TrustedProxies, err))
	}
	if text := getenv(EventRetention); text != "" {
		var err error
		if c.EventRetention, err = strconv.Atoi(text); err != nil || c.EventRetention < 1 || c.EventRetention > maxRetention {
			problems = append(problems, fmt.Errorf("%s must be a number from 1 to %d", EventRetention, maxRetention))
		}
	}
	for name, address := range map[string]string{TelegramAPI: c.TelegramAPI, SlackAPI: c.SlackAPI} {
		if u, err := url.Parse(address); err != nil || u.Host == "" || u.Scheme != "https" && u.Scheme != "http" {
			problems = append(problems, fmt.Errorf("%s is not an http or https URL", name))
		}
	}
	if c.BreakGlassToken == "" {
		c.BreakGlassToken = c.TelegramBotToken
	}
	if c.BreakGlassChatID != "" && c.BreakGlassToken == "" {
		problems = append(problems, fmt.Errorf("%s needs %s or %s", BreakGlassChatID, BreakGlassToken, TelegramBotToken))
	}
	if c.BreakGlassChatID == "" && getenv(BreakGlassToken) != "" {
		problems = append(problems, fmt.Errorf("%s has no effect without %s", BreakGlassToken, BreakGlassChatID))
	}
	if c.Outbound.Private, err = outbound.ParsePrivate(getenv(OutboundPrivate)); err != nil {
		problems = append(problems, fmt.Errorf("%s: %w", OutboundPrivate, err))
	}
	problems = append(problems, checkWebhook(c)...)
	problems = append(problems, checkSlack(c, slices.Contains(roles, app.API))...)
	var wrong []error
	c.SMTP, wrong = loadSMTP(getenv)
	problems = append(problems, wrong...)
	if level := getenv(LogLevel); level != "" && c.LogLevel.UnmarshalText([]byte(level)) != nil {
		problems = append(problems, fmt.Errorf("%s must be debug, info, warn or error", LogLevel))
	}
	switch getenv(DatabasePollOnly) {
	case "", "false":
	case "true":
		c.DatabasePollOnly = true
	default:
		problems = append(problems, fmt.Errorf("%s must be true or false", DatabasePollOnly))
	}
	switch getenv(AutoMigrate) {
	case "", "false":
	case "true":
		c.AutoMigrate = true
		if len(roles) < len(app.AllRoles()) {
			problems = append(problems, fmt.Errorf("%s works only in a process with all roles", AutoMigrate))
		}
		if c.DatabasePollOnly {
			problems = append(problems, fmt.Errorf("%s does not work through PgBouncer", AutoMigrate))
		}
	default:
		problems = append(problems, fmt.Errorf("%s must be true or false", AutoMigrate))
	}
	switch getenv(LogFormat) {
	case "", "json":
	case "text":
		c.LogText = true
	default:
		problems = append(problems, fmt.Errorf("%s must be json or text", LogFormat))
	}
	return c, errors.Join(problems...)
}

// webhookSecret has what Telegram allows, and a length that nobody guesses.
var webhookSecret = regexp.MustCompile(`^[A-Za-z0-9_-]{32,256}$`)

// checkWebhook also refuses half of the settings: without the secret anybody
// could press the buttons of others, and without the address the server
// would go on asking Telegram.
func checkWebhook(c Config) (problems []error) {
	if c.WebhookURL == "" && c.WebhookSecret == "" {
		return nil
	}
	if !webhookSecret.MatchString(c.WebhookSecret) {
		problems = append(problems, fmt.Errorf("%s needs %s, with 32 to 256 letters, digits, _ and -", WebhookURL, WebhookSecret))
	}
	if u, err := url.Parse(c.WebhookURL); err != nil || u.Scheme != "https" || u.Host == "" || !strings.HasSuffix(u.Path, chat.WebhookPath) {
		problems = append(problems, fmt.Errorf("%s must be an https URL that ends in %s", WebhookURL, chat.WebhookPath))
	}
	return problems
}

var slackID = regexp.MustCompile(`^[CGDUW][A-Z0-9]{1,63}$`)

// checkSlack finds tokens in the wrong place, and an app that could not hear
// anybody.
func checkSlack(c Config, api bool) (problems []error) {
	wrong := func(format string, names ...any) { problems = append(problems, fmt.Errorf(format, names...)) }
	if c.SlackBotToken == "" {
		if c.SlackAppToken+c.SlackSecret+c.SlackChannelID != "" {
			wrong("%s, %s and %s need %s", SlackAppToken, SlackSecret, SlackChannelID, SlackBotToken)
		}
		return problems
	}
	if !strings.HasPrefix(c.SlackBotToken, "xoxb-") {
		wrong("%s must be a token that begins with xoxb-", SlackBotToken)
	}
	if c.SlackAppToken != "" && !strings.HasPrefix(c.SlackAppToken, "xapp-") {
		wrong("%s must be a token that begins with xapp-", SlackAppToken)
	}
	switch {
	case c.SlackAppToken != "" && c.SlackSecret != "":
		wrong("set either %s, for Socket Mode, or %s, for requests over HTTP", SlackAppToken, SlackSecret)
	case api && c.SlackAppToken == "" && c.SlackSecret == "":
		wrong("the role api needs %s or %s to hear what people do in Slack", SlackAppToken, SlackSecret)
	}
	if c.SlackChannelID != "" && !slackID.MatchString(c.SlackChannelID) {
		wrong("%s must be the ID of a channel, such as C0123ABCD, and not its name", SlackChannelID)
	}
	return problems
}

func loadSMTP(getenv func(string) string) (s email.Settings, problems []error) {
	s = email.Settings{
		Address: getenv(SMTPAddress), Security: email.Security(getenv(SMTPSecurity)), Username: getenv(SMTPUsername),
		Password: getenv(SMTPPassword), From: getenv(SMTPFrom), Installation: getenv(InstallationName),
	}
	if s.Address == "" {
		return email.Settings{}, nil
	}
	wrong := func(format string, names ...any) { problems = append(problems, fmt.Errorf(format, names...)) }
	if host, port, err := net.SplitHostPort(s.Address); err != nil || host == "" || port == "" {
		wrong("%s must be a host and a port, such as smtp.example.com:587", SMTPAddress)
	}
	if s.Security == "" {
		s.Security = email.StartTLS
	}
	if s.Security != email.StartTLS && s.Security != email.TLS && s.Security != email.None {
		wrong("%s must be starttls, tls or none", SMTPSecurity)
	}
	if path := getenv(SMTPPasswordFile); path != "" {
		content, err := os.ReadFile(path) //nolint:gosec // the operator names the file
		switch {
		case s.Password != "":
			wrong("set only one of %s and %s", SMTPPassword, SMTPPasswordFile)
		case err != nil:
			wrong("%s names a file that cannot be read", SMTPPasswordFile)
		}
		if s.Password == "" {
			s.Password = strings.TrimRight(string(content), "\r\n")
		}
	}
	if (s.Username == "") != (s.Password == "") {
		wrong("%s and a password belong together: set both or none", SMTPUsername)
	}
	if s.Username != "" && s.Security == email.None {
		wrong("%s: a password is never sent without TLS", SMTPSecurity)
	}
	if a, err := mail.ParseAddress(s.From); err != nil || a.Address != s.From {
		wrong("%s must be an email address, because %s is set", SMTPFrom, SMTPAddress)
	}
	if s.Installation == "" {
		s.Installation = s.From[strings.LastIndex(s.From, "@")+1:]
	}
	return s, problems
}
