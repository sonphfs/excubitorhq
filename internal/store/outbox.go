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
	Attempt int       // 1 for the first try
	Lease   string    // proves the claim to MarkSent and the others
	Until   time.Time // the end of the lease
	IsPage  bool      // of an escalation: ask CancelUnwanted before the send
	GroupID string    // the alert group that it is about; may be empty
	Closed  bool      // for MarkSent: the message was sent without buttons, because the group is resolved

	// CausedAt is set for a page that an alert has caused, and not a timer:
	// when that alert was received.
	CausedAt  time.Time
	TakenOver bool // the process that had claimed it before never recorded a result
}

// ClaimNotifications takes up to limit notifications of a channel that are
// due, and those whose sender disappeared: a lease that ran out counts as due (ADR-0006).
// It takes at most one for each chat. Call ReleaseSlot for each of them.
func (s *Store) ClaimNotifications(ctx context.Context, organizationID, channel string, now time.Time, lease time.Duration, limit int32) ([]Notification, error) {
	due, err := s.queries.IsChannelDue(ctx, gen.IsChannelDueParams{OrganizationID: organizationID, NextAttemptAt: now, Channel: channel})
	if err != nil {
		return nil, fmt.Errorf("look for notifications that are due: %w", err)
	}
	if !due {
		return nil, nil
	}
	owner, expires, held := newID(), now.Add(lease), now.Add(slotHold)
	var claimed []Notification
	err = s.inTx(ctx, func(q *gen.Queries) error {
		slots, err := q.TakeSlots(ctx, gen.TakeSlotsParams{OrganizationID: organizationID, PacedUntil: now, Limit: limit, FreeAt: held, Channel: channel})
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
			n := Notification{
				Slot: slot, ID: row.ID, Message: row.Message,
				Attempt: int(row.AttemptCount), Lease: owner, Until: expires, IsPage: row.IsPage, GroupID: row.GroupID, TakenOver: row.TakenOver,
			}
			if row.AlertEventReceivedAt != nil && row.GroupID != "" { // one without a group tells that an alert is over, or could not be read
				n.CausedAt = row.AlertEventReceivedAt.UTC()
			}
			claimed = append(claimed, n)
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

// Unwanted is why nobody needs a page any more.
type Unwanted string

// The reasons of CancelUnwanted. Wanted means that the page is still needed.
const (
	Wanted     Unwanted = ""
	NotFiring  Unwanted = "not_firing" // somebody has acknowledged, snoozed or resolved the group
	Suppressed Unwanted = "suppressed"
	Superseded Unwanted = "superseded" // the group fires again, and a new run pages for it
	Unlinked   Unwanted = "unlinked"   // the person has unlinked the account
)

// CancelUnwanted drops a page that nobody needs any more since the step came
// due, and says why. Call it right before the send.
func (s *Store) CancelUnwanted(ctx context.Context, organizationID string, n Notification) (Unwanted, error) {
	if !n.IsPage {
		return Wanted, nil
	}
	reason, err := s.queries.CancelUnwantedPage(ctx, gen.CancelUnwantedPageParams{OrganizationID: organizationID, ID: n.ID, LeaseOwner: &n.Lease})
	if errors.Is(err, pgx.ErrNoRows) {
		return Wanted, nil
	}
	if err != nil {
		return Wanted, fmt.Errorf("check whether a page is still needed: %w", err)
	}
	return Unwanted(reason), nil
}

// MarkSent records that the provider accepted the message. The first page of
// an alert group goes to its log. It returns true if the person that the step
// pages has not got this page before, on another account.
func (s *Store) MarkSent(ctx context.Context, organizationID string, n Notification, now time.Time, providerMessageID string) (first bool, err error) {
	err = s.inTx(ctx, func(q *gen.Queries) error {
		row, err := q.MarkNotificationSent(ctx, gen.MarkNotificationSentParams{
			OrganizationID: organizationID, ID: n.ID, LeaseOwner: &n.Lease, SentAt: &now, ProviderMessageID: &providerMessageID, Closed: n.Closed,
		})
		first = row.FirstAccepted
		if err != nil || row.AlertGroupID == nil || n.Channel == "email" { // a copy is no page
			return err
		}
		return q.LogAlertGroupNotified(ctx, gen.LogAlertGroupNotifiedParams{OrganizationID: organizationID, AlertGroupID: *row.AlertGroupID, OccurredAt: now})
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return false, finished(0, nil)
	}
	return first && err == nil, finished(1, err)
}

// MarkRetry puts the notification back in line for a later try. It stores
// n.Attempt as the number of tries so far.
func (s *Store) MarkRetry(ctx context.Context, organizationID string, n Notification, nextAttempt time.Time, reason string) error {
	return finished(s.queries.MarkNotificationPending(ctx, gen.MarkNotificationPendingParams{
		OrganizationID: organizationID, ID: n.ID, LeaseOwner: &n.Lease, NextAttemptAt: nextAttempt, LastError: &reason,
		AttemptCount: int32(n.Attempt), //nolint:gosec // it came from this column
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

// MarkCovered gives up on a page that has reached the person in another way
// than by email, if enoughAttempts of its own have failed or one of them ended
// without an answer: the provider may have that message, so another try could
// send it twice. Otherwise it returns false and changes nothing. Call it before
// the send.
func (s *Store) MarkCovered(ctx context.Context, organizationID string, n Notification, now time.Time, enoughAttempts int) (bool, error) {
	rows, err := s.queries.MarkNotificationCovered(ctx, gen.MarkNotificationCoveredParams{
		OrganizationID: organizationID, ID: n.ID, LeaseOwner: &n.Lease, FailedAt: &now,
		AttemptCount: int32(enoughAttempts), //nolint:gosec // a small constant
	})
	if err != nil {
		return false, finished(0, err)
	}
	return rows > 0, nil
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
