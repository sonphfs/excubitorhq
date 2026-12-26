// SPDX-License-Identifier: Apache-2.0

package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/sonphfs/excubitorhq/internal/store/gen"
)

// Notification is a row of the outbox that this process may send. It holds
// the slot of its chat.
type Notification struct {
	Slot
	ID      string
	Message string
	Attempt int    // 1 for the first try
	Lease   string // proves the claim to MarkSent and the others
	IsPage  bool   // of an escalation: ask CancelUnwanted before the send
	GroupID string // the alert group that it is about; may be empty
	Closed  bool   // for MarkSent: the message was sent without buttons, because the group is resolved
}

// ClaimNotifications takes up to limit notifications that are due, and those
// whose sender disappeared: a lease that ran out counts as due (ADR-0006).
// It takes at most one for each chat. Call ReleaseSlot for each of them.
func (s *Store) ClaimNotifications(ctx context.Context, organizationID string, now time.Time, lease time.Duration, limit int32) ([]Notification, error) {
	owner, expires, held := newID(), now.Add(lease), now.Add(slotHold)
	var claimed []Notification
	err := s.inTx(ctx, func(q *gen.Queries) error {
		slots, err := q.TakeSlots(ctx, gen.TakeSlotsParams{OrganizationID: organizationID, PacedUntil: now, Limit: limit, FreeAt: held})
		if err != nil || len(slots) == 0 {
			return err
		}
		claim := gen.ClaimNotificationsParams{OrganizationID: organizationID, NextAttemptAt: now, LeaseOwner: &owner, LeaseExpiresAt: &expires}
		unused := map[Slot]bool{}
		for _, slot := range slots {
			claim.Column5, claim.Column6 = append(claim.Column5, slot.Channel), append(claim.Column6, slot.Recipient)
			unused[Slot{slot.Channel, slot.Recipient, held}] = true
		}
		rows, err := q.ClaimNotifications(ctx, claim)
		if err != nil {
			return err
		}
		for _, row := range rows {
			slot := Slot{row.Channel, row.Recipient, held}
			delete(unused, slot)
			claimed = append(claimed, Notification{
				Slot: slot, ID: row.ID, Message: row.Message,
				Attempt: int(row.AttemptCount), Lease: owner, IsPage: row.IsPage, GroupID: row.GroupID,
			})
		}
		for slot := range unused {
			if err := q.FreeSlot(ctx, gen.FreeSlotParams{OrganizationID: organizationID, Channel: slot.Channel, Recipient: slot.Recipient, FreeAt: now}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("claim notifications: %w", err)
	}
	return claimed, nil
}

// ErrLeaseLost means that another process has taken over the notification.
var ErrLeaseLost = errors.New("the lease on the notification was lost")

// CancelUnwanted drops a page and returns true if nobody needs it any more:
// somebody has acknowledged, snoozed or resolved the alert group since the
// step came due, or the person has unlinked the account. Call it right
// before the send.
func (s *Store) CancelUnwanted(ctx context.Context, organizationID string, n Notification) (bool, error) {
	if !n.IsPage {
		return false, nil
	}
	rows, err := s.queries.CancelUnwantedPage(ctx, gen.CancelUnwantedPageParams{OrganizationID: organizationID, ID: n.ID, LeaseOwner: &n.Lease})
	if err != nil {
		return false, fmt.Errorf("check whether a page is still needed: %w", err)
	}
	return rows > 0, nil
}

// MarkSent records that the provider accepted the message. The first page of
// an alert group goes to its log.
func (s *Store) MarkSent(ctx context.Context, organizationID string, n Notification, now time.Time, providerMessageID string) error {
	err := s.inTx(ctx, func(q *gen.Queries) error {
		groupID, err := q.MarkNotificationSent(ctx, gen.MarkNotificationSentParams{
			OrganizationID: organizationID, ID: n.ID, LeaseOwner: &n.Lease, SentAt: &now, ProviderMessageID: &providerMessageID, Closed: n.Closed,
		})
		if err != nil || groupID == nil {
			return err
		}
		return q.LogAlertGroupNotified(ctx, gen.LogAlertGroupNotifiedParams{OrganizationID: organizationID, AlertGroupID: *groupID, OccurredAt: now})
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return finished(0, nil)
	}
	return finished(1, err)
}

// MarkRetry puts the notification back in line for a later try.
func (s *Store) MarkRetry(ctx context.Context, organizationID string, n Notification, nextAttempt time.Time, reason string) error {
	return finished(s.queries.MarkNotificationPending(ctx, gen.MarkNotificationPendingParams{
		OrganizationID: organizationID, ID: n.ID, LeaseOwner: &n.Lease, NextAttemptAt: nextAttempt, LastError: &reason,
	}))
}

// MarkFailed gives up on the notification. If no page of its escalation step
// can arrive any more, the next step falls due at once.
func (s *Store) MarkFailed(ctx context.Context, organizationID string, n Notification, now time.Time, reason string) error {
	var rows int64
	err := s.inTx(ctx, func(q *gen.Queries) error {
		if err := q.LockWaitOfPage(ctx, gen.LockWaitOfPageParams{OrganizationID: organizationID, ID: n.ID}); err != nil {
			return err
		}
		var err error
		rows, err = q.MarkNotificationFailed(ctx, gen.MarkNotificationFailedParams{
			OrganizationID: organizationID, ID: n.ID, LeaseOwner: &n.Lease, FailedAt: &now, LastError: &reason,
		})
		if err != nil || rows == 0 {
			return err
		}
		return q.EndWaitOfFailedPage(ctx, gen.EndWaitOfFailedPageParams{OrganizationID: organizationID, ID: n.ID, Column3: now})
	})
	return finished(rows, err)
}

func finished(rows int64, err error) error {
	if err != nil {
		return fmt.Errorf("record the result of a notification: %w", err)
	}
	if rows == 0 {
		return ErrLeaseLost
	}
	return nil
}
