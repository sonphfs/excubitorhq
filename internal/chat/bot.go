// SPDX-License-Identifier: Apache-2.0

package chat

import (
	"context"
	"errors"
	"log/slog"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/sonphfs/excubitorhq/internal/clock"
	"github.com/sonphfs/excubitorhq/internal/notify"
	"github.com/sonphfs/excubitorhq/internal/notify/telegram"
	"github.com/sonphfs/excubitorhq/internal/store"
)

// strangerPause keeps people who are not linked from using up the messages
// that the bot may send. They get no answer more often than this, all of
// them together.
const strangerPause = time.Second

// The texts are those of docs/specs/messages.md.
const (
	askForCode  = "Send the one-time code from your Excubitor account to link this Telegram account."
	codeInvalid = "This code is not valid. Request a new one and try again."
	unlinked    = "Unlinked. You will no longer be paged in this chat."
)

// The username is stored only for people to read, so a strange one is left
// out.
var usernames = regexp.MustCompile(`^[A-Za-z0-9_]{1,64}$`)

// Telegram is what the bot does in Telegram, as telegram.Channel does it.
type Telegram interface {
	notify.Channel
	Answer(ctx context.Context, pressID, text string, alert bool) error
	SetButtons(ctx context.Context, chatID, messageID int64, buttons [][]notify.Button) error
}

// Bot answers what people write to the bot in private, which links Telegram
// accounts to users (backlog task EXC-214), and the buttons that they press
// below alerts (EXC-215).
type Bot struct {
	OrganizationID string
	Clock          clock.Clock
	Logger         *slog.Logger
	Telegram       Telegram
	Refused        func(reason string) // counts the presses that change nothing; may be nil

	strangers time.Time // the last answer to one of them
}

// Handle is for Poller, which calls it for one update at a time.
func (b *Bot) Handle(ctx context.Context, tx *store.Store, u telegram.Update) (func(context.Context) error, error) {
	switch {
	case u.Press != nil:
		return b.press(ctx, tx, *u.Press)
	case u.Message != nil:
		return b.read(ctx, tx, *u.Message)
	default:
		return nil, nil
	}
}

func accountID(from int64) string { return strconv.FormatInt(from, 10) }

func (b *Bot) read(ctx context.Context, tx *store.Store, m telegram.Message) (func(context.Context) error, error) {
	if !m.Private {
		return nil, nil // everybody in the group would see the code
	}
	now := b.Clock.Now()
	account := store.ChatAccount{Provider: "telegram", ID: accountID(m.From)}
	if usernames.MatchString(m.Username) {
		account.Username = m.Username
	}
	answer := func(text string) func(context.Context) error {
		return func(ctx context.Context) error {
			_, err := b.Telegram.Send(ctx, notify.Message{Recipient: account.ID, Content: notify.Plain(text)})
			return err
		}
	}
	stranger := func(text string) func(context.Context) error {
		if now.Sub(b.strangers) < strangerPause {
			return nil
		}
		b.strangers = now
		return answer(text)
	}

	text := strings.TrimSpace(m.Text)
	user, err := tx.UserOfChatAccount(ctx, b.OrganizationID, account.Provider, account.ID)
	switch {
	case err == nil && text == "/unlink":
		if err := tx.UnlinkChatAccount(ctx, b.OrganizationID, account.Provider, account.ID, now); err != nil {
			return nil, err
		}
		return answer(unlinked), nil
	case err == nil:
		return answer("This Telegram account is already linked to " + user.Name + "."), nil
	case !errors.Is(err, store.ErrNotFound):
		return nil, err
	}

	// A deep link sends "/start <code>".
	code := strings.TrimSpace(strings.TrimPrefix(text, "/start"))
	if code == "" || strings.HasPrefix(code, "/") {
		return stranger(askForCode), nil
	}
	user, err = tx.LinkChatAccount(ctx, b.OrganizationID, code, account, now)
	if errors.Is(err, store.ErrNotFound) {
		return stranger(codeInvalid), nil
	}
	if err != nil {
		return nil, err
	}
	return answer("Linked to " + user.Name + ". Pages for you will arrive in this chat."), nil
}
