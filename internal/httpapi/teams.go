// SPDX-License-Identifier: Apache-2.0

package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/sonphfs/excubitorhq/internal/httpapi/gen"
	"github.com/sonphfs/excubitorhq/internal/store"
)

const maxTeamName = 100

// printable reports whether text has no control characters. PostgreSQL
// refuses one of them, the zero byte.
func printable(text string) bool { return !strings.ContainsFunc(text, unicode.IsControl) }

func checkTeamName(ctx context.Context, name string) error {
	var detail string
	switch {
	case strings.TrimSpace(name) == "":
		detail = "must not be empty"
	case utf8.RuneCountInString(name) > maxTeamName:
		detail = "must have at most 100 characters"
	case !printable(name):
		detail = "must not contain control characters"
	default:
		return nil
	}
	return newProblem(ctx, http.StatusUnprocessableEntity, "invalid_field", "A field is not valid.", gen.FieldError{Pointer: "/name", Detail: detail})
}

func toAPI(t store.Team) (gen.Team, error) {
	id, err := uuid.Parse(t.ID)
	return gen.Team{Id: id, Name: t.Name, CreatedAt: t.CreatedAt, UpdatedAt: t.UpdatedAt}, err
}

// teamResult turns what the store returns into an answer.
func teamResult(ctx context.Context, t store.Team, err error) (gen.Team, error) {
	switch {
	case errors.Is(err, store.ErrNotFound):
		return gen.Team{}, newProblem(ctx, http.StatusNotFound, "not_found", "This team does not exist.")
	case errors.Is(err, store.ErrNameTaken):
		return gen.Team{}, newProblem(ctx, http.StatusConflict, "name_taken", "Another team has this name.")
	case err != nil:
		return gen.Team{}, err
	}
	return toAPI(t)
}

func (a *api) ListTeams(ctx context.Context, r gen.ListTeamsRequestObject) (gen.ListTeamsResponseObject, error) {
	start, limit, err := readPage(ctx, r.Params.Cursor, r.Params.Limit)
	if err != nil {
		return nil, err
	}
	// One more than asked for shows whether there is another page.
	teams, err := a.Store.Teams(ctx, callerOf(ctx).OrganizationID, start.After, limit+1)
	if err != nil {
		return nil, err
	}
	page := gen.ListTeams200JSONResponse{Items: []gen.Team{}}
	if len(teams) > int(limit) {
		teams = teams[:limit]
		page.NextCursor = position{After: teams[limit-1].Name}.cursor()
	}
	for _, t := range teams {
		item, err := toAPI(t)
		if err != nil {
			return nil, err
		}
		page.Items = append(page.Items, item)
	}
	return page, nil
}

func (a *api) CreateTeam(ctx context.Context, r gen.CreateTeamRequestObject) (gen.CreateTeamResponseObject, error) {
	if err := checkTeamName(ctx, r.Body.Name); err != nil {
		return nil, err
	}
	team, err := once(ctx, a, r.Params.IdempotencyKey, "createTeam", "", r.Body, func(s *store.Store) (gen.Team, error) {
		t, err := s.CreateTeam(ctx, callerOf(ctx).OrganizationID, r.Body.Name, a.Clock.Now())
		return teamResult(ctx, t, err)
	})
	if err != nil {
		return nil, err
	}
	location := baseURL + "/teams/" + team.Id.String()
	return gen.CreateTeam201JSONResponse{Body: team, Headers: gen.CreateTeam201ResponseHeaders{Location: &location}}, nil
}

func (a *api) GetTeam(ctx context.Context, r gen.GetTeamRequestObject) (gen.GetTeamResponseObject, error) {
	t, err := a.Store.Team(ctx, callerOf(ctx).OrganizationID, r.TeamId.String())
	team, err := teamResult(ctx, t, err)
	if err != nil {
		return nil, err
	}
	return gen.GetTeam200JSONResponse(team), nil
}

func (a *api) UpdateTeam(ctx context.Context, r gen.UpdateTeamRequestObject) (gen.UpdateTeamResponseObject, error) {
	if r.Body.Name != nil {
		if err := checkTeamName(ctx, *r.Body.Name); err != nil {
			return nil, err
		}
	}
	id := r.TeamId.String()
	team, err := once(ctx, a, r.Params.IdempotencyKey, "updateTeam", id, r.Body, func(s *store.Store) (gen.Team, error) {
		organization := callerOf(ctx).OrganizationID
		if r.Body.Name == nil { // nothing to change
			t, err := s.Team(ctx, organization, id)
			return teamResult(ctx, t, err)
		}
		t, err := s.RenameTeam(ctx, organization, id, *r.Body.Name, a.Clock.Now())
		return teamResult(ctx, t, err)
	})
	if err != nil {
		return nil, err
	}
	return gen.UpdateTeam200JSONResponse(team), nil
}

func (a *api) DeleteTeam(ctx context.Context, r gen.DeleteTeamRequestObject) (gen.DeleteTeamResponseObject, error) {
	err := a.Store.DeleteTeam(ctx, callerOf(ctx).OrganizationID, r.TeamId.String())
	if _, err := teamResult(ctx, store.Team{ID: r.TeamId.String()}, err); err != nil {
		return nil, err
	}
	return gen.DeleteTeam204Response{}, nil
}
