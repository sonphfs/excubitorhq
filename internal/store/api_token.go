// SPDX-License-Identifier: Apache-2.0

package store

import (
	"context"
	"time"

	"github.com/sonphfs/excubitorhq/internal/platform/token"
	"github.com/sonphfs/excubitorhq/internal/store/gen"
)

// APIToken describes a token of a user. The token itself is not kept.
type APIToken struct {
	ID        string
	Name      string
	Prefix    string
	CreatedAt time.Time
}

func toAPIToken(row gen.ApiToken, err error) (APIToken, error) {
	if err != nil {
		return APIToken{}, translate(err)
	}
	return APIToken{ID: row.ID, Name: row.Name, Prefix: row.TokenPrefix, CreatedAt: row.CreatedAt.UTC()}, nil
}

// CreateAPIToken adds a token to a user and returns it. This is the only
// time that anyone sees it.
func (s *Store) CreateAPIToken(ctx context.Context, organizationID, userID, name string, now time.Time) (string, APIToken, error) {
	raw := token.New(token.API)
	created, err := toAPIToken(s.queries.InsertAPIToken(ctx, gen.InsertAPITokenParams{
		OrganizationID: organizationID, ID: newID(), UserID: userID, Name: name,
		TokenPrefix: token.Prefix(raw), TokenHash: token.Hash(raw), CreatedAt: now,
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

// DeleteAPIToken makes a token of a user stop at once.
func (s *Store) DeleteAPIToken(ctx context.Context, organizationID, userID, id string) error {
	return deleted(s.queries.DeleteAPIToken(ctx, gen.DeleteAPITokenParams{OrganizationID: organizationID, UserID: userID, ID: id}))
}

// UserOfAPIToken returns who a token belongs to, or ErrNotFound.
func (s *Store) UserOfAPIToken(ctx context.Context, raw string) (Identity, error) {
	row, err := s.queries.GetUserOfAPIToken(ctx, token.Hash(raw))
	if err != nil {
		return Identity{}, translate(err)
	}
	return Identity{OrganizationID: row.OrganizationID, UserID: row.ID, Role: row.Role, APITokenID: row.TokenID}, nil
}
