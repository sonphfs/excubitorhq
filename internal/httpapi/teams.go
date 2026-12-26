// SPDX-License-Identifier: Apache-2.0

package httpapi

import (
	"context"
	"errors"
	"net/http"

	"github.com/google/uuid"

	"github.com/sonphfs/excubitorhq/internal/httpapi/gen"
	"github.com/sonphfs/excubitorhq/internal/schedule"
	"github.com/sonphfs/excubitorhq/internal/store"
)

const maxTeamName = 100

func toTeam(t store.Team) gen.Team {
	team := gen.Team{Id: uuid.MustParse(t.ID), Name: t.Name, SharedChatChannelId: optionalID(t.SharedChannel), CreatedAt: t.CreatedAt, UpdatedAt: t.UpdatedAt}
	if t.Hours != nil {
		team.WorkingHours = &gen.WorkingHours{TimeZone: t.Hours.TimeZone, TimeWindows: toWindows(t.Hours.Windows)}
	}
	return team
}

func (f *fields) workingHours(pointer string, h gen.WorkingHours) *schedule.Hours {
	f.zone(pointer+"/time_zone", h.TimeZone)
	return &schedule.Hours{TimeZone: h.TimeZone, Windows: f.windows(pointer+"/time_windows", h.TimeWindows)}
}

func teamError(ctx context.Context, err error) error {
	switch {
	case errors.Is(err, store.ErrNotFound):
		return newProblem(ctx, http.StatusNotFound, "not_found", "This team does not exist.")
	case errors.Is(err, store.ErrTaken):
		return newProblem(ctx, http.StatusConflict, "name_taken", "Another team has this name.")
	case errors.Is(err, store.ErrInUse):
		return newProblem(ctx, http.StatusConflict, "in_use", "The team still owns a service, a schedule or an escalation policy, or a policy pages it.")
	case errors.Is(err, store.ErrNoReference):
		return (&fields{{Pointer: "/shared_chat_channel_id", Detail: "is not a chat channel of the organization"}}).problem(ctx)
	}
	return err
}

func (a *api) ListTeams(ctx context.Context, r gen.ListTeamsRequestObject) (gen.ListTeamsResponseObject, error) {
	items, next, err := list(ctx, r.Params.Cursor, r.Params.Limit, toTeam, func(after string, limit int32) ([]store.Team, error) {
		return a.Store.Teams(ctx, callerOf(ctx).OrganizationID, after, limit)
	}, func(t store.Team) string { return t.Name })
	if err != nil {
		return nil, err
	}
	return gen.ListTeams200JSONResponse{Items: items, NextCursor: next}, nil
}

func (a *api) CreateTeam(ctx context.Context, r gen.CreateTeamRequestObject) (gen.CreateTeamResponseObject, error) {
	var f fields
	f.text("/name", r.Body.Name, maxTeamName)
	if err := f.problem(ctx); err != nil {
		return nil, err
	}
	team, err := once(ctx, a, r.Params.IdempotencyKey, "createTeam", "", r.Body, func(s *store.Store) (gen.Team, error) {
		return result(ctx, toTeam, teamError)(s.CreateTeam(ctx, callerOf(ctx).OrganizationID, r.Body.Name, a.Clock.Now()))
	})
	if err != nil {
		return nil, err
	}
	location := baseURL + "/teams/" + team.Id.String()
	return gen.CreateTeam201JSONResponse{Body: team, Headers: gen.CreateTeam201ResponseHeaders{Location: &location}}, nil
}

func (a *api) GetTeam(ctx context.Context, r gen.GetTeamRequestObject) (gen.GetTeamResponseObject, error) {
	team, err := result(ctx, toTeam, teamError)(a.Store.Team(ctx, callerOf(ctx).OrganizationID, r.TeamId.String()))
	if err != nil {
		return nil, err
	}
	return gen.GetTeam200JSONResponse(team), nil
}

func (a *api) UpdateTeam(ctx context.Context, r gen.UpdateTeamRequestObject) (gen.UpdateTeamResponseObject, error) {
	var f fields
	if r.Body.Name != nil {
		f.text("/name", *r.Body.Name, maxTeamName)
	}
	if shared := r.Body.SharedChatChannelId; shared != nil && *shared != "" {
		channel, err := uuid.Parse(*shared)
		if err != nil {
			f.add("/shared_chat_channel_id", "must be an identifier or empty")
		}
		r.Body.SharedChatChannelId = new(channel.String())
	}
	var hours *schedule.Hours // nil also to remove them
	if h := r.Body.WorkingHours; h != nil && len(h.TimeWindows) > 0 {
		hours = f.workingHours("/working_hours", *h)
	}
	if err := f.problem(ctx); err != nil {
		return nil, err
	}
	id := r.TeamId.String()
	team, err := once(ctx, a, r.Params.IdempotencyKey, "updateTeam", id, r.Body, func(s *store.Store) (gen.Team, error) {
		return result(ctx, toTeam, teamError)(s.UpdateTeam(ctx, callerOf(ctx).OrganizationID, id, a.Clock.Now(), func(v *store.Team) {
			set(&v.Name, r.Body.Name)
			set(&v.SharedChannel, r.Body.SharedChatChannelId)
			if r.Body.WorkingHours != nil {
				v.Hours = hours
			}
		}))
	})
	if err != nil {
		return nil, err
	}
	return gen.UpdateTeam200JSONResponse(team), nil
}

func (a *api) DeleteTeam(ctx context.Context, r gen.DeleteTeamRequestObject) (gen.DeleteTeamResponseObject, error) {
	if err := a.Store.DeleteTeam(ctx, callerOf(ctx).OrganizationID, r.TeamId.String()); err != nil {
		return nil, teamError(ctx, err)
	}
	return gen.DeleteTeam204Response{}, nil
}

func toTeamMember(m store.TeamMember) gen.TeamMember {
	return gen.TeamMember{UserId: uuid.MustParse(m.UserID), Role: gen.TeamMemberRole(m.Role), CreatedAt: m.CreatedAt}
}

func teamMemberError(ctx context.Context, err error) error {
	if errors.Is(err, store.ErrNotFound) || errors.Is(err, store.ErrNoReference) {
		return newProblem(ctx, http.StatusNotFound, "not_found", "This team, user or member does not exist.")
	}
	return err
}

func (a *api) ListTeamMembers(ctx context.Context, r gen.ListTeamMembersRequestObject) (gen.ListTeamMembersResponseObject, error) {
	organization, id := callerOf(ctx).OrganizationID, r.TeamId.String()
	if _, err := a.Store.Team(ctx, organization, id); err != nil {
		return nil, teamError(ctx, err)
	}
	items, next, err := list(ctx, r.Params.Cursor, r.Params.Limit, toTeamMember, func(after string, limit int32) ([]store.TeamMember, error) {
		return a.Store.TeamMembers(ctx, organization, id, after, limit)
	}, func(m store.TeamMember) string { return m.UserID })
	if err != nil {
		return nil, err
	}
	return gen.ListTeamMembers200JSONResponse{Items: items, NextCursor: next}, nil
}

func (a *api) PutTeamMember(ctx context.Context, r gen.PutTeamMemberRequestObject) (gen.PutTeamMemberResponseObject, error) {
	if !r.Body.Role.Valid() {
		return nil, (&fields{{Pointer: "/role", Detail: "must be manager or member"}}).problem(ctx)
	}
	member, err := result(ctx, toTeamMember, teamMemberError)(a.Store.PutTeamMember(
		ctx, callerOf(ctx).OrganizationID, r.TeamId.String(), r.UserId.String(), string(r.Body.Role), a.Clock.Now()))
	if err != nil {
		return nil, err
	}
	return gen.PutTeamMember200JSONResponse(member), nil
}

func (a *api) DeleteTeamMember(ctx context.Context, r gen.DeleteTeamMemberRequestObject) (gen.DeleteTeamMemberResponseObject, error) {
	if err := a.Store.DeleteTeamMember(ctx, callerOf(ctx).OrganizationID, r.TeamId.String(), r.UserId.String()); err != nil {
		return nil, teamMemberError(ctx, err)
	}
	return gen.DeleteTeamMember204Response{}, nil
}
