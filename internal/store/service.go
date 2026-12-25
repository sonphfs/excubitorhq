// SPDX-License-Identifier: Apache-2.0

package store

import (
	"context"
	"time"

	"github.com/sonphfs/excubitorhq/internal/store/gen"
)

// Service is something that alerts are about. It belongs to one team.
type Service struct {
	ID         string
	TeamID     string
	Name       string
	Tier       string // may be empty
	RunbookURL string // may be empty
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

func toService(row gen.Service, err error) (Service, error) {
	if err != nil {
		return Service{}, translate(err)
	}
	return Service{
		ID: row.ID, TeamID: row.TeamID, Name: row.Name, Tier: orEmpty(row.Tier), RunbookURL: orEmpty(row.RunbookUrl),
		CreatedAt: row.CreatedAt.UTC(), UpdatedAt: row.UpdatedAt.UTC(),
	}, nil
}

// CreateService stores a new service. The ID and the times of v are not used.
func (s *Store) CreateService(ctx context.Context, organizationID string, v Service, now time.Time) (Service, error) {
	return toService(s.queries.InsertService(ctx, gen.InsertServiceParams{
		OrganizationID: organizationID, ID: newID(), TeamID: v.TeamID, Name: v.Name,
		Tier: orNull(v.Tier), RunbookUrl: orNull(v.RunbookURL), CreatedAt: now,
	}))
}

// Service returns one service.
func (s *Store) Service(ctx context.Context, organizationID, id string) (Service, error) {
	return toService(s.queries.GetService(ctx, gen.GetServiceParams{OrganizationID: organizationID, ID: id}))
}

// Services returns up to limit services in the order of their names,
// starting after the given one.
func (s *Store) Services(ctx context.Context, organizationID, after string, limit int32) ([]Service, error) {
	rows, err := s.queries.ListServices(ctx, gen.ListServicesParams{OrganizationID: organizationID, AfterName: after, MaxRows: limit})
	return all(rows, err, toService)
}

// UpdateService lets change edit a service and stores the result.
func (s *Store) UpdateService(ctx context.Context, organizationID, id string, now time.Time, change func(*Service)) (Service, error) {
	return update(ctx, s, change, func(q *gen.Queries) (Service, error) {
		return toService(q.LockService(ctx, gen.LockServiceParams{OrganizationID: organizationID, ID: id}))
	}, func(q *gen.Queries, v Service) (Service, error) {
		return toService(q.UpdateService(ctx, gen.UpdateServiceParams{
			OrganizationID: organizationID, ID: id, TeamID: v.TeamID, Name: v.Name,
			Tier: orNull(v.Tier), RunbookUrl: orNull(v.RunbookURL), UpdatedAt: now,
		}))
	})
}

// DeleteService removes a service.
func (s *Store) DeleteService(ctx context.Context, organizationID, id string) error {
	return deleted(s.queries.DeleteService(ctx, gen.DeleteServiceParams{OrganizationID: organizationID, ID: id}))
}
