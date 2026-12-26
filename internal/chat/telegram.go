// SPDX-License-Identifier: Apache-2.0

package chat

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/sonphfs/excubitorhq/internal/notify"
	"github.com/sonphfs/excubitorhq/internal/notify/telegram"
	"github.com/sonphfs/excubitorhq/internal/store"
)

var onTelegram = platform{
	provider:   "telegram",
	name:       "Telegram",
	prefix:     "/",
	askForCode: "Send the one-time code from your Excubitor account to link this Telegram account.",
	notLinked:  "Your Telegram account is not linked to an Excubitor user. Open a private chat with this bot, press Start and send your one-time code.",
	linked:     "Pages for you will arrive in this chat.",
	unlinked:   "Unlinked. You will no longer be paged in this chat.",
	commands:   []string{doLink, doUnlink, doOverride},
	pause:      time.Second,
}

// Telegram is what the bot does in Telegram, as telegram.Channel does it.
type Telegram interface {
	notify.Channel
	Answer(ctx context.Context, pressID, text string, alert bool) error
	SetButtons(ctx context.Context, chatID, messageID int64, buttons [][]notify.Button) error
}

// ForTelegram returns what a Poller or a Webhook calls, for one update at a
// time.
func ForTelegram(b Bot, api Telegram) func(ctx context.Context, tx *store.Store, u telegram.Update) (after func(context.Context) error, err error) {
	b.platform = onTelegram
	return func(ctx context.Context, tx *store.Store, u telegram.Update) (after, error) {
		switch {
		case u.Press != nil:
			return b.press(ctx, tx, telegramPress(api, *u.Press))
		case u.Message != nil && u.Message.Private: // in a group everybody would see the code
			return b.read(ctx, tx, telegramMessage(api, *u.Message))
		default:
			return nil, nil
		}
	}
}

func telegramPress(api Telegram, p telegram.Press) press {
	all := press{
		account: strconv.FormatInt(p.From, 10), data: p.Data,
		answer: func(ctx context.Context, text string, alert bool) error { return api.Answer(ctx, p.ID, text, alert) },
	}
	if p.MessageID != 0 {
		all.setButtons = func(ctx context.Context, buttons [][]notify.Button) error {
			return api.SetButtons(ctx, p.ChatID, p.MessageID, buttons)
		}
	}
	return all
}

// telegramMessage takes a text that is no command for a code. A deep link
// sends "/start <code>".
func telegramMessage(api Telegram, m telegram.Message) said {
	text := strings.TrimSpace(m.Text)
	all := said{account: strconv.FormatInt(m.From, 10), username: m.Username, command: doLink, rest: text}
	if strings.HasPrefix(text, "/") {
		command, rest, _ := strings.Cut(text[1:], " ")
		all.command, all.rest = command, strings.TrimSpace(rest)
		if command == "start" {
			all.command = doLink
		}
	}
	all.reply = func(ctx context.Context, text string) error {
		_, err := api.Send(ctx, notify.Message{Recipient: all.account, Content: notify.Plain(text)})
		return err
	}
	return all
}
