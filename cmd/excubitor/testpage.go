// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"time"

	"github.com/sonphfs/excubitorhq/internal/app/config"
	"github.com/sonphfs/excubitorhq/internal/app/notifier"
	"github.com/sonphfs/excubitorhq/internal/auth"
	"github.com/sonphfs/excubitorhq/internal/clock"
	"github.com/sonphfs/excubitorhq/internal/notify"
	"github.com/sonphfs/excubitorhq/internal/notify/email"
	"github.com/sonphfs/excubitorhq/internal/notify/slack"
	"github.com/sonphfs/excubitorhq/internal/notify/telegram"
	"github.com/sonphfs/excubitorhq/internal/platform/db"
	"github.com/sonphfs/excubitorhq/internal/store"
)

const testPageUsage = `Usage:
  excubitor test-page -email <address> [-channel telegram|slack|email]

Sends one message to a person, to see whether pages arrive. It makes no alert.
Run it with the same environment as the server: it reads the settings of the
channel from there, and sends by itself. The table notification_attempt has
the result.

`

// runTestPage is requirement N11.
func runTestPage(ctx context.Context, args []string, getenv func(string) string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("excubitor test-page", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.Usage = func() {
		fmt.Fprint(stderr, testPageUsage)
		flags.PrintDefaults()
	}
	address := flags.String("email", "", "email `address` that the person signs in with")
	name := flags.String("channel", "telegram", "`channel` to send through: telegram, slack or email")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return exitOK
		}
		return exitUsage
	}
	wrong := func(format string, values ...any) int {
		fmt.Fprintf(stderr, "excubitor test-page: "+format+"\n", values...)
		return exitUsage
	}
	if flags.NArg() > 0 {
		return wrong("unexpected argument %q", flags.Arg(0))
	}
	login, err := auth.NormalizeEmail(*address)
	if err != nil {
		return wrong("-email %v", err)
	}
	c, err := loadConfig(getenv, nil)
	if err != nil {
		return wrong("%v", err)
	}
	var open func(clock.Clock) notify.Channel
	switch *name {
	case "telegram":
		if c.TelegramBotToken == "" {
			return wrong("the channel telegram is not configured: set %s", config.TelegramBotToken)
		}
		open = func(clock.Clock) notify.Channel { return telegram.New(c.TelegramAPI, c.TelegramBotToken, c.Outbound) }
	case "slack":
		if c.SlackBotToken == "" {
			return wrong("the channel slack is not configured: set %s", config.SlackBotToken)
		}
		open = func(clock.Clock) notify.Channel { return slack.New(c.SlackAPI, c.SlackBotToken, "", c.Outbound) }
	case "email":
		if c.SMTP.Address == "" {
			return wrong("the channel email is not configured: set %s", config.SMTPAddress)
		}
		open = func(dbClock clock.Clock) notify.Channel { return email.New(c.SMTP, dbClock) }
	default:
		return wrong("-channel must be telegram, slack or email")
	}

	person, count, err := sendTestPage(ctx, c.DatabaseURL, login, *name, open)
	if err != nil {
		fmt.Fprintf(stderr, "excubitor test-page: %v\n", err)
		return exitFailure
	}
	fmt.Fprintf(stdout, "Test page for %s sent through %s. Messages: %d.\n", person, *name, count)
	return exitOK
}

// sendTestPage sends to every address that a real message would go to.
func sendTestPage(ctx context.Context, url, login, name string, open func(clock.Clock) notify.Channel) (person string, count int, err error) {
	pool, err := db.Open(ctx, url, db.Options{Name: "test-page", MaxConns: 1, StatementTimeout: 10 * time.Second})
	if err != nil {
		return "", 0, err
	}
	defer pool.Close()
	dbClock, err := clock.New(ctx, db.TimeSource(pool))
	if err != nil {
		return "", 0, fmt.Errorf("read the time of the database: %w", err)
	}
	s, organization := store.New(pool), store.Default.OrganizationID
	user, err := s.UserByEmail(ctx, organization, login)
	if errors.Is(err, store.ErrNotFound) {
		return "", 0, fmt.Errorf("the user %s does not exist", login)
	}
	if err != nil {
		return "", 0, err
	}
	addresses, err := s.Addresses(ctx, organization, user.ID, name)
	if err != nil {
		return "", 0, err
	}
	switch {
	case len(addresses) > 0:
	case name == "telegram":
		return "", 0, fmt.Errorf("%s cannot be reached through the channel telegram: no Telegram account is linked", login)
	case name == "slack":
		return "", 0, fmt.Errorf("%s cannot be reached through the channel slack: no Slack account is linked", login)
	default:
		return "", 0, fmt.Errorf("%s cannot be reached through the channel %s: there is no verified address", login, name)
	}
	channel := open(dbClock)
	var failures []error
	for _, address := range addresses {
		failures = append(failures, notifier.SendTestPage(ctx, s, dbClock, organization, user, name, channel, address))
	}
	if err := errors.Join(failures...); err != nil {
		return "", 0, fmt.Errorf("the test page was not sent: %w", err)
	}
	return user.Name, len(addresses), nil
}
