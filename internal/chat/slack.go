// SPDX-License-Identifier: Apache-2.0

package chat

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"runtime/debug"
	"strconv"
	"strings"
	"time"

	"github.com/sonphfs/excubitorhq/internal/clock"
	"github.com/sonphfs/excubitorhq/internal/notify"
	"github.com/sonphfs/excubitorhq/internal/notify/slack"
	"github.com/sonphfs/excubitorhq/internal/store"
)

const slackCommand = "/excubitor"

// There is no pause for strangers: only the person sees the reply to a
// command, and it does not count against a limit.
var onSlack = platform{
	provider:   "slack",
	name:       "Slack",
	prefix:     slackCommand + " ",
	askForCode: "Get a one-time code from your Excubitor account and send " + slackCommand + " link followed by the code.",
	notLinked:  "Your Slack account is not linked to an Excubitor user. Get a one-time code from your Excubitor account and send " + slackCommand + " link followed by the code.",
	linked:     "Pages for you will arrive as direct messages from this app.",
	unlinked:   "Unlinked. You will no longer be paged in Slack.",
	commands:   []string{doLink, doUnlink, doOverride},
}

// SlackPath is where the server takes requests from Slack in HTTP mode, both
// for buttons and for the command.
const SlackPath = "/slack/webhook"

const (
	slackWork   = 2500 * time.Millisecond // Slack waits 3 seconds
	slackAnswer = 5 * time.Second
	listenPause = time.Minute // after Slack has refused the app token
)

const notDone = "The action failed and nothing was changed. Try again."

// Slack receives what people do in Slack, over Socket Mode with Run or over
// HTTP as an http.Handler. Any number of processes can do so: Slack gives
// each request to one of them, and one that comes twice finds the new state.
type Slack struct {
	API interface {
		Listen(ctx context.Context, handle slack.Handler, connected func(bool, error)) error
		Answer(ctx context.Context, p slack.Press, text string) error
		SetButtons(ctx context.Context, p slack.Press, buttons [][]notify.Button) error
	}
	Bot           Bot
	Store         *store.Store
	Clock         clock.Clock
	Logger        *slog.Logger
	SigningSecret string     // for HTTP mode
	Connected     func(bool) // hears about Socket Mode; may be nil
}

// Run receives requests over Socket Mode until ctx ends.
func (s *Slack) Run(ctx context.Context) error {
	report := func(connected bool) {
		if s.Connected != nil {
			s.Connected(connected)
		}
	}
	report(false)
	defer report(false)
	for {
		err := s.API.Listen(ctx, s.handle, func(connected bool, err error) {
			report(connected)
			switch {
			case connected:
				s.Logger.Info("connected to Slack")
			case err != nil && ctx.Err() == nil:
				s.Logger.Warn("there is no connection to Slack; connecting again", "error", notify.Advice(err).Reason)
			}
		})
		if ctx.Err() != nil {
			return ctx.Err()
		}
		// The API works without Slack, so this is no reason to stop.
		s.Logger.Error("Slack refuses the connection, retrying", "error", notify.Advice(err).Reason, "retry_in_seconds", listenPause.Seconds())
		if err := s.Clock.Sleep(ctx, listenPause); err != nil {
			return err
		}
	}
}

// ServeHTTP is HTTP mode.
func (s *Slack) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxUpdate))
	if err != nil {
		http.Error(w, "the request cannot be read", http.StatusBadRequest)
		return
	}
	request, err := slack.ReadRequest(r.Header, body, s.SigningSecret)
	if errors.Is(err, slack.ErrSignature) {
		http.Error(w, "wrong signature", http.StatusUnauthorized)
		return
	}
	if err != nil {
		http.Error(w, "this is not a request of Slack", http.StatusBadRequest)
		return
	}
	// What has begun is finished, even if Slack hangs up.
	reply, after := s.handle(context.WithoutCancel(r.Context()), request)
	var answer []byte
	if reply != nil {
		if answer, err = json.Marshal(reply); err != nil {
			http.Error(w, "there is no answer", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
	}
	w.Header().Set("Content-Length", strconv.Itoa(len(answer)))
	_, _ = w.Write(answer)
	_ = http.NewResponseController(w).Flush() // then it waits after all
	if after != nil {
		after()
	}
}

// handle stores the change first. The person learns about it even if the
// server stops at the same time.
func (s *Slack) handle(ctx context.Context, r slack.Request) (*slack.Reply, func()) {
	bot := s.Bot
	bot.platform = onSlack
	switch {
	case r.Press != nil:
		p := *r.Press
		tell := func(ctx context.Context, text string, _ bool) error {
			if text == "" { // the buttons say enough
				return nil
			}
			return s.API.Answer(ctx, p, text)
		}
		then, err := s.do(ctx, func(ctx context.Context, tx *store.Store) (after, error) {
			return bot.press(ctx, tx, press{
				account: p.From, data: p.Data, answer: tell,
				setButtons: func(ctx context.Context, buttons [][]notify.Button) error { return s.API.SetButtons(ctx, p, buttons) },
			})
		})
		if err != nil {
			then = func(ctx context.Context) error { return tell(ctx, notDone, true) }
		}
		return nil, func() {
			ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), slackAnswer)
			defer cancel()
			if err := then(ctx); err != nil {
				s.Logger.Warn("a chat update got no answer", "error", err.Error())
			}
		}
	case r.Command != nil:
		reply := notDone
		command, rest, _ := strings.Cut(strings.TrimSpace(r.Command.Text), " ")
		then, err := s.do(ctx, func(ctx context.Context, tx *store.Store) (after, error) {
			return bot.read(ctx, tx, said{
				account: r.Command.From, username: r.Command.Username, command: command, rest: strings.TrimSpace(rest),
				reply: func(_ context.Context, text string) error { reply = text; return nil },
			})
		})
		if err == nil {
			_ = then(ctx) // only sets the reply
		}
		return slack.NewReply(reply), nil
	default:
		return nil, nil
	}
}

// do runs an action in a transaction.
func (s *Slack) do(ctx context.Context, action func(context.Context, *store.Store) (after, error)) (then after, err error) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), slackWork)
	defer cancel()
	err = s.Store.InTx(ctx, func(tx *store.Store) (err error) {
		defer func() { // a panic here would end the whole server
			if p := recover(); p != nil {
				err = fmt.Errorf("panic: %v\n%s", p, debug.Stack())
			}
		}()
		then, err = action(ctx, tx)
		return err
	})
	if err != nil {
		s.Logger.Error("a chat update was not handled", "error", err.Error())
	}
	return then, err
}
