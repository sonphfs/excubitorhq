// SPDX-License-Identifier: Apache-2.0

package telegram

import (
	"context"
	"strings"

	"github.com/sonphfs/excubitorhq/internal/notify"
)

// maxPressAnswer is below the 200 characters that Telegram allows.
const maxPressAnswer = 180

func keyboard(buttons [][]notify.Button) map[string]any {
	rows := make([][]map[string]string, len(buttons))
	for i, row := range buttons {
		for _, b := range row {
			rows[i] = append(rows[i], map[string]string{"text": b.Label, "callback_data": b.Data})
		}
	}
	return map[string]any{"inline_keyboard": rows}
}

// Answer tells the person who pressed a button what happened. Without an
// answer the button seems to hang. An alert stays until they close it, and
// an empty text shows nothing.
func (c *Channel) Answer(ctx context.Context, pressID, text string, alert bool) error {
	if r := []rune(text); len(r) > maxPressAnswer {
		text = string(r[:maxPressAnswer-1]) + "…"
	}
	var done bool
	return c.call(ctx, c.client, "answerCallbackQuery", map[string]any{"callback_query_id": pressID, "text": text, "show_alert": alert}, &done)
}

// SetButtons replaces the buttons of a message. None takes them away.
func (c *Channel) SetButtons(ctx context.Context, chatID, messageID int64, buttons [][]notify.Button) error {
	return unchanged(c.call(ctx, c.client, "editMessageReplyMarkup", map[string]any{
		"chat_id": chatID, "message_id": messageID, "reply_markup": keyboard(buttons),
	}, new(any)))
}

// unchanged drops the error of an edit that finds the message as it should
// be.
func unchanged(err error) error {
	if err != nil && strings.Contains(err.Error(), "message is not modified") {
		return nil
	}
	return err
}
