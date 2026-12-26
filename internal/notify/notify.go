// SPDX-License-Identifier: Apache-2.0

// Package notify defines what a notification channel is. Each channel is an
// adapter in its own package and knows nothing about paging state.
package notify

import (
	"context"
	"errors"
	"time"
)

// Message is for one recipient of a channel.
type Message struct {
	Recipient string
	Content   Content
	Buttons   [][]Button // rows below the text; a channel without buttons leaves them out
	// Thread is the same for messages that belong together. A channel that
	// cannot group messages ignores it.
	Thread string
	// Replaces is the identifier of a message that was sent before, and that
	// becomes this one. Such a change makes no sound.
	Replaces string
	// AckURL is where the recipient, and nobody else, can acknowledge. Only a
	// channel without buttons of its own needs it. It works like a password.
	AckURL string
}

// Button is something to press below a message.
type Button struct {
	Label string
	Data  string // comes back when somebody presses it
}

// Channel hands messages to a provider.
type Channel interface {
	// Send returns the provider's identifier of the message once the
	// provider has accepted it. A SendError says how to go on after a
	// failure; any other error may be tried again.
	Send(ctx context.Context, m Message) (providerMessageID string, err error)
}

// SendError is a failure with advice from the provider.
type SendError struct {
	Reason     string        // safe to store and log: holds no secret
	Permanent  bool          // the same message would fail again
	RetryAfter time.Duration // the provider asked to wait this long
	Timeout    bool          // the provider did not answer in time
	Held       bool          // the message has not left this process: it was no attempt
}

func (e *SendError) Error() string { return e.Reason }

// Advice returns the SendError inside err, or one that allows a retry.
func Advice(err error) *SendError {
	if e, ok := errors.AsType[*SendError](err); ok {
		return e
	}
	return &SendError{Reason: err.Error()}
}
