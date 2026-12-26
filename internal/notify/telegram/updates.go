// SPDX-License-Identifier: Apache-2.0

package telegram

import (
	"context"
	"encoding/json"
	"strings"
	"time"
)

const (
	pollWait   = 10 * time.Second // how long Telegram waits for an update
	maxUpdates = 20               // of one call

	// MaxPoll bounds one call of Updates.
	MaxPoll = pollWait + 5*time.Second
)

var allowedUpdates = []string{"message", "callback_query"}

// maxDeliveries is how many updates Telegram may deliver at the same time.
const maxDeliveries = 4

// Update is something that a person sent to the bot.
type Update struct {
	ID int64
	// Both are nil for an update that is of no interest here.
	Message *Message
	Press   *Press
}

// Press is a person pressing a button.
type Press struct {
	ID        string // for Answer
	From      int64  // what identifies the person
	Data      string // of the button
	ChatID    int64  // where the button is
	MessageID int64  // 0 if Telegram does not tell
}

// Message is a text from a person.
type Message struct {
	From     int64  // what identifies the person
	Username string // for display only: a person can change it, and another can take it
	Private  bool   // sent to the bot alone, and not in a group
	Text     string
}

// BotID returns the identifier of the bot that a token belongs to. It is
// not secret.
func BotID(token string) string {
	id, _, found := strings.Cut(token, ":")
	if !found {
		return ""
	}
	return id
}

// Username returns the name of the bot, without the @. It asks Telegram once.
func (c *Channel) Username(ctx context.Context) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.username == "" {
		var me struct {
			Username string `json:"username"`
		}
		if err := c.call(ctx, c.client, "getMe", struct{}{}, &me); err != nil {
			return "", err
		}
		c.username = me.Username
	}
	return c.username, nil
}

// Updates returns the updates from next on, oldest first, and waits a while
// if there are none. It confirms those before next: Telegram forgets them.
// Only one process at a time may call it for a bot.
func (c *Channel) Updates(ctx context.Context, next int64) ([]Update, error) {
	var raw []json.RawMessage
	err := c.call(ctx, c.poller, "getUpdates", map[string]any{
		"offset": next, "limit": maxUpdates, "timeout": int(pollWait.Seconds()), "allowed_updates": allowedUpdates,
	}, &raw)
	if err != nil {
		return nil, err
	}
	updates := make([]Update, len(raw))
	for i, text := range raw {
		if updates[i], err = ReadUpdate(text); err != nil {
			return nil, err
		}
	}
	return updates, nil
}

// SetWebhook asks Telegram to deliver updates to an address, with the secret
// in the header X-Telegram-Bot-Api-Secret-Token. From then on Updates fails.
func (c *Channel) SetWebhook(ctx context.Context, address, secret string) error {
	return c.call(ctx, c.client, "setWebhook", map[string]any{
		"url": address, "secret_token": secret, "allowed_updates": allowedUpdates, "max_connections": maxDeliveries,
	}, new(any))
}

// ReadUpdate fails only if it cannot tell the number of the update. One that
// is strange in another way must not stop those behind it.
func ReadUpdate(text []byte) (Update, error) {
	var number struct {
		ID int64 `json:"update_id"`
	}
	if err := json.Unmarshal(text, &number); err != nil {
		return Update{}, err
	}
	var u struct {
		Message *struct {
			From *struct {
				ID       int64  `json:"id"`
				IsBot    bool   `json:"is_bot"`
				Username string `json:"username"`
			} `json:"from"`
			Chat struct {
				Type string `json:"type"`
			} `json:"chat"`
			Text string `json:"text"`
		} `json:"message"`
		Press *struct {
			ID   string `json:"id"`
			From struct {
				ID int64 `json:"id"`
			} `json:"from"`
			Data    string `json:"data"`
			Message struct {
				ID   int64 `json:"message_id"`
				Chat struct {
					ID int64 `json:"id"`
				} `json:"chat"`
			} `json:"message"`
		} `json:"callback_query"`
	}
	update := Update{ID: number.ID}
	if json.Unmarshal(text, &u) != nil {
		return update, nil
	}
	if u.Press != nil {
		update.Press = &Press{ID: u.Press.ID, From: u.Press.From.ID, Data: u.Press.Data, ChatID: u.Press.Message.Chat.ID, MessageID: u.Press.Message.ID}
	}
	if u.Message != nil && u.Message.From != nil && !u.Message.From.IsBot {
		update.Message = &Message{From: u.Message.From.ID, Username: u.Message.From.Username, Private: u.Message.Chat.Type == "private", Text: u.Message.Text}
	}
	return update, nil
}
