// SPDX-License-Identifier: Apache-2.0

package store

import (
	"context"
	"fmt"
	"time"

	"github.com/sonphfs/excubitorhq/internal/store/gen"
)

// Outcome is how a try to send a message ended. The values are those of
// notify.Outcome.
type Outcome string

// Accepted is by the provider. Nobody knows whether the person has seen the
// message.
const Accepted Outcome = "accepted"

// Attempt is one try to hand a message to a provider.
type Attempt struct {
	Outcome               Outcome
	Error                 string // safe to store; empty if the message was accepted
	StartedAt, FinishedAt time.Time
}

func (a Attempt) reason() *string {
	if a.Outcome == Accepted {
		return nil
	}
	return &a.Error
}

// LogAttempt adds a try to the log, whoever holds the lease by now: the
// person may have got the message.
func (s *Store) LogAttempt(ctx context.Context, organizationID string, n Notification, a Attempt) error {
	err := s.queries.LogAttempt(ctx, gen.LogAttemptParams{
		OrganizationID: organizationID, NotificationID: n.ID, AttemptNumber: *number(n.Attempt),
		Outcome: string(a.Outcome), Error: a.reason(), StartedAt: a.StartedAt, FinishedAt: a.FinishedAt,
	})
	if err != nil {
		return fmt.Errorf("log the try to send a notification: %w", err)
	}
	return nil
}

// LogTestPage adds a test page to the log. It has no notification.
func (s *Store) LogTestPage(ctx context.Context, organizationID, userID, channel string, a Attempt) error {
	err := s.queries.LogTestAttempt(ctx, gen.LogTestAttemptParams{
		OrganizationID: organizationID, UserID: &userID, Channel: channel,
		Outcome: string(a.Outcome), Error: a.reason(), StartedAt: a.StartedAt, FinishedAt: a.FinishedAt,
	})
	if err != nil {
		return fmt.Errorf("log a test page: %w", err)
	}
	return nil
}

// UserByEmail returns ErrNotFound if nobody signs in with the address.
func (s *Store) UserByEmail(ctx context.Context, organizationID, email string) (User, error) {
	return toUser(s.queries.GetUserByEmail(ctx, gen.GetUserByEmailParams{OrganizationID: organizationID, Email: email}))
}

// Addresses returns where a channel reaches a person: linked accounts, or
// verified addresses.
func (s *Store) Addresses(ctx context.Context, organizationID, userID, channel string) ([]string, error) {
	return s.queries.ListAddresses(ctx, gen.ListAddressesParams{OrganizationID: organizationID, UserID: userID, Channel: channel})
}
