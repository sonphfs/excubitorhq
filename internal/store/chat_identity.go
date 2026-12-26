// SPDX-License-Identifier: Apache-2.0

package store

import (
	"context"
	"time"

	"github.com/sonphfs/excubitorhq/internal/platform/token"
	"github.com/sonphfs/excubitorhq/internal/store/gen"
)

// ChatAccount is an account of a person at a chat provider.
type ChatAccount struct {
	Provider string // telegram or slack
	ID       string // what the provider calls the person, for ever
	Username string // for display only; may be empty
}

// CreateLinkCode makes a code with which a chat account can be linked to the
// user until expires. An earlier code of the user stops working. The code
// itself is not kept.
func (s *Store) CreateLinkCode(ctx context.Context, organizationID, userID, provider string, now, expires time.Time) (string, error) {
	raw := token.New("")
	err := s.queries.SaveLinkCode(ctx, gen.SaveLinkCodeParams{
		OrganizationID: organizationID, UserID: userID, Provider: provider, CodeHash: token.Hash(raw), CreatedAt: now, ExpiresAt: expires,
	})
	if err != nil {
		return "", translate(err)
	}
	return raw, nil
}

// LinkChatAccount uses up a code and links the account to the user that the
// code was made for. The account can be paged from now on. The error is
// ErrNotFound if the code does not exist, has expired or was used before.
func (s *Store) LinkChatAccount(ctx context.Context, organizationID, code string, account ChatAccount, now time.Time) (User, error) {
	var u User
	err := s.InTx(ctx, func(tx *Store) error {
		userID, err := tx.queries.TakeLinkCode(ctx, gen.TakeLinkCodeParams{
			OrganizationID: organizationID, Provider: account.Provider, CodeHash: token.Hash(code), Present: now,
		})
		if err != nil {
			return translate(err)
		}
		identityID := newID()
		var username *string
		if account.Username != "" {
			username = &account.Username
		}
		err = tx.queries.InsertChatIdentity(ctx, gen.InsertChatIdentityParams{
			OrganizationID: organizationID, ID: identityID, UserID: userID, Provider: account.Provider,
			ExternalUserID: account.ID, ExternalUsername: username, LinkedAt: now,
		})
		if err != nil {
			return translate(err)
		}
		err = tx.queries.InsertChatMethod(ctx, gen.InsertChatMethodParams{
			OrganizationID: organizationID, ID: newID(), UserID: userID, Type: account.Provider, ChatIdentityID: &identityID, CreatedAt: now,
		})
		if err != nil {
			return translate(err)
		}
		u, err = tx.User(ctx, organizationID, userID)
		return err
	})
	return u, err
}

// UserOfChatAccount returns the user that an account is linked to, or
// ErrNotFound.
func (s *Store) UserOfChatAccount(ctx context.Context, organizationID, provider, accountID string) (User, error) {
	return toUser(s.queries.GetUserOfChatAccount(ctx, gen.GetUserOfChatAccountParams{OrganizationID: organizationID, Provider: provider, ExternalUserID: accountID}))
}

// UnlinkChatAccount ends the link of an account. From now on it is not paged,
// and what it sends counts as coming from a stranger.
func (s *Store) UnlinkChatAccount(ctx context.Context, organizationID, provider, accountID string, now time.Time) error {
	return s.inTx(ctx, func(q *gen.Queries) error {
		id, err := q.UnlinkChatAccount(ctx, gen.UnlinkChatAccountParams{
			OrganizationID: organizationID, Provider: provider, ExternalUserID: accountID, UnlinkedAt: &now,
		})
		if err != nil {
			return translate(err)
		}
		return q.DeleteMethodOfChatIdentity(ctx, gen.DeleteMethodOfChatIdentityParams{OrganizationID: organizationID, ChatIdentityID: &id})
	})
}
