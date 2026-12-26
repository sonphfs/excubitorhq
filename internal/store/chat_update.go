// SPDX-License-Identifier: Apache-2.0

package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/sonphfs/excubitorhq/internal/store/gen"
)

// forgetPosition is less than the week after which Telegram numbers its
// updates anew, and more than the day for which it keeps them.
const forgetPosition = 5 * 24 * time.Hour

// ChatReader is one process that wants to read the updates of a bot. Of all
// readers of a bot, one at a time holds the lease.
type ChatReader struct {
	OrganizationID string
	Provider       string // telegram
	BotID          string
	Holder         string // a UUID that no other process has
}

// ClaimChatUpdates takes the lease, or extends it, until expires. It returns
// the first update to ask for. Held is false while another process reads.
func (s *Store) ClaimChatUpdates(ctx context.Context, r ChatReader, now, expires time.Time) (next int64, held bool, err error) {
	next, err = s.queries.ClaimChatUpdates(ctx, gen.ClaimChatUpdatesParams{
		OrganizationID: r.OrganizationID, Provider: r.Provider, BotID: r.BotID, Holder: r.Holder,
		LeaseExpiresAt: expires, Present: now, ForgetBefore: now.Add(-forgetPosition),
	})
	if err != nil {
		// In a new database the organization comes a moment later.
		if err = translate(err); errors.Is(err, ErrNotFound) || errors.Is(err, ErrNoReference) {
			return 0, false, nil
		}
		return 0, false, fmt.Errorf("take the lease for chat updates: %w", err)
	}
	return next, true, nil
}

// ExtendChatUpdates keeps the lease until expires. It returns false if another
// process has taken over.
func (s *Store) ExtendChatUpdates(ctx context.Context, r ChatReader, expires time.Time) (held bool, err error) {
	rows, err := s.queries.ExtendChatUpdates(ctx, gen.ExtendChatUpdatesParams{
		OrganizationID: r.OrganizationID, Provider: r.Provider, BotID: r.BotID, Holder: r.Holder, LeaseExpiresAt: expires,
	})
	if err != nil {
		return false, fmt.Errorf("extend the lease for chat updates: %w", err)
	}
	return rows > 0, nil
}

// AcceptChatUpdate runs do for an update and marks the update as done, in
// one transaction. It returns false, and does nothing, if the update is done
// already or if another process has taken over. The lease goes on until
// expires.
func (s *Store) AcceptChatUpdate(ctx context.Context, r ChatReader, updateID int64, now, expires time.Time, do func(tx *Store) error) (bool, error) {
	accepted := false
	err := s.InTx(ctx, func(tx *Store) error {
		rows, err := tx.queries.AcceptChatUpdate(ctx, gen.AcceptChatUpdateParams{
			OrganizationID: r.OrganizationID, Provider: r.Provider, BotID: r.BotID, Holder: r.Holder,
			NextUpdateID: updateID + 1, LastUpdateAt: now, LeaseExpiresAt: expires,
		})
		if err != nil || rows == 0 {
			return err
		}
		accepted = true
		return do(tx)
	})
	if err != nil {
		return false, fmt.Errorf("handle a chat update: %w", err)
	}
	return accepted, nil
}

// ReleaseChatUpdates lets another process take over at once.
func (s *Store) ReleaseChatUpdates(ctx context.Context, r ChatReader, now time.Time) error {
	err := s.queries.ReleaseChatUpdates(ctx, gen.ReleaseChatUpdatesParams{
		OrganizationID: r.OrganizationID, Provider: r.Provider, BotID: r.BotID, Holder: r.Holder, LeaseExpiresAt: now,
	})
	if err != nil {
		return fmt.Errorf("give back the lease for chat updates: %w", err)
	}
	return nil
}

// AcceptDeliveredUpdate is AcceptChatUpdate for an update that the provider
// has delivered by itself, to any process and maybe twice. Holder and the
// lease do not matter. It returns false if the update is done already.
func (s *Store) AcceptDeliveredUpdate(ctx context.Context, r ChatReader, updateID int64, now time.Time, do func(tx *Store) error) (bool, error) {
	accepted := false
	err := s.InTx(ctx, func(tx *Store) error {
		rows, err := tx.queries.InsertChatUpdate(ctx, gen.InsertChatUpdateParams{
			OrganizationID: r.OrganizationID, Provider: r.Provider, BotID: r.BotID, UpdateID: updateID, ReceivedAt: now, ForgetBefore: now.Add(-forgetPosition),
		})
		if err != nil || rows == 0 {
			return err
		}
		accepted = true
		err = tx.queries.ForgetChatUpdates(ctx, gen.ForgetChatUpdatesParams{
			OrganizationID: r.OrganizationID, Provider: r.Provider, BotID: r.BotID, ForgetBefore: now.Add(-forgetPosition),
		})
		if err != nil {
			return err
		}
		return do(tx)
	})
	if err != nil {
		return false, fmt.Errorf("handle a chat update: %w", err)
	}
	return accepted, nil
}
