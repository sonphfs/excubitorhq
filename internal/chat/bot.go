// SPDX-License-Identifier: Apache-2.0

package chat

import (
	"context"
	"errors"
	"log/slog"
	"regexp"
	"slices"
	"time"

	"github.com/sonphfs/excubitorhq/internal/clock"
	"github.com/sonphfs/excubitorhq/internal/notify"
	"github.com/sonphfs/excubitorhq/internal/store"
)

// The texts are those of docs/specs/messages.md.
const codeInvalid = "This code is not valid. Request a new one and try again."

// The username is stored only for people to read, so a strange one is left
// out.
var usernames = regexp.MustCompile(`^[A-Za-z0-9_]{1,64}$`)

// Bot answers what people write to the bot in private, which links chat
// accounts to users (backlog task EXC-214) and takes over on-call duty, and
// the buttons that they press below alerts (EXC-215). What it does is the same
// on every platform.
type Bot struct {
	OrganizationID string
	Clock          clock.Clock
	Logger         *slog.Logger
	Refused        func(reason string) // counts the presses that change nothing; may be nil

	platform  platform
	strangers time.Time // the last answer to one of them
}

// platform is a chat service, with the texts that depend on it.
type platform struct {
	provider   string // in the database
	name       string // for people
	prefix     string // of a command
	askForCode string
	notLinked  string // to somebody who presses a button
	linked     string // where pages arrive from now on
	unlinked   string
	commands   []string // that people can give there
	// pause keeps people who are not linked from using up the messages that
	// the bot may send. They get no answer more often than this, all of them
	// together. Zero if an answer costs nothing.
	pause time.Duration
}

// Platforms are the names of the chat services in the database.
func Platforms() []string { return []string{onTelegram.provider, onSlack.provider} }

// Actions returns what people can do on a platform (docs/specs/chatops.md).
func Actions(provider string) (all []string) {
	for _, p := range []platform{onTelegram, onSlack} {
		if p.provider == provider {
			all = slices.Clone(p.commands)
			for _, action := range store.Actions {
				all = append(all, string(action))
			}
		}
	}
	return all
}

// after tells people what has happened, once the changes are stored. It can
// be lost. Nil means that there is nothing to tell.
type after = func(context.Context) error

// The commands that people can give, on every platform.
const (
	doLink     = "link"
	doUnlink   = "unlink"
	doOverride = "override"
)

// said is what somebody has written to the bot where nobody else reads it.
type said struct {
	account  string // what identifies the person
	username string // for display only
	command  string // one of those above, or anything
	rest     string // of the text
	reply    func(ctx context.Context, text string) error
}

// press is somebody pressing a button.
type press struct {
	account string // what identifies the person
	data    string // of the button
	// answer tells only this person what has happened. An alert has to be
	// noticed.
	answer func(ctx context.Context, text string, alert bool) error
	// setButtons changes only the buttons below the message. Nil if it
	// cannot be changed any more.
	setButtons func(ctx context.Context, buttons [][]notify.Button) error
}

func (b *Bot) read(ctx context.Context, tx *store.Store, m said) (after, error) {
	now := b.Clock.Now()
	account := store.ChatAccount{Provider: b.platform.provider, ID: m.account}
	if usernames.MatchString(m.username) {
		account.Username = m.username
	}
	answer := func(text string) after {
		return func(ctx context.Context) error { return m.reply(ctx, text) }
	}
	stranger := func(text string) after {
		if b.platform.pause > 0 {
			if now.Sub(b.strangers) < b.platform.pause {
				return nil
			}
			b.strangers = now
		}
		return answer(text)
	}

	if !slices.Contains(b.platform.commands, m.command) {
		m.command = ""
	}
	user, err := tx.UserOfChatAccount(ctx, b.OrganizationID, account.Provider, account.ID)
	switch {
	case err == nil && m.command == doUnlink:
		if err := tx.UnlinkChatAccount(ctx, b.OrganizationID, account.Provider, account.ID, now); err != nil {
			return nil, err
		}
		return answer(b.platform.unlinked), nil
	case err == nil && m.command == doOverride:
		text, err := b.override(ctx, tx, m.rest, user, now)
		if err != nil {
			return nil, err
		}
		return answer(text), nil
	case err == nil && m.command != doLink:
		return answer("Write " + b.platform.prefix + doOverride + " with a schedule and a time to take over on-call duty, or " +
			b.platform.prefix + doUnlink + " to stop pages to this account."), nil
	case err == nil:
		return answer("This " + b.platform.name + " account is already linked to " + user.Name + "."), nil
	case !errors.Is(err, store.ErrNotFound):
		return nil, err
	}

	if m.command != doLink || m.rest == "" {
		return stranger(b.platform.askForCode), nil
	}
	user, err = tx.LinkChatAccount(ctx, b.OrganizationID, m.rest, account, now)
	if errors.Is(err, store.ErrNotFound) {
		return stranger(codeInvalid), nil
	}
	if err != nil {
		return nil, err
	}
	return answer("Linked to " + user.Name + ". " + b.platform.linked), nil
}
