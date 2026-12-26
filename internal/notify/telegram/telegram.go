// SPDX-License-Identifier: Apache-2.0

// Package telegram sends and receives messages through the Telegram Bot API.
package telegram

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf16"

	"github.com/sonphfs/excubitorhq/internal/notify"
)

// DefaultAPI is the address of the real Bot API.
const DefaultAPI = "https://api.telegram.org"

// requestTimeout bounds one call. It must stay well under the lease of a
// notification, or a second process sends the message too.
const requestTimeout = 10 * time.Second

// Limit keeps one process below the 30 messages a second that the Bot API
// allows a bot. The limit for one chat comes with a queue for each chat
// (EXC-212); until then the answer 429 says how long to wait.
var Limit = notify.Limit{Every: 40 * time.Millisecond}

// maxAnswer is above the size of the updates that one call can return.
const maxAnswer = 8 << 20

// maxText is the limit of docs/specs/messages.md, below the 4096 characters
// that the platform allows. Telegram counts UTF-16 code units.
const maxText = 3500

// Channel sends as one bot, and receives what people send to it.
type Channel struct {
	api    string
	token  string
	client *http.Client
	poller *http.Client // for Updates, which wait

	mu       sync.Mutex
	username string // empty until it is known
}

// New returns a channel for the bot with this token.
func New(api, token string) *Channel {
	client := func(timeout time.Duration) *http.Client {
		return &http.Client{
			Timeout: timeout,
			// The URL holds the token, so it is never sent anywhere else.
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		}
	}
	return &Channel{api: strings.TrimRight(api, "/"), token: token, client: client(requestTimeout), poller: client(MaxPoll)}
}

// Send implements notify.Channel. The text is sent as it is, without markup,
// so nothing in an alert can change the look of a message.
func (c *Channel) Send(ctx context.Context, m notify.Message) (string, error) {
	var sent struct {
		MessageID int64 `json:"message_id"`
	}
	parameters := map[string]any{
		"chat_id":              m.Recipient,
		"text":                 shorten(m.Text),
		"link_preview_options": map[string]bool{"is_disabled": true},
	}
	if len(m.Buttons) > 0 {
		parameters["reply_markup"] = keyboard(m.Buttons)
	}
	if m.Replaces != "" {
		id, err := strconv.ParseInt(m.Replaces, 10, 64)
		if err != nil {
			return "", &notify.SendError{Reason: "telegram: the identifier of the message is malformed", Permanent: true}
		}
		parameters["message_id"] = id
		return m.Replaces, unchanged(c.call(ctx, c.client, "editMessageText", parameters, new(any)))
	}
	err := c.call(ctx, c.client, "sendMessage", parameters, &sent)
	if err != nil {
		return "", err
	}
	return strconv.FormatInt(sent.MessageID, 10), nil
}

// call runs a method of the Bot API and reads its result. Every error is a
// SendError without the token.
func (c *Channel) call(ctx context.Context, client *http.Client, method string, parameters, result any) error {
	body, err := json.Marshal(parameters)
	if err != nil {
		return &notify.SendError{Reason: "telegram: " + err.Error(), Permanent: true}
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, c.api+"/bot"+c.token+"/"+method, bytes.NewReader(body))
	if err != nil {
		return &notify.SendError{Reason: "telegram: the API address or the token is malformed"}
	}
	request.Header.Set("Content-Type", "application/json")

	response, err := client.Do(request)
	if err != nil {
		return &notify.SendError{Reason: "telegram: " + withoutURL(err)}
	}
	defer response.Body.Close()
	content, err := io.ReadAll(io.LimitReader(response.Body, maxAnswer))
	if err != nil {
		return &notify.SendError{Reason: "telegram: read the answer: " + withoutURL(err)}
	}
	var a struct {
		OK          bool            `json:"ok"`
		Result      json.RawMessage `json:"result"`
		Description string          `json:"description"`
		Parameters  struct {
			RetryAfter int `json:"retry_after"`
		} `json:"parameters"`
	}
	if json.Unmarshal(content, &a) != nil || a.OK && (response.StatusCode != http.StatusOK || json.Unmarshal(a.Result, result) != nil) {
		return &notify.SendError{Reason: fmt.Sprintf("telegram: unexpected answer with status %d", response.StatusCode)}
	}
	if !a.OK {
		return &notify.SendError{
			Reason: fmt.Sprintf("telegram: status %d: %s", response.StatusCode, a.Description),
			// 400: no such chat, or a text it refuses. 403: the bot was
			// blocked or removed. 401 and 404 mean a wrong token, which an
			// operator can correct while the message waits.
			Permanent:  response.StatusCode == http.StatusBadRequest || response.StatusCode == http.StatusForbidden,
			RetryAfter: time.Duration(a.Parameters.RetryAfter) * time.Second,
		}
	}
	return nil
}

// withoutURL drops the URL that net/http puts into its errors, because it
// holds the token.
func withoutURL(err error) string {
	if e, ok := errors.AsType[*url.Error](err); ok {
		return e.Err.Error()
	}
	return err.Error()
}

// shorten cuts a long text; a refused message would be a lost page.
func shorten(text string) string {
	units, end := 0, 0 // end: where the text is cut to leave room for "…"
	for i, r := range text {
		if units <= maxText-1 {
			end = i
		}
		units += utf16.RuneLen(r)
	}
	if units <= maxText {
		return text
	}
	return text[:end] + "…"
}
