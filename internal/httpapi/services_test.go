// SPDX-License-Identifier: Apache-2.0

package httpapi_test

import (
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/sonphfs/excubitorhq/internal/apiclient"
)

// The first criterion of EXC-176: everything a team needs can be created
// through the API.
//
// AC-B1-01.
func TestCompleteTeamWithAService(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ann := f.client(t, "ann")
	ctx := t.Context()
	team := create(t, ann, "Payments", nil).JSON201
	lead, member := createUser(t, ann, "lead@example.com"), createUser(t, ann, "member@example.com")
	put := func(user uuid.UUID, role apiclient.TeamMemberPutRole) *apiclient.PutTeamMemberResponse {
		return must(ann.PutTeamMemberWithResponse(ctx, team.Id, user, apiclient.TeamMemberPut{Role: role}))
	}
	same(t, "member", put(member.Id, "member").JSON200, &apiclient.TeamMember{UserId: member.Id, Role: "member", CreatedAt: at})
	put(lead.Id, "member")
	f.clock.Advance(time.Hour)
	same(t, "a new role keeps the date", put(lead.Id, "manager").JSON200, &apiclient.TeamMember{UserId: lead.Id, Role: "manager", CreatedAt: at})
	roles := func() map[uuid.UUID]apiclient.TeamMemberRole {
		got := map[uuid.UUID]apiclient.TeamMemberRole{}
		params := apiclient.ListTeamMembersParams{Limit: ptr(int32(1))}
		for {
			page := must(ann.ListTeamMembersWithResponse(ctx, team.Id, &params)).JSON200
			for _, m := range page.Items {
				got[m.UserId] = m.Role
			}
			if params.Cursor = page.NextCursor; params.Cursor == nil {
				return got
			}
		}
	}
	same(t, "members", roles(), map[uuid.UUID]apiclient.TeamMemberRole{lead.Id: "manager", member.Id: "member"})

	created := must(ann.CreateServiceWithResponse(ctx, nil, apiclient.ServiceCreate{
		TeamId: team.Id, Name: "Checkout", Tier: ptr("tier-1"), RunbookUrl: ptr("https://example.com/runbooks/checkout"),
	}))
	if created.JSON201 == nil {
		t.Fatalf("create a service: %d %s", created.StatusCode(), created.Body)
	}
	service := *created.JSON201
	same(t, "location", created.HTTPResponse.Header.Get("Location"), "/v1/services/"+service.Id.String())
	same(t, "get", must(ann.GetServiceWithResponse(ctx, service.Id)).JSON200, &service)
	same(t, "list", must(ann.ListServicesWithResponse(ctx, nil)).JSON200.Items, []apiclient.Service{service})

	wantCode(t, "delete a team that owns a service", must(ann.DeleteTeamWithResponse(ctx, team.Id)).ApplicationproblemJSON409, "in_use")
	same(t, "remove a member", must(ann.DeleteTeamMemberWithResponse(ctx, team.Id, member.Id)).StatusCode(), 204)
	wantCode(t, "remove them again", must(ann.DeleteTeamMemberWithResponse(ctx, team.Id, member.Id)).ApplicationproblemJSON404, "not_found")
	same(t, "a deleted user", must(ann.DeleteUserWithResponse(ctx, lead.Id)).StatusCode(), 204)
	same(t, "is no member", len(roles()), 0)
	same(t, "delete the service", must(ann.DeleteServiceWithResponse(ctx, service.Id)).StatusCode(), 204)
	wantCode(t, "delete it again", must(ann.DeleteServiceWithResponse(ctx, service.Id)).ApplicationproblemJSON404, "not_found")
	put(member.Id, "member")
	same(t, "delete the team with a member", must(ann.DeleteTeamWithResponse(ctx, team.Id)).StatusCode(), 204)
}

// AC-B1-05.
func TestUpdateService(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ann := f.client(t, "ann")
	ctx := t.Context()
	team, other := create(t, ann, "Core", nil).JSON201, create(t, ann, "Edge", nil).JSON201
	add := func(name string) *apiclient.CreateServiceResponse {
		return must(ann.CreateServiceWithResponse(ctx, nil, apiclient.ServiceCreate{TeamId: team.Id, Name: name, Tier: ptr("1")}))
	}
	service := *add("API").JSON201
	add("Web")
	wantCode(t, "taken name", add("Web").ApplicationproblemJSON409, "name_taken")
	update := func(u apiclient.ServiceUpdate) *apiclient.UpdateServiceResponse {
		return must(ann.UpdateServiceWithResponse(ctx, service.Id, nil, u))
	}
	f.clock.Advance(time.Hour)
	same(t, "an empty update", update(apiclient.ServiceUpdate{}).JSON200, &service)
	service.TeamId, service.Name, service.Tier, service.RunbookUrl, service.UpdatedAt = other.Id, "Gateway", nil, ptr("https://example.com/x"), at.Add(time.Hour)
	same(t, "every field", update(apiclient.ServiceUpdate{TeamId: &other.Id, Name: ptr("Gateway"), Tier: ptr(""), RunbookUrl: service.RunbookUrl}).JSON200, &service)
	wantCode(t, "a taken name", update(apiclient.ServiceUpdate{Name: ptr("Web")}).ApplicationproblemJSON409, "name_taken")
	nobody := uuid.New()
	same(t, "a team that does not exist", pointers(update(apiclient.ServiceUpdate{TeamId: &nobody}).ApplicationproblemJSON422), "/team_id")
	for _, link := range []string{"http://example.com", "https://", "javascript:alert(1)", "https://ann:secret@example.com", "https://example.com/" + strings.Repeat("a", 2000), "https://a b", "x"} {
		same(t, "runbook "+link, pointers(update(apiclient.ServiceUpdate{RunbookUrl: &link}).ApplicationproblemJSON422), "/runbook_url")
	}
	same(t, "other fields", pointers(update(apiclient.ServiceUpdate{Name: ptr(""), Tier: ptr(strings.Repeat("a", 21))}).ApplicationproblemJSON422), "/name /tier")
	same(t, "after all", must(ann.GetServiceWithResponse(ctx, service.Id)).JSON200, &service)
}

// The composite foreign keys keep rows of two organizations apart, even when
// a caller knows the ID of a row of the other one.
func TestTeamsAndServicesStayInTheirOrganization(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ann, eve := f.client(t, "ann"), f.client(t, "eve")
	ctx := t.Context()
	team, user := create(t, ann, "Core", nil).JSON201, createUser(t, ann, "ann@example.com")
	service := must(ann.CreateServiceWithResponse(ctx, nil, apiclient.ServiceCreate{TeamId: team.Id, Name: "API"})).JSON201
	evesTeam, evesUser := create(t, eve, "Core", nil).JSON201, createUser(t, eve, "ann@example.com")

	for name, ids := range map[string][2]uuid.UUID{"team": {team.Id, evesUser.Id}, "user": {evesTeam.Id, user.Id}} {
		got := must(eve.PutTeamMemberWithResponse(ctx, ids[0], ids[1], apiclient.TeamMemberPut{Role: "member"}))
		wantCode(t, "a member with the "+name+" of another organization", got.ApplicationproblemJSON404, "not_found")
	}
	wantCode(t, "list the members", must(eve.ListTeamMembersWithResponse(ctx, team.Id, nil)).ApplicationproblemJSON404, "not_found")
	stolen := must(eve.CreateServiceWithResponse(ctx, nil, apiclient.ServiceCreate{TeamId: team.Id, Name: "API"}))
	same(t, "a service in another organization's team", pointers(stolen.ApplicationproblemJSON422), "/team_id")
	wantCode(t, "get", must(eve.GetServiceWithResponse(ctx, service.Id)).ApplicationproblemJSON404, "not_found")
	wantCode(t, "update", must(eve.UpdateServiceWithResponse(ctx, service.Id, nil, apiclient.ServiceUpdate{Name: ptr("x")})).ApplicationproblemJSON404, "not_found")
	wantCode(t, "delete", must(eve.DeleteServiceWithResponse(ctx, service.Id)).ApplicationproblemJSON404, "not_found")
	same(t, "eve's services", len(must(eve.ListServicesWithResponse(ctx, nil)).JSON200.Items), 0)
	role := must(ann.PutTeamMemberWithResponse(ctx, team.Id, user.Id, apiclient.TeamMemberPut{Role: "owner"}))
	same(t, "an unknown role", pointers(role.ApplicationproblemJSON422), "/role")
}
