// SPDX-License-Identifier: Apache-2.0

package store

import (
	"context"
	"fmt"
	"time"

	"github.com/sonphfs/excubitorhq/internal/store/gen"
)

// Edit is a message that was sent and does not show the state of its alert
// group any more. It holds the slot of its chat.
type Edit struct {
	Slot
	ID                string
	Message           string // as it was sent
	ProviderMessageID string
	GroupID           string
	TimeZone          string // of the person who has the message; empty in a shared chat

	due time.Time // proves the claim to FinishEdit
}

// ClaimEdit takes a message that has to be changed, or returns ErrNotFound.
// It is due again after the lease, unless FinishEdit is called. Call
// ReleaseSlot as well.
func (s *Store) ClaimEdit(ctx context.Context, organizationID string, now time.Time, lease time.Duration) (Edit, error) {
	held := now.Add(slotHold)
	var edit Edit
	err := s.inTx(ctx, func(q *gen.Queries) error {
		slot, err := q.TakeSlotForEdit(ctx, gen.TakeSlotForEditParams{OrganizationID: organizationID, PacedUntil: now, FreeAt: held})
		if err != nil {
			return err
		}
		row, err := q.ClaimEdit(ctx, gen.ClaimEditParams{
			OrganizationID: organizationID, EditDueAt: &now, EditDueAt_2: new(now.Add(lease)), Channel: slot.Channel, Recipient: slot.Recipient,
		})
		if err != nil {
			return err // without a row the transaction gives the slot back
		}
		edit = Edit{
			Slot: Slot{slot.Channel, slot.Recipient, held}, ID: row.ID, Message: row.Message,
			ProviderMessageID: row.ProviderMessageID, GroupID: row.GroupID, TimeZone: row.TimeZone, due: *row.EditDueAt,
		}
		return nil
	})
	if err != nil {
		return Edit{}, translate(err)
	}
	return edit, nil
}

// FinishEdit records that a message was changed. Closed means that it has no
// buttons any more: later changes of the group leave it alone. If the group
// has changed since the claim, the message stays due.
func (s *Store) FinishEdit(ctx context.Context, organizationID string, e Edit, closed bool) error {
	if err := s.queries.FinishEdit(ctx, gen.FinishEditParams{OrganizationID: organizationID, ID: e.ID, EditDueAt: &e.due, Closed: closed}); err != nil {
		return fmt.Errorf("record the change of a message: %w", err)
	}
	return nil
}
