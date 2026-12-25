// SPDX-License-Identifier: Apache-2.0

package store

import (
	"context"
	"time"

	"github.com/sonphfs/excubitorhq/internal/platform/token"
	"github.com/sonphfs/excubitorhq/internal/store/gen"
)

// defaultTokenID is the token from the environment of the server. It is one
// row, so a new value replaces the old one.
const defaultTokenID = "00000000-0000-4000-8000-000000000003"

// SetDefaultToken makes raw the token of the default integration that the
// operator configures.
func (s *Store) SetDefaultToken(ctx context.Context, raw string, now time.Time) error {
	err := s.queries.SetIntegrationToken(ctx, gen.SetIntegrationTokenParams{
		OrganizationID: Default.OrganizationID, ID: defaultTokenID, IntegrationID: Default.ID,
		TokenPrefix: "environment", TokenHash: token.Hash(raw), CreatedAt: now,
	})
	if err != nil {
		return translate(err)
	}
	return nil
}

// IntegrationOfToken returns the integration that a token belongs to. The
// error is ErrNotFound if the token does not work, or not any more.
func (s *Store) IntegrationOfToken(ctx context.Context, raw string, now time.Time) (Integration, error) {
	row, err := s.queries.GetIntegrationOfToken(ctx, gen.GetIntegrationOfTokenParams{TokenHash: token.Hash(raw), Present: now})
	if err != nil {
		return Integration{}, translate(err)
	}
	return Integration{OrganizationID: row.OrganizationID, ID: row.ID}, nil
}
