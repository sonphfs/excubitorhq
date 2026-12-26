// SPDX-License-Identifier: Apache-2.0

package store

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/sonphfs/excubitorhq/internal/schedule"
	"github.com/sonphfs/excubitorhq/internal/store/gen"
)

// Team owns services, schedules and escalation policies.
type Team struct {
	ID            string
	Name          string
	SharedChannel string // a chat channel; may be empty
	// Hours are the working hours, which alerts of low severity wait for.
	// They may be nil: then nothing waits.
	Hours     *schedule.Hours
	CreatedAt time.Time
	UpdatedAt time.Time
}

func toTeam(row gen.Team, err error) (Team, error) {
	if err != nil {
		return Team{}, translate(err)
	}
	hours, err := toHours(row.WorkingHours)
	if err != nil {
		return Team{}, err
	}
	return Team{ID: row.ID, Name: row.Name, SharedChannel: orEmpty(row.SharedChatChannelID), Hours: hours, CreatedAt: row.CreatedAt.UTC(), UpdatedAt: row.UpdatedAt.UTC()}, nil
}

func toHours(stored []byte) (*schedule.Hours, error) {
	if stored == nil {
		return nil, nil
	}
	var hours schedule.Hours
	if err := json.Unmarshal(stored, &hours); err != nil {
		return nil, fmt.Errorf("read the working hours of a team: %w", err)
	}
	return &hours, nil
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

// UpdateTeam lets change edit the name, the shared channel and the working
// hours of a team. It may replace Hours, but not change what is in them.
func (s *Store) UpdateTeam(ctx context.Context, organizationID, id string, now time.Time, change func(*Team)) (Team, error) {
	return update(ctx, s, change, func(q *gen.Queries) (Team, error) {
		return toTeam(q.LockTeam(ctx, gen.LockTeamParams{OrganizationID: organizationID, ID: id}))
	}, func(q *gen.Queries, v Team) (Team, error) {
		var hours []byte
		if v.Hours != nil {
			var err error
			if hours, err = json.Marshal(v.Hours); err != nil {
				return Team{}, err
			}
		}
		return toTeam(q.UpdateTeam(ctx, gen.UpdateTeamParams{
			OrganizationID: organizationID, ID: id, Name: v.Name, SharedChatChannelID: orNull(v.SharedChannel), WorkingHours: hours, UpdatedAt: now,
		}))
	})
}

// DeleteTeam removes a team.
func (s *Store) DeleteTeam(ctx context.Context, organizationID, id string) error {
	return deleted(s.queries.DeleteTeam(ctx, gen.DeleteTeamParams{OrganizationID: organizationID, ID: id}))
}

// TeamMember is a user in a team.
type TeamMember struct {
	UserID    string
	Role      string // manager or member
	CreatedAt time.Time
}

func toTeamMember(row gen.TeamMember, err error) (TeamMember, error) {
	if err != nil {
		return TeamMember{}, translate(err)
	}
	return TeamMember{UserID: row.UserID, Role: row.Role, CreatedAt: row.CreatedAt.UTC()}, nil
}

// PutTeamMember adds a user to a team, or changes the role of a member.
func (s *Store) PutTeamMember(ctx context.Context, organizationID, teamID, userID, role string, now time.Time) (TeamMember, error) {
	return toTeamMember(s.queries.PutTeamMember(ctx, gen.PutTeamMemberParams{
		OrganizationID: organizationID, TeamID: teamID, UserID: userID, Role: role, CreatedAt: now,
	}))
}

// TeamMembers returns up to limit members of a team in the order of their
// user IDs, starting after the given one.
func (s *Store) TeamMembers(ctx context.Context, organizationID, teamID, after string, limit int32) ([]TeamMember, error) {
	rows, err := s.queries.ListTeamMembers(ctx, gen.ListTeamMembersParams{
		OrganizationID: organizationID, TeamID: teamID, AfterUserID: after, MaxRows: limit,
	})
	return all(rows, err, toTeamMember)
}

// DeleteTeamMember removes a user from a team.
func (s *Store) DeleteTeamMember(ctx context.Context, organizationID, teamID, userID string) error {
	return deleted(s.queries.DeleteTeamMember(ctx, gen.DeleteTeamMemberParams{OrganizationID: organizationID, TeamID: teamID, UserID: userID}))
}
