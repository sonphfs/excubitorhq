// SPDX-License-Identifier: Apache-2.0

// Package notifier sends the notifications of the outbox. A notification is
// sent at least once: after a crash another process repeats it (ADR-0006).
package notifier

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/sonphfs/excubitorhq/internal/app"
	"github.com/sonphfs/excubitorhq/internal/chat"
	"github.com/sonphfs/excubitorhq/internal/clock"
	"github.com/sonphfs/excubitorhq/internal/notify"
	"github.com/sonphfs/excubitorhq/internal/platform/obs"
	"github.com/sonphfs/excubitorhq/internal/store"
)

const (
	pollInterval = time.Second
	batchSize    = 10 // sent at the same time, each to another chat
	// lease must be longer than sendTimeout, or a second process sends the
	// same message while the first is still at it.
	lease       = 60 * time.Second
	sendTimeout = 30 * time.Second // one send and its record

	recordTimeout = 5 * time.Second // the record of a test page

	firstRetryWait = 2 * time.Second
	maxRetryWait   = 5 * time.Minute
)

// Outbox is the part of the store that the notifier uses.
type Outbox interface {
	ClaimNotifications(ctx context.Context, organizationID string, now time.Time, lease time.Duration, limit int32) ([]store.Notification, error)
	CancelUnwanted(ctx context.Context, organizationID string, n store.Notification) (store.Unwanted, error)
	Buttons(ctx context.Context, organizationID, groupID string) ([]store.Button, error)
	DescribeGroup(ctx context.Context, organizationID, groupID string) (store.GroupDescription, error)
	ReleaseSlot(ctx context.Context, organizationID string, slot store.Slot, now time.Time, r store.Release) error
	ClaimEdit(ctx context.Context, organizationID string, now time.Time, lease time.Duration) (store.Edit, error)
	FinishEdit(ctx context.Context, organizationID string, e store.Edit, closed bool) error
	LogAttempt(ctx context.Context, organizationID string, n store.Notification, a store.Attempt) error
	MarkSent(ctx context.Context, organizationID string, n store.Notification, now time.Time, providerMessageID string) (first bool, err error)
	MarkRetry(ctx context.Context, organizationID string, n store.Notification, nextAttempt time.Time, reason string) error
	MarkFailed(ctx context.Context, organizationID string, n store.Notification, now time.Time, reason string) error
}

// Notifier is the work of the notifier role.
type Notifier struct {
	Outbox         Outbox
	Clock          clock.Clock
	Logger         *slog.Logger
	Status         *app.Status
	Metrics        *obs.NotifierMetrics // may be nil
	Hints          <-chan struct{}      // announces new notifications; nil to poll only
	OrganizationID string
	Channels       map[string]notify.Channel // by the name in notification.channel
	// Paces has the limit for one recipient of a channel; nil for no limit.
	Paces map[string]func(recipient string) notify.Pace
}

// Run sends messages, and changes those that were sent, until ctx ends.
func (n *Notifier) Run(ctx context.Context) error {
	return app.Together(ctx, n.runSends, n.runEdits)
}

// runSends works until ctx ends. A send that has begun is finished first, because
// a message without its record would be sent again.
func (n *Notifier) runSends(ctx context.Context) error {
	return app.Loop(ctx, n.Clock, pollInterval, n.Hints, n.Logger, n.Status, func(ctx context.Context, now time.Time) error {
		for ctx.Err() == nil {
			claimed, err := n.Outbox.ClaimNotifications(ctx, n.OrganizationID, now, lease, batchSize)
			if err != nil {
				return err
			}
			var wg sync.WaitGroup
			failures := make([]error, len(claimed))
			for i, notification := range claimed {
				wg.Go(func() { failures[i] = n.send(context.WithoutCancel(ctx), notification) })
			}
			wg.Wait()
			if err := errors.Join(failures...); err != nil {
				return err
			}
			if len(claimed) == 0 { // or the queues of all chats have to wait
				return nil
			}
			n.Status.Set(true) // with a long outbox, this tick does not end soon
			if now, err = n.Clock.Sync(ctx); err != nil {
				return err
			}
		}
		return ctx.Err()
	})
}

// send returns an error only if the result could not be recorded.
func (n *Notifier) send(ctx context.Context, item store.Notification) error {
	ctx, cancel := context.WithTimeout(ctx, sendTimeout)
	defer cancel()
	logger := n.Logger.With("organization_id", n.OrganizationID, "notification_id", item.ID,
		"channel", item.Channel, "attempt", item.Attempt)

	if item.TakenOver {
		logger.Warn("another process never finished this notification; it may be sent twice")
		n.Metrics.LeaseExpired()
	}
	unwanted, err := n.Outbox.CancelUnwanted(ctx, n.OrganizationID, item)
	if err != nil {
		return err // the lease ends, and then the notification is due again
	}
	if unwanted != store.Wanted {
		logger.Info("notification cancelled: nobody needs it any more", "reason", string(unwanted))
		n.Metrics.Skipped(obs.SkipReason(unwanted))
		return n.release(ctx, item.Slot, false, nil)
	}

	var id string
	began := n.Clock.Now()
	channel, ok := n.Channels[item.Channel]
	if ok {
		id, err = channel.Send(ctx, notify.Message{Recipient: item.Recipient, Content: notify.Decode(item.Message), Buttons: n.buttons(ctx, &item, logger), Thread: item.GroupID})
	} else {
		err = errors.New("the channel is not configured in this process")
	}

	if failure := n.release(ctx, item.Slot, true, err); failure != nil {
		// The chat waits a little longer. What happened to the message counts
		// more.
		logger.Error("the queue of the chat was not released", "error", failure.Error())
	}
	held := err != nil && notify.Advice(err).Held
	if ok && !held && item.Attempt == 1 && !item.CausedAt.IsZero() {
		n.Metrics.FirstAttempt(obs.Channel(item.Channel), began.Sub(item.CausedAt))
	}
	now := n.Clock.Now()
	if !held {
		if failure := n.Outbox.LogAttempt(ctx, n.OrganizationID, item, attempt(began, now, err)); failure != nil {
			// Without its result the notification would be sent again.
			logger.Error("the send is missing in the log of sends", "error", failure.Error())
		}
	}
	if err == nil {
		logger.Info("notification sent")
		first, err := n.Outbox.MarkSent(ctx, n.OrganizationID, item, now, id)
		if first && !item.CausedAt.IsZero() {
			n.Metrics.Accepted(now.Sub(item.CausedAt))
		}
		return n.recorded(logger, err)
	}
	advice := notify.Advice(err)
	if held {
		item.Attempt-- // for the provider the next one is still the same
	}
	if advice.Permanent {
		logger.Error("notification failed for good", "error", advice.Reason)
		return n.recorded(logger, n.Outbox.MarkFailed(ctx, n.OrganizationID, item, now, advice.Reason))
	}
	wait := max(retryWait(item.Attempt), advice.RetryAfter)
	logger.Warn("notification not sent, trying again", "error", advice.Reason, "retry_in_seconds", wait.Seconds())
	return n.recorded(logger, n.Outbox.MarkRetry(ctx, n.OrganizationID, item, now.Add(wait), advice.Reason))
}

// release lets the next message go to a chat. An error of the channel can ask
// for a pause.
func (n *Notifier) release(ctx context.Context, slot store.Slot, sent bool, err error) error {
	var pace notify.Pace
	if of, ok := n.Paces[slot.Channel]; ok {
		pace = of(slot.Recipient)
	}
	now := n.Clock.Now()
	r := store.Release{Slack: time.Duration(max(pace.Burst, 1)-1) * pace.Every}
	if sent {
		r.Cost = pace.Every
	}
	if err != nil {
		if wait := notify.Advice(err).RetryAfter; wait > 0 {
			r.PausedUntil = now.Add(wait)
		}
	}
	return n.Outbox.ReleaseSlot(ctx, n.OrganizationID, slot, now, r)
}

// buttons returns those that fit the state of the alert group. A message
// without them is better than none.
func (n *Notifier) buttons(ctx context.Context, item *store.Notification, logger *slog.Logger) [][]notify.Button {
	if item.GroupID == "" {
		return nil
	}
	group, err := n.Outbox.DescribeGroup(ctx, n.OrganizationID, item.GroupID)
	if err == nil {
		var all []store.Button
		if all, err = n.Outbox.Buttons(ctx, n.OrganizationID, item.GroupID); err == nil {
			keyboard := chat.Keyboard(group.Status, all)
			item.Closed = len(keyboard) == 0
			return keyboard
		}
	}
	logger.Error("the notification has no buttons", "error", err.Error())
	return nil
}

func (n *Notifier) recorded(logger *slog.Logger, err error) error {
	if errors.Is(err, store.ErrLeaseLost) {
		logger.Warn("another process took over the notification; it may be sent twice")
		return nil
	}
	return err
}

func retryWait(attempt int) time.Duration {
	wait := firstRetryWait
	for i := 1; i < attempt && wait < maxRetryWait; i++ {
		wait *= 2
	}
	return min(wait, maxRetryWait)
}
