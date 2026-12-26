// SPDX-License-Identifier: Apache-2.0

package store

import (
	"context"
	"fmt"
	"time"

	"github.com/sonphfs/excubitorhq/internal/store/gen"
)

// slotHold is how long a claim keeps the queue of a chat for itself. It
// should be longer than one request to a provider, and no longer than needed:
// after a crash the other messages to that chat wait for it.
const slotHold = 15 * time.Second

// Slot is the turn of one chat. Whoever claims a message or an edit holds it
// until ReleaseSlot.
type Slot struct {
	Channel   string
	Recipient string

	until time.Time // proves the claim
}

// Release says when the next message may go to a chat.
type Release struct {
	Cost        time.Duration // the time between two messages; 0 if none was sent
	Slack       time.Duration // how much of it may be owed, which allows a burst
	PausedUntil time.Time     // the provider asked to wait; may be zero
}

// ReleaseSlot lets the next message go to a chat. It does nothing if the
// claim took so long that somebody else has the turn.
func (s *Store) ReleaseSlot(ctx context.Context, organizationID string, slot Slot, now time.Time, r Release) error {
	err := s.queries.ReleaseSlot(ctx, gen.ReleaseSlotParams{
		OrganizationID: organizationID, Channel: slot.Channel, Recipient: slot.Recipient, FreeAt: slot.until,
		Column5: now, Column6: r.Cost.Seconds(), Column7: r.Slack.Seconds(), Column8: later(now, r.PausedUntil),
	})
	if err != nil {
		return fmt.Errorf("release the queue of a chat: %w", err)
	}
	return nil
}

func later(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}
