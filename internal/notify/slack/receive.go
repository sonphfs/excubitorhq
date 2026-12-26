// SPDX-License-Identifier: Apache-2.0

package slack

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"github.com/slack-go/slack"
	"github.com/slack-go/slack/socketmode"

	"github.com/sonphfs/excubitorhq/internal/notify"
)

// Press is a person pressing a button of a message of this app.
type Press struct {
	From    string // what identifies the person
	Data    string // of the button
	Channel string // where the button is

	message slack.Message
}

// Command is what a person has written behind the slash command of the app.
// Nobody else sees it.
type Command struct {
	From     string // what identifies the person
	Username string // for display only: a person can change it
	Text     string
}

// Request is something that a person has done. Both are nil if it is of no
// interest here.
type Request struct {
	Press   *Press
	Command *Command
}

// Reply is the answer to a Command, which only its sender sees. It goes into
// the acknowledgement that Slack waits for.
type Reply struct {
	Type   string        `json:"response_type"`
	Text   string        `json:"text"`
	Blocks []slack.Block `json:"blocks"`
}

// NewReply lays a text out.
func NewReply(text string) *Reply {
	content := notify.Plain(text)
	return &Reply{Type: slack.ResponseTypeEphemeral, Text: escape(text), Blocks: blocks(content, nil)}
}

// Answer tells only the person who pressed a button what has happened.
func (c *Channel) Answer(ctx context.Context, p Press, text string) error {
	content := c.fit(notify.Plain(text))
	_, err := c.client.PostEphemeralContext(ctx, p.Channel, p.From, append(plain(escape(text)), slack.MsgOptionBlocks(blocks(content, nil)...))...)
	return failed(err)
}

// SetButtons replaces the buttons below the message. None takes them away.
// Slack only takes a whole message, so the rest is sent as Slack has told it
// together with the press.
func (c *Channel) SetButtons(ctx context.Context, p Press, buttons [][]notify.Button) error {
	var all []slack.Block
	for _, block := range p.message.Blocks.BlockSet {
		if block.BlockType() != slack.MBTAction {
			all = append(all, block)
		}
	}
	options := append(plain(p.message.Text), slack.MsgOptionBlocks(append(all, actions(buttons)...)...))
	_, _, _, err := c.client.UpdateMessageContext(ctx, p.Channel, p.message.Timestamp, options...)
	return failed(err)
}

const (
	maxFrame   = 1 << 20 // bytes; a message of Slack has a few thousand
	atOnce     = 10      // requests in work
	ackTimeout = 5 * time.Second
)

// Handler answers a request, for which Slack waits 3 seconds. The reply is nil
// for a press. After, unless it is nil, runs once Slack has its answer, and
// may take longer.
type Handler func(ctx context.Context, r Request) (reply *Reply, after func())

// Listen receives requests over Socket Mode until ctx ends or Slack refuses
// the app token. It connects again by itself. Handle may run several times at
// the same time. Connected hears about every change, and why there is no
// connection.
func (c *Channel) Listen(ctx context.Context, handle Handler, connected func(bool, error)) error {
	client := socketmode.New(c.client,
		socketmode.OptionDialer(&websocket.Dialer{NetDialContext: c.policy.Dial, HandshakeTimeout: requestTimeout, WriteBufferSize: 32 << 10}),
		socketmode.OptionReadLimit(maxFrame),
		socketmode.OptionLog(silent{}),
	)
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	ended := make(chan error, 1)
	go func() { ended <- client.RunContext(ctx) }()

	var working sync.WaitGroup
	defer working.Wait()
	free := make(chan struct{}, atOnce)
	for {
		select {
		case err := <-ended:
			connected(false, failed(err))
			return failed(err)
		case event := <-client.Events:
			var request Request
			switch event.Type {
			case socketmode.EventTypeConnected:
				connected(true, nil)
				continue
			case socketmode.EventTypeConnectionError:
				if e, ok := event.Data.(*slack.ConnectionErrorEvent); ok {
					connected(false, failed(e.ErrorObj))
				}
				continue
			case socketmode.EventTypeInteractive:
				if interaction, ok := event.Data.(slack.InteractionCallback); ok {
					request = readInteraction(interaction)
				}
			case socketmode.EventTypeSlashCommand:
				if command, ok := event.Data.(slack.SlashCommand); ok {
					request = readCommand(command)
				}
			default:
				if event.Request == nil || event.Request.EnvelopeID == "" {
					continue // nobody waits for an answer
				}
			}
			free <- struct{}{}
			working.Go(func() {
				defer func() { <-free }()
				reply, after := handle(ctx, request)
				acknowledge(ctx, client, event.Request.EnvelopeID, reply)
				if after != nil {
					after()
				}
			})
		}
	}
}

// acknowledge ends the wait of the person, also when the server stops.
func acknowledge(ctx context.Context, client *socketmode.Client, envelope string, reply *Reply) {
	ctx, cancel := context.WithTimeout(ctx, ackTimeout)
	defer cancel()
	var payload any
	if reply != nil { // a nil pointer in an interface is not nil
		payload = reply
	}
	_ = client.AckCtx(ctx, envelope, payload) // fails if there is no connection; Slack then sends the request again
}

type silent struct{}

func (silent) Output(int, string) error { return nil }

// ErrSignature is the error of a request that does not come from Slack, or
// that is older than 5 minutes.
var ErrSignature = errors.New("the signature is wrong or too old")

// ReadRequest checks and reads a request that Slack has sent over HTTP.
func ReadRequest(header http.Header, body []byte, signingSecret string) (Request, error) {
	verifier, err := slack.NewSecretsVerifier(header, signingSecret)
	if err != nil {
		return Request{}, fmt.Errorf("%w: %w", ErrSignature, err)
	}
	_, _ = verifier.Write(body) // a hash takes everything
	if err := verifier.Ensure(); err != nil {
		return Request{}, fmt.Errorf("%w: %w", ErrSignature, err)
	}
	form, err := url.ParseQuery(string(body))
	if err != nil {
		return Request{}, errors.New("the body is not a form")
	}
	if payload := form.Get("payload"); payload != "" {
		var interaction slack.InteractionCallback
		if err := json.Unmarshal([]byte(payload), &interaction); err != nil {
			return Request{}, errors.New("the payload is malformed")
		}
		return readInteraction(interaction), nil
	}
	if form.Get("command") != "" {
		return readCommand(slack.SlashCommand{UserID: form.Get("user_id"), UserName: form.Get("user_name"), Text: form.Get("text")}), nil
	}
	return Request{}, nil
}

func readCommand(c slack.SlashCommand) Request {
	return Request{Command: &Command{From: c.UserID, Username: c.UserName, Text: c.Text}}
}

func readInteraction(i slack.InteractionCallback) Request {
	if i.Type != slack.InteractionTypeBlockActions || len(i.ActionCallback.BlockActions) == 0 {
		return Request{}
	}
	action := i.ActionCallback.BlockActions[0]
	if !strings.HasPrefix(action.ActionID, buttonPrefix) {
		return Request{}
	}
	return Request{Press: &Press{From: i.User.ID, Data: action.Value, Channel: i.Channel.ID, message: i.Message}}
}
