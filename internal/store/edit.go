// SPDX-License-Identifier: Apache-2.0

package store

import (
	"context"
	"fmt"
	"time"

	"github.com/sonphfs/excubitorhq/internal/store/gen"
)

// Edit is a message that was sent and does not show the state of its alert
// group any more.
type Edit struct {
	ID                string
	Channel           string
	Recipient         string
	Message           string // as it was sent
	ProviderMessageID string
	GroupID           string
	TimeZone          string // of the person who has the message; empty in a shared chat

	due time.Time // proves the claim to FinishEdit
}

// ClaimEdits takes up to limit messages that have to be changed. They are due
// again after the lease, unless FinishEdit is called.
func (s *Store) ClaimEdits(ctx context.Context, organizationID string, now time.Time, lease time.Duration, limit int32) ([]Edit, error) {
	rows, err := s.queries.ClaimEdits(ctx, gen.ClaimEditsParams{
		OrganizationID: organizationID, EditDueAt: &now, EditDueAt_2: new(now.Add(lease)), Limit: limit,
	})
	if err != nil {
		return nil, fmt.Errorf("claim messages to change: %w", err)
	}
	edits := make([]Edit, len(rows))
	for i, row := range rows {
		edits[i] = Edit{
			ID: row.ID, Channel: row.Channel, Recipient: row.Recipient, Message: row.Message,
			ProviderMessageID: row.ProviderMessageID, GroupID: row.GroupID, TimeZone: row.TimeZone, due: *row.EditDueAt,
		}
	}
	return edits, nil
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
