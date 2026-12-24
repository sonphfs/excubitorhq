// SPDX-License-Identifier: Apache-2.0

package httpapi_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/sonphfs/excubitorhq/internal/apiclient"
	"github.com/sonphfs/excubitorhq/internal/httpapi/gen"
)

var (
	teamID = uuid.MustParse("0198c5d2-0000-7000-8000-000000000001")
	at     = time.Date(2027, 1, 4, 9, 0, 0, 123456000, time.UTC)
	team   = gen.Team{Id: teamID, Name: "Café ☕ <b>\"1\"</b>", CreatedAt: at, UpdatedAt: at.Add(time.Hour)}
)

func ptr[T any](v T) *T { return &v }

// echo answers with fixed values and keeps the last request. The operations
// on teams have every construct, so it has no others.
type echo struct {
	gen.StrictServerInterface
	got any
}

func (e *echo) ListTeams(_ context.Context, r gen.ListTeamsRequestObject) (gen.ListTeamsResponseObject, error) {
	e.got = r
	if r.Params.Cursor == nil {
		return gen.ListTeams200JSONResponse{Items: []gen.Team{}}, nil
	}
	return gen.ListTeams200JSONResponse{Items: []gen.Team{team, team}, NextCursor: ptr("next")}, nil
}

func (e *echo) CreateTeam(_ context.Context, r gen.CreateTeamRequestObject) (gen.CreateTeamResponseObject, error) {
	e.got = r
	return gen.CreateTeam201JSONResponse{Body: team, Headers: gen.CreateTeam201ResponseHeaders{Location: ptr("/v1/teams/x")}}, nil
}

func (e *echo) GetTeam(_ context.Context, r gen.GetTeamRequestObject) (gen.GetTeamResponseObject, error) {
	e.got = r
	return gen.GetTeam503ApplicationProblemPlusJSONResponse{ServiceUnavailableApplicationProblemPlusJSONResponse: gen.ServiceUnavailableApplicationProblemPlusJSONResponse{
		Body:    gen.Problem{Type: "about:blank", Title: "Service Unavailable", Status: 503},
		Headers: gen.ServiceUnavailableResponseHeaders{RetryAfter: ptr(int32(5))},
	}}, nil
}

func (e *echo) UpdateTeam(_ context.Context, r gen.UpdateTeamRequestObject) (gen.UpdateTeamResponseObject, error) {
	e.got = r
	return gen.UpdateTeam422ApplicationProblemPlusJSONResponse{UnprocessableContentApplicationProblemPlusJSONResponse: gen.UnprocessableContentApplicationProblemPlusJSONResponse{
		Type: "about:blank", Title: "Unprocessable Content", Status: 422, Detail: ptr("d"), Instance: ptr("i"), Code: ptr("c"),
		RequestId: ptr("r"), Errors: &[]gen.FieldError{{Pointer: "/name", Detail: "too long"}},
	}}, nil
}

func (e *echo) DeleteTeam(_ context.Context, r gen.DeleteTeamRequestObject) (gen.DeleteTeamResponseObject, error) {
	e.got = r
	return gen.DeleteTeam204Response{}, nil
}

// The generated server and the generated client must agree on every
// construct that the spec may use.
func TestClientAndServerExchangeEveryConstruct(t *testing.T) {
	server := &echo{}
	web := httptest.NewServer(gen.HandlerWithOptions(gen.NewStrictHandler(server, nil), gen.ChiServerOptions{BaseURL: "/v1"}))
	defer web.Close()
	client, err := apiclient.NewClientWithResponses(web.URL + "/v1")
	if err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	check := func(what string, got, want any) {
		t.Helper()
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s = %#v, want %#v", what, got, want)
		}
	}
	wantTeam := apiclient.Team{Id: team.Id, Name: team.Name, CreatedAt: team.CreatedAt, UpdatedAt: team.UpdatedAt}

	list, err := client.ListTeamsWithResponse(ctx, &apiclient.ListTeamsParams{Cursor: ptr("a+b/c=&d"), Limit: ptr(int32(200))})
	if err != nil {
		t.Fatal(err)
	}
	check("query", server.got, gen.ListTeamsRequestObject{Params: gen.ListTeamsParams{Cursor: ptr("a+b/c=&d"), Limit: ptr(int32(200))}})
	check("page", list.JSON200, &apiclient.TeamList{Items: []apiclient.Team{wantTeam, wantTeam}, NextCursor: ptr("next")})

	list, err = client.ListTeamsWithResponse(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	check("empty query", server.got, gen.ListTeamsRequestObject{})
	check("empty page", string(list.Body), "{\"items\":[]}\n")

	created, err := client.CreateTeamWithResponse(ctx, &apiclient.CreateTeamParams{IdempotencyKey: ptr("k, 1")}, apiclient.TeamCreate{Name: team.Name})
	if err != nil {
		t.Fatal(err)
	}
	check("header and body", server.got, gen.CreateTeamRequestObject{
		Params: gen.CreateTeamParams{IdempotencyKey: ptr("k, 1")}, Body: &gen.TeamCreate{Name: team.Name},
	})
	check("created", created.JSON201, &wantTeam)
	check("location", created.HTTPResponse.Header.Get("Location"), "/v1/teams/x")

	unavailable, err := client.GetTeamWithResponse(ctx, teamID)
	if err != nil {
		t.Fatal(err)
	}
	check("path", server.got, gen.GetTeamRequestObject{TeamId: teamID})
	check("problem type", unavailable.HTTPResponse.Header.Get("Content-Type"), "application/problem+json")
	check("problem", unavailable.ApplicationproblemJSON503, &apiclient.ServiceUnavailable{Type: "about:blank", Title: "Service Unavailable", Status: 503})
	check("retry", unavailable.Headers503.RetryAfter, ptr(int32(5)))

	invalid, err := client.UpdateTeamWithResponse(ctx, teamID, nil, apiclient.TeamUpdate{})
	if err != nil {
		t.Fatal(err)
	}
	check("missing field", server.got, gen.UpdateTeamRequestObject{TeamId: teamID, Body: &gen.TeamUpdate{}})
	check("nested problem", invalid.ApplicationproblemJSON422, &apiclient.UnprocessableContent{
		Type: "about:blank", Title: "Unprocessable Content", Status: 422, Detail: ptr("d"), Instance: ptr("i"), Code: ptr("c"),
		RequestId: ptr("r"), Errors: &[]apiclient.FieldError{{Pointer: "/name", Detail: "too long"}},
	})

	deleted, err := client.DeleteTeamWithResponse(ctx, teamID)
	if err != nil {
		t.Fatal(err)
	}
	check("deleted", deleted.StatusCode(), http.StatusNoContent)
}
