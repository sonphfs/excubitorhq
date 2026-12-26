// SPDX-License-Identifier: Apache-2.0

// Package slack sends messages to Slack and receives what people do there.
// The page docs/specs/chatops.md specifies both.
package slack

import (
	"context"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode/utf16"

	"github.com/slack-go/slack"

	"github.com/sonphfs/excubitorhq/internal/notify"
	"github.com/sonphfs/excubitorhq/internal/platform/outbound"
)

// DefaultAPI is the address of the real Web API.
const DefaultAPI = "https://slack.com/api"

// requestTimeout bounds one call. It must stay well under the lease of a
// notification, or a second process sends the message too.
const requestTimeout = 10 * time.Second

// Limit is for all channels together. Slack only says "several hundred
// messages a minute" for a workspace. Above it, the answer 429 says how long
// to wait.
var Limit = notify.Limit{Every: 200 * time.Millisecond}

// Pace is the limit for one channel: one message a second, with short bursts.
func Pace(string) notify.Pace { return notify.Pace{Every: time.Second, Burst: 5} }

const (
	maxAnswer = 8 << 20 // bytes of an answer
	// maxText is the limit of docs/specs/chatops.md, in UTF-16 units. Slack
	// names no limit for a block of rich text.
	maxText = 3000
)

// Channel is one Slack app in one workspace.
type Channel struct {
	client *slack.Client
	policy outbound.Policy
}

// New returns a channel that signs in with the token of the bot. The app
// token is only for Listen and may be empty. The policy says whether the API
// may be at a private address.
func New(api, botToken, appToken string, policy outbound.Policy) *Channel {
	return &Channel{policy: policy, client: slack.New(botToken,
		slack.OptionAPIURL(strings.TrimRight(api, "/")+"/"),
		slack.OptionAppLevelToken(appToken),
		slack.OptionHTTPClient(bounded{outbound.New(policy, requestTimeout)}),
		slack.OptionLog(log.New(io.Discard, "", 0)),
	)}
}

// bounded keeps an answer from filling the memory: the library reads all.
type bounded struct{ client *http.Client }

func (b bounded) Do(r *http.Request) (*http.Response, error) {
	response, err := b.client.Do(r) //nolint:gosec // the client checks the address (EXC-330)
	if err == nil {
		response.Body = struct {
			io.Reader
			io.Closer
		}{io.LimitReader(response.Body, maxAnswer), response.Body}
	}
	return response, err
}

// Send implements notify.Channel. The recipient is the ID of a channel, or of
// a person, who gets a direct message. The identifier of a message is its
// channel and its time: a direct message has a channel of its own.
func (c *Channel) Send(ctx context.Context, m notify.Message) (string, error) {
	content := c.fit(m.Content)
	options := append(plain(escape(summary(content))), slack.MsgOptionBlocks(blocks(content, m.Buttons)...))
	if m.Replaces != "" {
		channel, at, found := strings.Cut(m.Replaces, "/")
		if !found {
			return "", &notify.SendError{Reason: "slack: the identifier of the message is malformed", Permanent: true}
		}
		_, _, _, err := c.client.UpdateMessageContext(ctx, channel, at, options...)
		return m.Replaces, failed(err)
	}
	channel, at, err := c.client.PostMessageContext(ctx, m.Recipient, options...)
	if err != nil {
		return "", failed(err)
	}
	return channel + "/" + at, nil
}

func (*Channel) fit(content notify.Content) notify.Content {
	return content.Fit(maxText, func(c notify.Content) int {
		units := 0
		for _, r := range c.Text() {
			units += utf16.RuneLen(r)
		}
		return units
	})
}

// plain is an escaped text in which Slack finds no mention, no link and no
// channel.
func plain(escaped string) []slack.MsgOption {
	return []slack.MsgOption{
		slack.MsgOptionText(escaped, false),
		slack.MsgOptionParse(false), slack.MsgOptionLinkNames(false),
		slack.MsgOptionDisableLinkUnfurl(), slack.MsgOptionDisableMediaUnfurl(),
	}
}

var escape = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace

// summary is what a phone shows in its notification, and what clients read
// that know no blocks.
func summary(c notify.Content) string {
	first := notify.Content{Head: c.Head, Title: c.Title}.Text()
	if first == "" {
		return c.Text()
	}
	return first
}

// blocks lays a message out as rich text. There a text is data: Slack makes a
// mention or a link only out of an element that says so.
func blocks(c notify.Content, buttons [][]notify.Button) []slack.Block {
	var elements []slack.RichTextSectionElement
	add := func(text string, style *slack.RichTextSectionTextStyle) {
		if text != "" { // Slack refuses an empty one
			elements = append(elements, slack.NewRichTextSectionTextElement(text, style))
		}
	}
	own := ""
	for _, span := range c.Spans() {
		switch span.Origin {
		case notify.Own, notify.Break:
			own += span.Text
			continue
		case notify.Head:
			add(own, nil)
			add(span.Text, &slack.RichTextSectionTextStyle{Bold: true})
		case notify.Foreign:
			add(own, nil)
			add(span.Text, &slack.RichTextSectionTextStyle{Code: true})
		}
		own = ""
	}
	add(own, nil)
	all := []slack.Block{slack.NewRichTextBlock("", slack.NewRichTextSection(elements...))}
	return append(all, actions(buttons)...)
}

func actions(buttons [][]notify.Button) (rows []slack.Block) {
	for _, row := range buttons {
		var all []slack.BlockElement
		for i, b := range row {
			// The label differs within a row, and an identifier has to.
			id := buttonPrefix + string(rune('0'+i))
			all = append(all, slack.NewButtonBlockElement(id, b.Data, slack.NewTextBlockObject(slack.PlainTextType, b.Label, false, false)))
		}
		rows = append(rows, slack.NewActionBlock("", all...))
	}
	return rows
}

// buttonPrefix begins the identifier of the buttons of this package.
const buttonPrefix = "excubitor_"

// hopeless are the errors that the same message would get again. A wrong
// token or a missing scope is not among them: an operator can correct it
// while the message waits.
var hopeless = []string{
	"channel_not_found", "is_archived", "not_in_channel", "user_not_found", "users_not_found", "user_disabled", "cannot_dm_bot", "messages_tab_disabled",
	"restricted_action", "restricted_action_read_only_channel", "restricted_action_thread_only_channel", "restricted_action_non_threadable_channel",
	"no_text", "msg_too_long", "msg_blocks_too_long", "invalid_blocks", "invalid_blocks_format", "invalid_arguments",
	"message_not_found", "cant_update_message", "edit_window_closed", "block_mismatch",
	"user_not_in_channel", // for an answer that only one person sees
}

// failed turns an error of the library into a SendError without a secret.
func failed(err error) error {
	if err == nil {
		return nil
	}
	if limited, ok := errors.AsType[*slack.RateLimitedError](err); ok {
		return &notify.SendError{Reason: "slack: status 429: too many requests", RetryAfter: limited.RetryAfter}
	}
	if refused, ok := errors.AsType[slack.SlackErrorResponse](err); ok {
		reason := "slack: " + refused.Err
		if refused.Needed != "" {
			reason += ", needs the scope " + refused.Needed
		}
		return &notify.SendError{Reason: reason, Permanent: slices.Contains(hopeless, refused.Err)}
	}
	if e, ok := errors.AsType[*url.Error](err); ok {
		err = e.Err // without the URL
	}
	timeout, ok := errors.AsType[net.Error](err)
	return &notify.SendError{Reason: "slack: " + err.Error(), Timeout: ok && timeout.Timeout()}
}
