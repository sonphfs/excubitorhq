// SPDX-License-Identifier: Apache-2.0

package notify

import (
	"context"
	"errors"
	"time"

	"github.com/sonphfs/excubitorhq/internal/clock"
)

// Outcome is how a provider answered.
type Outcome string

// The outcomes of a send.
const (
	Accepted         Outcome = "accepted"
	RateLimited      Outcome = "rate_limited"
	TimedOut         Outcome = "timeout" // the provider may have the message
	TemporaryFailure Outcome = "temporary_failure"
	PermanentFailure Outcome = "permanent_failure"
)

// OutcomeOf returns the outcome that the error of Send stands for.
func OutcomeOf(err error) Outcome {
	if err == nil {
		return Accepted
	}
	advice := Advice(err)
	switch {
	case advice.Permanent:
		return PermanentFailure
	case advice.RetryAfter > 0:
		return RateLimited
	case advice.Timeout, errors.Is(err, context.DeadlineExceeded):
		return TimedOut
	default:
		return TemporaryFailure
	}
}

type observed struct {
	channel Channel
	clock   clock.Clock
	report  func(o Outcome, took time.Duration)
}

// Observed returns a channel that reports each new message, but no change of
// an old one. Put it inside of Limited, not around it: a wait for the limit is
// not the time of the provider.
func Observed(channel Channel, c clock.Clock, report func(o Outcome, took time.Duration)) Channel {
	return &observed{channel, c, report}
}

func (o *observed) Send(ctx context.Context, m Message) (string, error) {
	began := o.clock.Now()
	id, err := o.channel.Send(ctx, m)
	if m.Replaces == "" {
		o.report(OutcomeOf(err), o.clock.Now().Sub(began))
	}
	return id, err
}
