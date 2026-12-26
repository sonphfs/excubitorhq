// SPDX-License-Identifier: Apache-2.0

// Package ntfy sends push messages through an ntfy server. The operator runs
// that server, and a person subscribes to a topic of their own with the ntfy
// app on their phone.
package ntfy

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/sonphfs/excubitorhq/internal/notify"
	"github.com/sonphfs/excubitorhq/internal/platform/outbound"
)

const (
	requestTimeout = 10 * time.Second
	maxAnswer      = 64 << 10 // bytes
	// maxText is the default limit of a server, in bytes. It turns a longer
	// message into a file, or refuses it.
	maxText   = 4096
	maxReason = 200

	// urgent goes on for longer than other notifications. A phone can let it
	// through its silent mode, once its owner allows that.
	urgent = 5
	quiet  = 2 // no sound: for a change of a message that was sent before
)

// Channel publishes to the topics of one server.
type Channel struct {
	address, token string
	client         *http.Client
}

// New returns a channel for the server at an address without a path. The
// token may be empty if the server lets everybody publish. The policy says
// whether the server may be at a private address.
func New(address, token string, policy outbound.Policy) *Channel {
	return &Channel{address: strings.TrimRight(address, "/") + "/", token: token, client: outbound.New(policy, requestTimeout)}
}

type message struct {
	Topic    string   `json:"topic"`
	Title    string   `json:"title,omitempty"`
	Message  string   `json:"message"`
	Priority int      `json:"priority"`
	Actions  []action `json:"actions,omitempty"`
	Sequence string   `json:"sequence_id,omitempty"` // the message that this one replaces
}

type action struct {
	Action string `json:"action"`
	Label  string `json:"label"`
	URL    string `json:"url"`
}

// Send implements notify.Channel. The recipient is a topic. The text is never
// Markdown, so nothing in it is markup.
func (c *Channel) Send(ctx context.Context, m notify.Message) (string, error) {
	content := m.Content.Fit(maxText, func(c notify.Content) int { return len(c.Text()) })
	out := message{Topic: m.Recipient, Title: content.Head, Priority: urgent, Sequence: m.Replaces}
	content.Head = ""
	if out.Message = content.Text(); out.Message == "" { // ntfy would write "triggered"
		out.Title, out.Message = "", out.Title
	}
	if m.Replaces != "" {
		out.Priority = quiet
	}
	if m.AckURL != "" {
		out.Actions = []action{{Action: "view", Label: "Acknowledge", URL: m.AckURL}}
	}
	body, err := json.Marshal(out)
	if err != nil {
		return "", &notify.SendError{Reason: "ntfy: the message is malformed", Permanent: true}
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, c.address, bytes.NewReader(body))
	if err != nil {
		return "", &notify.SendError{Reason: "ntfy: the address of the server is malformed"}
	}
	request.Header.Set("Content-Type", "application/json")
	if c.token != "" {
		request.Header.Set("Authorization", "Bearer "+c.token)
	}
	response, err := c.client.Do(request)
	if err != nil {
		return "", unreachable(err)
	}
	defer response.Body.Close()
	var answer struct {
		ID    string `json:"id"`
		Error string `json:"error"`
	}
	err = json.NewDecoder(io.LimitReader(response.Body, maxAnswer)).Decode(&answer)
	if response.StatusCode != http.StatusOK {
		return "", refused(response, answer.Error)
	}
	if err != nil || answer.ID == "" {
		// Perhaps it is no ntfy server. An operator can correct the address.
		return "", &notify.SendError{Reason: "ntfy: the answer has no message", Timeout: isTimeout(err)}
	}
	if m.Replaces != "" {
		return m.Replaces, nil
	}
	return answer.ID, nil
}

// refused tells apart what an operator can correct while the message waits,
// such as a wrong token or a topic that the token may not write to.
func refused(response *http.Response, text string) error {
	failure := &notify.SendError{Reason: fmt.Sprintf("ntfy: status %d", response.StatusCode)}
	if text != "" {
		failure.Reason += ": " + notify.Cut(text, maxReason)
	}
	switch response.StatusCode {
	case http.StatusBadRequest, http.StatusRequestEntityTooLarge:
		failure.Permanent = true
	case http.StatusTooManyRequests:
		// A server lets one more request through every 5 seconds, unless its
		// operator has changed that. It does not always say so.
		failure.RetryAfter = 5 * time.Second
		if seconds, err := strconv.Atoi(response.Header.Get("Retry-After")); err == nil && seconds > 0 {
			failure.RetryAfter = time.Duration(seconds) * time.Second
		}
	}
	return failure
}

// unreachable words an error of the client without the address in it.
func unreachable(err error) error {
	switch {
	case isTimeout(err):
		return &notify.SendError{Reason: "ntfy: no answer in time", Timeout: true}
	case errors.Is(err, outbound.ErrBlocked):
		return &notify.SendError{Reason: "ntfy: the server is at an address that is not allowed"}
	}
	return &notify.SendError{Reason: "ntfy: the server cannot be reached"}
}

func isTimeout(err error) bool {
	timeout, ok := errors.AsType[net.Error](err)
	return ok && timeout.Timeout() || errors.Is(err, context.DeadlineExceeded)
}
