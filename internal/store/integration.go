// SPDX-License-Identifier: Apache-2.0

package store

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/sonphfs/excubitorhq/internal/platform/token"
	"github.com/sonphfs/excubitorhq/internal/routing"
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
	return Integration{OrganizationID: row.OrganizationID, ID: row.ID, UsedToday: row.UsedToday}, nil
}

// EventBytes is what an event counts in Integration.UsedToday: about the most
// that it takes in the database. The payload counts twice, because the engine
// writes the row a second time and adds what it has read out of the payload.
// The rest is for the other columns and the indexes.
func EventBytes(payload int) int64 { return 2*int64(payload) + 1024 }

// AddUsage adds to what an integration has used on the UTC day of a time.
func (s *Store) AddUsage(ctx context.Context, i Integration, at time.Time, bytes int64) error {
	err := s.queries.AddIngestUsage(ctx, gen.AddIngestUsageParams{
		OrganizationID: i.OrganizationID, IntegrationID: i.ID, Day: pgtype.Date{Time: at.UTC().Truncate(24 * time.Hour), Valid: true}, UsedBytes: bytes,
	})
	if err != nil {
		return fmt.Errorf("count what an integration has sent: %w", err)
	}
	return nil
}

// Source is an integration as people manage it: a name for the tool that
// sends alerts, and how its payloads are read.
type Source struct {
	ID         string
	ServiceID  string // empty for the default integration
	Name       string
	SourceType string
	// MappingExpression reads the payloads instead of the source type. It may
	// be empty.
	MappingExpression string
	// PolicyID is the escalation policy that every alert follows. It may be
	// empty for the default integration, whose alerts then go to the chat of
	// the server.
	PolicyID string
	// Rules come before that policy. The first one that is met wins.
	Rules     []routing.Rule
	CreatedAt time.Time
	UpdatedAt time.Time
}

// RuleError says which rule of an integration could not be stored.
type RuleError struct {
	Index int // 0 is the first
	Err   error
}

func (e *RuleError) Error() string { return fmt.Sprintf("rule %d: %v", e.Index+1, e.Err) }

// Unwrap returns the reason, such as ErrNoPolicy.
func (e *RuleError) Unwrap() error { return e.Err }

func toSource(ctx context.Context, q *gen.Queries, organizationID string, row gen.Integration, err error) (Source, error) {
	if err != nil {
		return Source{}, translate(err)
	}
	sources, err := withRules(ctx, q, organizationID, []gen.Integration{row})
	if err != nil {
		return Source{}, err
	}
	return sources[0], nil
}

// withRules reads the rules of some integrations.
func withRules(ctx context.Context, q *gen.Queries, organizationID string, rows []gen.Integration) ([]Source, error) {
	sources, ids := make([]Source, len(rows)), make([]string, len(rows))
	for i, row := range rows {
		ids[i] = row.ID
		sources[i] = Source{
			ID: row.ID, ServiceID: orEmpty(row.ServiceID), Name: row.Name, SourceType: row.SourceType, MappingExpression: orEmpty(row.MappingExpression),
			PolicyID: orEmpty(row.EscalationPolicyID), CreatedAt: row.CreatedAt.UTC(), UpdatedAt: row.UpdatedAt.UTC(),
		}
	}
	rules, err := rulesOf(ctx, q, organizationID, ids...)
	if err != nil {
		return nil, err
	}
	for i := range sources {
		sources[i].Rules = rules[sources[i].ID]
	}
	return sources, nil
}

// rulesOf returns the rules of integrations by the ID of the integration.
func rulesOf(ctx context.Context, q *gen.Queries, organizationID string, ids ...string) (map[string][]routing.Rule, error) {
	rows, err := q.ListRoutes(ctx, gen.ListRoutesParams{OrganizationID: organizationID, IntegrationIds: ids})
	if err != nil {
		return nil, translate(err)
	}
	rules := map[string][]routing.Rule{}
	for _, row := range rows {
		rules[row.IntegrationID] = append(rules[row.IntegrationID], routing.Rule{Condition: row.Condition, PolicyID: row.EscalationPolicyID})
	}
	return rules, nil
}

func insertRules(ctx context.Context, q *gen.Queries, organizationID, id string, rules []routing.Rule) error {
	for i, rule := range rules {
		if err := q.InsertRoute(ctx, gen.InsertRouteParams{
			OrganizationID: organizationID, IntegrationID: id, Position: int32(i + 1), Condition: rule.Condition, EscalationPolicyID: rule.PolicyID,
		}); err != nil {
			return &RuleError{Index: i, Err: translate(err)}
		}
	}
	return nil
}

// CreateSource stores a new integration. It has no token yet.
func (s *Store) CreateSource(ctx context.Context, organizationID string, v Source, now time.Time) (Source, error) {
	var created Source
	err := s.inTx(ctx, func(q *gen.Queries) error {
		row, err := q.InsertIntegration(ctx, gen.InsertIntegrationParams{
			OrganizationID: organizationID, ID: newID(), ServiceID: orNull(v.ServiceID), Name: v.Name, SourceType: v.SourceType,
			MappingExpression: orNull(v.MappingExpression), EscalationPolicyID: orNull(v.PolicyID), CreatedAt: now,
		})
		if err != nil {
			return translate(err)
		}
		if err := insertRules(ctx, q, organizationID, row.ID, v.Rules); err != nil {
			return err
		}
		created, err = toSource(ctx, q, organizationID, row, nil)
		return err
	})
	return created, err
}

// Source returns one integration.
func (s *Store) Source(ctx context.Context, organizationID, id string) (Source, error) {
	row, err := s.queries.GetIntegration(ctx, gen.GetIntegrationParams{OrganizationID: organizationID, ID: id})
	return toSource(ctx, s.queries, organizationID, row, err)
}

// Sources returns up to limit integrations in the order of their names,
// starting after the given one.
func (s *Store) Sources(ctx context.Context, organizationID, after string, limit int32) ([]Source, error) {
	rows, err := s.queries.ListIntegrations(ctx, gen.ListIntegrationsParams{OrganizationID: organizationID, AfterName: after, MaxRows: limit})
	if err != nil {
		return nil, translate(err)
	}
	return withRules(ctx, s.queries, organizationID, rows)
}

// UpdateSource lets change edit the name, the service, the mapping, the
// policy and the rules of an integration. It may replace Rules, but not change
// an element.
func (s *Store) UpdateSource(ctx context.Context, organizationID, id string, now time.Time, change func(*Source)) (Source, error) {
	return update(ctx, s, change, func(q *gen.Queries) (Source, error) {
		row, err := q.LockIntegration(ctx, gen.LockIntegrationParams{OrganizationID: organizationID, ID: id})
		return toSource(ctx, q, organizationID, row, err)
	}, func(q *gen.Queries, v Source) (Source, error) {
		row, err := q.UpdateIntegration(ctx, gen.UpdateIntegrationParams{
			OrganizationID: organizationID, ID: id, ServiceID: orNull(v.ServiceID), Name: v.Name, MappingExpression: orNull(v.MappingExpression), UpdatedAt: now,
			EscalationPolicyID: orNull(v.PolicyID),
		})
		if err != nil {
			return Source{}, translate(err)
		}
		if err := q.DeleteRoutes(ctx, gen.DeleteRoutesParams{OrganizationID: organizationID, IntegrationID: id}); err != nil {
			return Source{}, translate(err)
		}
		if err := insertRules(ctx, q, organizationID, id, v.Rules); err != nil {
			return Source{}, err
		}
		return toSource(ctx, q, organizationID, row, nil)
	})
}

// DeleteSource removes an integration, its rules and its tokens. The engine still
// processes the events that it has received. The default integration is
// ErrInUse, because the server creates it again.
func (s *Store) DeleteSource(ctx context.Context, organizationID, id string, now time.Time) error {
	if id == Default.ID && organizationID == Default.OrganizationID {
		return ErrInUse
	}
	return s.inTx(ctx, func(q *gen.Queries) error {
		if err := deleted(q.DeleteIntegration(ctx, gen.DeleteIntegrationParams{OrganizationID: organizationID, ID: id, DeletedAt: &now})); err != nil {
			return err
		}
		if err := q.DeleteRoutes(ctx, gen.DeleteRoutesParams{OrganizationID: organizationID, IntegrationID: id}); err != nil {
			return translate(err)
		}
		if err := q.DeleteTokensOfIntegration(ctx, gen.DeleteTokensOfIntegrationParams{OrganizationID: organizationID, IntegrationID: id}); err != nil {
			return translate(err)
		}
		return nil
	})
}

// Token describes a token of an integration. The token itself is not kept.
type Token struct {
	ID        string
	Prefix    string
	CreatedAt time.Time
	ExpiresAt *time.Time
}

func toToken(row gen.IntegrationToken, err error) (Token, error) {
	if err != nil {
		return Token{}, translate(err)
	}
	t := Token{ID: row.ID, Prefix: row.TokenPrefix, CreatedAt: row.CreatedAt.UTC()}
	if row.ExpiresAt != nil {
		at := row.ExpiresAt.UTC()
		t.ExpiresAt = &at
	}
	return t, nil
}

// CreateToken adds a token to an integration and returns it. This is the
// only time that anyone sees it. If the others are to be replaced, they work
// for the time overlap, except the token of the environment.
func (s *Store) CreateToken(ctx context.Context, organizationID, integrationID string, now time.Time, overlap *time.Duration) (string, Token, error) {
	raw := token.New(token.Integration)
	var created Token
	err := s.inTx(ctx, func(q *gen.Queries) error {
		// The lock lets no other replacement in between.
		if _, err := q.LockIntegration(ctx, gen.LockIntegrationParams{OrganizationID: organizationID, ID: integrationID}); err != nil {
			return translate(err)
		}
		if overlap != nil {
			err := q.ExpireIntegrationTokens(ctx, gen.ExpireIntegrationTokensParams{
				OrganizationID: organizationID, IntegrationID: integrationID, Column3: now.Add(*overlap), ID: defaultTokenID,
			})
			if err != nil {
				return translate(err)
			}
		}
		var err error
		created, err = toToken(q.InsertIntegrationToken(ctx, gen.InsertIntegrationTokenParams{
			OrganizationID: organizationID, ID: newID(), IntegrationID: integrationID,
			TokenPrefix: token.Prefix(raw), TokenHash: token.Hash(raw), CreatedAt: now,
		}))
		return err
	})
	if err != nil {
		return "", Token{}, err
	}
	return raw, created, nil
}

// Tokens returns up to limit tokens of an integration in the order of their
// IDs, starting after the given one. Those that have ended are among them.
func (s *Store) Tokens(ctx context.Context, organizationID, integrationID, after string, limit int32) ([]Token, error) {
	rows, err := s.queries.ListIntegrationTokens(ctx, gen.ListIntegrationTokensParams{
		OrganizationID: organizationID, IntegrationID: integrationID, AfterID: after, MaxRows: limit,
	})
	return all(rows, err, toToken)
}

// DeleteToken makes a token stop at once. That of the environment is
// ErrInUse, because the next start would bring it back.
func (s *Store) DeleteToken(ctx context.Context, organizationID, integrationID, id string) error {
	if id == defaultTokenID && integrationID == Default.ID && organizationID == Default.OrganizationID {
		return ErrInUse
	}
	return deleted(s.queries.DeleteIntegrationToken(ctx, gen.DeleteIntegrationTokenParams{OrganizationID: organizationID, IntegrationID: integrationID, ID: id}))
}
