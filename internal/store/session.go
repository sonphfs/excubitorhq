// SPDX-License-Identifier: Apache-2.0

package store

import (
	"context"
	"errors"
	"time"

	"github.com/sonphfs/excubitorhq/internal/platform/token"
	"github.com/sonphfs/excubitorhq/internal/store/gen"
)

// Identity is what a session or a token stands for.
type Identity struct {
	OrganizationID string
	UserID         string // empty for a service token
	Role           string // admin or user
	APITokenID     string // empty for a session
	Scope          string // of the token; empty for a session
}

// CreateAdmin stores a new admin who can sign in, and the organization if it
// does not exist yet: the server may not have run before.
func (s *Store) CreateAdmin(ctx context.Context, organizationID string, u User, passwordHash string, now time.Time) (User, error) {
	u.Role = "admin"
	err := s.InTx(ctx, func(tx *Store) (err error) {
		if err := tx.queries.EnsureOrganization(ctx, gen.EnsureOrganizationParams{OrganizationID: organizationID, Name: "Default", CreatedAt: now}); err != nil {
			return err
		}
		if u, err = tx.CreateUser(ctx, organizationID, u, now); err != nil {
			return err
		}
		if err := tx.SetPassword(ctx, organizationID, u.ID, passwordHash, now); err != nil {
			return err
		}
		return tx.auditCommand(ctx, organizationID, "admin create", "users/"+u.ID, now)
	})
	return u, err
}

// ResetPassword is SetPassword for a command: nobody has proven who they are.
func (s *Store) ResetPassword(ctx context.Context, organizationID, userID, hash string, now time.Time) error {
	return s.InTx(ctx, func(tx *Store) error {
		if err := tx.SetPassword(ctx, organizationID, userID, hash, now); err != nil {
			return err
		}
		return tx.auditCommand(ctx, organizationID, "admin reset-password", "users/"+userID, now)
	})
}

// Password returns the ID and the password hash of the user with an email
// address in lower case. The hash is empty if the user cannot sign in, and
// both are empty if there is no such user.
func (s *Store) Password(ctx context.Context, organizationID, email string) (userID, hash string, err error) {
	row, err := s.queries.GetPassword(ctx, gen.GetPasswordParams{OrganizationID: organizationID, Email: email})
	if err != nil {
		if err = translate(err); errors.Is(err, ErrNotFound) {
			err = nil
		}
		return "", "", err
	}
	return row.ID, orEmpty(row.PasswordHash), nil
}

// SetPassword replaces the password of a user and ends all their sessions.
func (s *Store) SetPassword(ctx context.Context, organizationID, userID, hash string, now time.Time) error {
	return s.inTx(ctx, func(q *gen.Queries) error {
		err := deleted(q.SetPassword(ctx, gen.SetPasswordParams{OrganizationID: organizationID, ID: userID, PasswordHash: &hash, UpdatedAt: now}))
		if err != nil {
			return err
		}
		return q.DeleteSessionsOfUser(ctx, gen.DeleteSessionsOfUserParams{OrganizationID: organizationID, UserID: userID})
	})
}

// CreateSession starts a session and returns its secret value, which is not
// stored. CheckedHash is the password hash that the user has just proven. If
// it is not the current one any more, the error is ErrNotFound.
func (s *Store) CreateSession(ctx context.Context, organizationID, userID, checkedHash string, now, expires time.Time) (string, error) {
	raw := token.New("")
	err := s.inTx(ctx, func(q *gen.Queries) error {
		if err := q.DeleteExpiredSessions(ctx, gen.DeleteExpiredSessionsParams{OrganizationID: organizationID, Present: now}); err != nil {
			return err
		}
		return deleted(q.InsertSession(ctx, gen.InsertSessionParams{
			OrganizationID: organizationID, ID: userID, ID_2: newID(), SessionHash: token.Hash(raw), CreatedAt: now, ExpiresAt: expires, Column7: checkedHash,
		}))
	})
	if err != nil {
		return "", err
	}
	return raw, nil
}

// UserOfSession returns who a session belongs to, or ErrNotFound if it does
// not exist or has expired.
func (s *Store) UserOfSession(ctx context.Context, raw string, now time.Time) (Identity, error) {
	row, err := s.queries.GetUserOfSession(ctx, gen.GetUserOfSessionParams{SessionHash: token.Hash(raw), Present: now})
	if err != nil {
		return Identity{}, translate(err)
	}
	return Identity{OrganizationID: row.OrganizationID, UserID: row.ID, Role: row.Role}, nil
}

// EndSession makes a session stop at once.
func (s *Store) EndSession(ctx context.Context, organizationID, raw string) error {
	err := s.queries.DeleteSession(ctx, gen.DeleteSessionParams{OrganizationID: organizationID, SessionHash: token.Hash(raw)})
	if err != nil {
		return translate(err)
	}
	return nil
}
