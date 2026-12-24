// SPDX-License-Identifier: Apache-2.0

package store

import (
	"context"
	"time"

	"github.com/sonphfs/excubitorhq/internal/store/gen"
)

// Team owns services, schedules and escalation policies.
type Team struct {
	ID        string
	Name      string
	CreatedAt time.Time
	UpdatedAt time.Time
}

func toTeam(row gen.Team, err error) (Team, error) {
	if err != nil {
		return Team{}, translate(err)
	}
	return Team{ID: row.ID, Name: row.Name, CreatedAt: row.CreatedAt.UTC(), UpdatedAt: row.UpdatedAt.UTC()}, nil
}

// CreateTeam stores a new team.
func (s *Store) CreateTeam(ctx context.Context, organizationID, name string, now time.Time) (Team, error) {
	return toTeam(s.queries.InsertTeam(ctx, gen.InsertTeamParams{
		OrganizationID: organizationID, ID: newID(), Name: name, CreatedAt: now,
	}))
}

// Team returns one team.
func (s *Store) Team(ctx context.Context, organizationID, id string) (Team, error) {
	return toTeam(s.queries.GetTeam(ctx, gen.GetTeamParams{OrganizationID: organizationID, ID: id}))
}

// Teams returns up to limit teams in the order of their names, starting
// after the given name. An empty name starts at the beginning.
func (s *Store) Teams(ctx context.Context, organizationID, after string, limit int32) ([]Team, error) {
	rows, err := s.queries.ListTeams(ctx, gen.ListTeamsParams{OrganizationID: organizationID, AfterName: after, MaxRows: limit})
	return all(rows, err, toTeam)
}

// RenameTeam changes the name of a team.
func (s *Store) RenameTeam(ctx context.Context, organizationID, id, name string, now time.Time) (Team, error) {
	return toTeam(s.queries.UpdateTeamName(ctx, gen.UpdateTeamNameParams{
		OrganizationID: organizationID, ID: id, Name: name, UpdatedAt: now,
	}))
}

// DeleteTeam removes a team.
func (s *Store) DeleteTeam(ctx context.Context, organizationID, id string) error {
	return deleted(s.queries.DeleteTeam(ctx, gen.DeleteTeamParams{OrganizationID: organizationID, ID: id}))
}
