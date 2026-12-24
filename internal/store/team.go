// SPDX-License-Identifier: Apache-2.0

package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/sonphfs/excubitorhq/internal/store/gen"
)

var (
	// ErrNotFound means that the organization has no such row.
	ErrNotFound = errors.New("not found")
	// ErrNameTaken means that another row of the organization has the name.
	ErrNameTaken = errors.New("the name is taken")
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

// translate turns the errors that a caller can act on into those of this
// package.
func translate(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if e, ok := errors.AsType[*pgconn.PgError](err); ok && e.ConstraintName == "team_name_key" {
		return ErrNameTaken
	}
	return fmt.Errorf("teams: %w", err)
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
	if err != nil {
		return nil, translate(err)
	}
	teams := make([]Team, len(rows))
	for i, row := range rows {
		teams[i], _ = toTeam(row, nil)
	}
	return teams, nil
}

// RenameTeam changes the name of a team.
func (s *Store) RenameTeam(ctx context.Context, organizationID, id, name string, now time.Time) (Team, error) {
	return toTeam(s.queries.UpdateTeamName(ctx, gen.UpdateTeamNameParams{
		OrganizationID: organizationID, ID: id, Name: name, UpdatedAt: now,
	}))
}

// DeleteTeam removes a team.
func (s *Store) DeleteTeam(ctx context.Context, organizationID, id string) error {
	rows, err := s.queries.DeleteTeam(ctx, gen.DeleteTeamParams{OrganizationID: organizationID, ID: id})
	if err != nil {
		return translate(err)
	}
	if rows == 0 {
		return ErrNotFound
	}
	return nil
}
