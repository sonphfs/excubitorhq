// SPDX-License-Identifier: Apache-2.0

package store

import (
	"context"
	"time"

	"github.com/sonphfs/excubitorhq/internal/platform/token"
	"github.com/sonphfs/excubitorhq/internal/store/gen"
)

// What an API token may do, within what its owner may do.
const (
	ScopeRead  = "read"
	ScopeWrite = "write" // and read
)

// lastUsePrecision keeps a busy token from writing its row with each request.
const lastUsePrecision = time.Minute

// APIToken describes a token of a user, or a service token, which belongs to
// the organization. The token itself is not kept.
type APIToken struct {
	ID         string
	UserID     string // empty for a service token
	Role       string // only of a service token: that of a user is read anew
	Name       string
	Scope      string
	Prefix     string
	CreatedAt  time.Time
	ExpiresAt  *time.Time // nil has no end
	LastUsedAt *time.Time // nil was never used
}

func toAPIToken(row gen.ApiToken, err error) (APIToken, error) {
	if err != nil {
		return APIToken{}, translate(err)
	}
	return APIToken{
		ID: row.ID, UserID: orEmpty(row.UserID), Role: orEmpty(row.Role), Name: row.Name, Scope: row.Scope, Prefix: row.TokenPrefix,
		CreatedAt: row.CreatedAt.UTC(), ExpiresAt: utc(row.ExpiresAt), LastUsedAt: utc(row.LastUsedAt),
	}, nil
}

// CreateAPIToken gives a user a token with the full scope and no end.
func (s *Store) CreateAPIToken(ctx context.Context, organizationID, userID, name string, now time.Time) (string, APIToken, error) {
	return s.AddAPIToken(ctx, organizationID, APIToken{UserID: userID, Name: name, Scope: ScopeWrite}, now)
}

// AddAPIToken stores a token as t describes it and returns the raw value.
// This is the only time that anyone sees it.
func (s *Store) AddAPIToken(ctx context.Context, organizationID string, t APIToken, now time.Time) (string, APIToken, error) {
	raw := token.New(token.API)
	created, err := toAPIToken(s.queries.InsertAPIToken(ctx, gen.InsertAPITokenParams{
		OrganizationID: organizationID, ID: newID(), UserID: orNull(t.UserID), Role: orNull(t.Role), Name: t.Name, Scope: t.Scope,
		TokenPrefix: token.Prefix(raw), TokenHash: token.Hash(raw), CreatedAt: now, ExpiresAt: t.ExpiresAt,
	}))
	if err != nil {
		return "", APIToken{}, err
	}
	return raw, created, nil
}

// APITokens returns up to limit tokens of a user in the order of their IDs,
// starting after the given one.
func (s *Store) APITokens(ctx context.Context, organizationID, userID, after string, limit int32) ([]APIToken, error) {
	rows, err := s.queries.ListAPITokens(ctx, gen.ListAPITokensParams{OrganizationID: organizationID, UserID: userID, AfterID: after, MaxRows: limit})
	return all(rows, err, toAPIToken)
}

// ServiceTokens is APITokens for those that belong to no user.
func (s *Store) ServiceTokens(ctx context.Context, organizationID, after string, limit int32) ([]APIToken, error) {
	rows, err := s.queries.ListServiceTokens(ctx, gen.ListServiceTokensParams{OrganizationID: organizationID, AfterID: after, MaxRows: limit})
	return all(rows, err, toAPIToken)
}

// DeleteAPIToken makes a token of a user stop at once.
func (s *Store) DeleteAPIToken(ctx context.Context, organizationID, userID, id string) error {
	return deleted(s.queries.DeleteAPIToken(ctx, gen.DeleteAPITokenParams{OrganizationID: organizationID, UserID: userID, ID: id}))
}

// DeleteServiceToken makes a service token stop at once.
func (s *Store) DeleteServiceToken(ctx context.Context, organizationID, id string) error {
	return deleted(s.queries.DeleteServiceToken(ctx, gen.DeleteServiceTokenParams{OrganizationID: organizationID, ID: id}))
}

// UserOfAPIToken returns who a token stands for and notes that it was used.
// The error is ErrNotFound if it does not exist or has expired.
func (s *Store) UserOfAPIToken(ctx context.Context, raw string, now time.Time) (Identity, error) {
	row, err := s.queries.GetUserOfAPIToken(ctx, gen.GetUserOfAPITokenParams{TokenHash: token.Hash(raw), Present: now})
	if err != nil {
		return Identity{}, translate(err)
	}
	if before := now.Add(-lastUsePrecision); row.LastUsedAt == nil || !row.LastUsedAt.After(before) {
		if err := s.queries.TouchAPIToken(ctx, gen.TouchAPITokenParams{OrganizationID: row.OrganizationID, ID: row.ID, LastUsedAt: &now, LastUsedAt_2: &before}); err != nil {
			return Identity{}, translate(err)
		}
	}
	return Identity{OrganizationID: row.OrganizationID, UserID: orEmpty(row.UserID), Role: row.Role, APITokenID: row.ID, Scope: row.Scope}, nil
}
