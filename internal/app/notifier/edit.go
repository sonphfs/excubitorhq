// SPDX-License-Identifier: Apache-2.0

package notifier

import (
	"context"
	"errors"
	"time"

	"github.com/sonphfs/excubitorhq/internal/app"
	"github.com/sonphfs/excubitorhq/internal/chat"
	"github.com/sonphfs/excubitorhq/internal/notify"
	"github.com/sonphfs/excubitorhq/internal/store"
)

// editLease is also the wait before the next try.
const editLease = time.Minute

// runEdits changes the messages of alert groups whose state has changed. It
// is a loop of its own, and changes one message at a time, so that a page
// never waits for more than one of them.
func (n *Notifier) runEdits(ctx context.Context) error {
	return app.Loop(ctx, n.Clock, pollInterval, nil, n.Logger, nil, func(ctx context.Context, now time.Time) error {
		for ctx.Err() == nil {
			e, err := n.Outbox.ClaimEdit(ctx, n.OrganizationID, now, editLease)
			if errors.Is(err, store.ErrNotFound) {
				return nil
			}
			if err != nil {
				return err
			}
			if err := n.edit(ctx, e); err != nil {
				return err
			}
			if now, err = n.Clock.Sync(ctx); err != nil {
				return err
			}
		}
		return ctx.Err()
	})
}

// edit returns an error only if the database fails. An edit that does not
// arrive falls due again.
func (n *Notifier) edit(ctx context.Context, e store.Edit) error {
	logger := n.Logger.With("organization_id", n.OrganizationID, "notification_id", e.ID, "channel", e.Channel)
	group, err := n.Outbox.DescribeGroup(ctx, n.OrganizationID, e.GroupID)
	if err != nil {
		return err
	}
	buttons, err := n.Outbox.Buttons(ctx, n.OrganizationID, e.GroupID)
	if err != nil {
		return err
	}
	content, keyboard := chat.Updated(notify.Decode(e.Message), group, buttons, e.TimeZone)

	err = errors.New("the channel is not configured in this process")
	if channel := n.Channels[e.Channel]; channel != nil {
		_, err = channel.Send(ctx, notify.Message{Recipient: e.Recipient, Content: content, Buttons: keyboard, Replaces: e.ProviderMessageID})
	}
	if err := n.release(context.WithoutCancel(ctx), e.Slot, true, err); err != nil {
		return err
	}
	if err != nil {
		advice := notify.Advice(err)
		logger.Warn("message not changed", "error", advice.Reason, "permanent", advice.Permanent)
		if !advice.Permanent {
			return nil
		}
		keyboard = nil // never try again
	}
	return n.Outbox.FinishEdit(context.WithoutCancel(ctx), n.OrganizationID, e, len(keyboard) == 0)
}
