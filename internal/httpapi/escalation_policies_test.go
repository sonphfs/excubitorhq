// SPDX-License-Identifier: Apache-2.0

package httpapi_test

import (
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/sonphfs/excubitorhq/internal/apiclient"
)

// createPolicy makes a policy that pages the team.
func createPolicy(t *testing.T, c *apiclient.ClientWithResponses, team uuid.UUID, name string) uuid.UUID {
	t.Helper()
	got := must(c.CreateEscalationPolicyWithResponse(t.Context(), nil, apiclient.EscalationPolicyCreate{
		TeamId: team, Name: name, Steps: []apiclient.EscalationStep{{TargetType: "team", TargetId: team, WaitMinutes: 5}},
	}))
	if got.JSON201 == nil {
		t.Fatalf("create a policy: %d %s", got.StatusCode(), got.Body)
	}
	return got.JSON201.Id
}

func createChat(t *testing.T, c *apiclient.ClientWithResponses, chat string) *apiclient.CreateChatChannelResponse {
	t.Helper()
	return must(c.CreateChatChannelWithResponse(t.Context(), nil, apiclient.ChatChannelCreate{Provider: "telegram", ExternalChatId: chat, Title: "Chat"}))
}

func TestChatChannelFromCreationToDeletion(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ann, eve := f.client(t, "ann"), f.client(t, "eve")
	ctx := t.Context()
	created := createChat(t, ann, "-1001234567890")
	if created.JSON201 == nil {
		t.Fatalf("%d %s", created.StatusCode(), created.Body)
	}
	chat := *created.JSON201
	same(t, "created", chat, apiclient.ChatChannel{Id: chat.Id, Provider: "telegram", ExternalChatId: "-1001234567890", Title: "Chat", CreatedAt: at, UpdatedAt: at})
	same(t, "location", created.HTTPResponse.Header.Get("Location"), "/v1/chat_channels/"+chat.Id.String())
	wantCode(t, "the same chat", createChat(t, ann, "-1001234567890").ApplicationproblemJSON409, "chat_taken")
	second := *createChat(t, ann, "42").JSON201
	for _, bad := range []string{"", "x", "+42", "0", "4 2", "-", "42\n", strings.Repeat("1", 20)} {
		same(t, "chat "+bad, pointers(createChat(t, ann, bad).ApplicationproblemJSON422), "/external_chat_id")
	}
	slack := func(id string) *apiclient.CreateChatChannelResponse {
		return must(ann.CreateChatChannelWithResponse(ctx, nil, apiclient.ChatChannelCreate{Provider: "slack", ExternalChatId: id, Title: "Slack"}))
	}
	if other := slack("C0123ABCD"); other.JSON201 == nil || other.JSON201.Provider != "slack" {
		t.Errorf("a channel of Slack: %d %s", other.StatusCode(), other.Body)
	} else if deleted := must(ann.DeleteChatChannelWithResponse(ctx, other.JSON201.Id)); deleted.StatusCode() != 204 {
		t.Errorf("deletion: %d %s", deleted.StatusCode(), deleted.Body)
	}
	for _, bad := range []string{"", "#alerts", "alerts", "42", "c0123", "U0123ABCD", "C0123ABCD\n"} {
		same(t, "channel "+bad, pointers(slack(bad).ApplicationproblemJSON422), "/external_chat_id")
	}
	same(t, "an unknown provider", pointers(must(ann.CreateChatChannelWithResponse(ctx, nil, apiclient.ChatChannelCreate{Provider: "fax", ExternalChatId: "1", Title: "x"})).ApplicationproblemJSON422), "/provider")

	f.clock.Advance(time.Hour)
	update := func(c *apiclient.ClientWithResponses, title *string) *apiclient.UpdateChatChannelResponse {
		return must(c.UpdateChatChannelWithResponse(ctx, chat.Id, nil, apiclient.ChatChannelUpdate{Title: title}))
	}
	same(t, "an empty update", update(ann, nil).JSON200, &chat)
	chat.Title, chat.UpdatedAt = "Ops", at.Add(time.Hour)
	same(t, "a new title", update(ann, ptr("Ops")).JSON200, &chat)
	same(t, "no title", pointers(update(ann, ptr(" ")).ApplicationproblemJSON422), "/title")
	same(t, "get", must(ann.GetChatChannelWithResponse(ctx, chat.Id)).JSON200, &chat)
	page := must(ann.ListChatChannelsWithResponse(ctx, &apiclient.ListChatChannelsParams{Limit: ptr(int32(1))})).JSON200
	next := must(ann.ListChatChannelsWithResponse(ctx, &apiclient.ListChatChannelsParams{Limit: ptr(int32(1)), Cursor: page.NextCursor})).JSON200
	same(t, "both pages", map[uuid.UUID]bool{page.Items[0].Id: true, next.Items[0].Id: true}, map[uuid.UUID]bool{chat.Id: true, second.Id: true})

	wantCode(t, "eve gets it", must(eve.GetChatChannelWithResponse(ctx, chat.Id)).ApplicationproblemJSON404, "not_found")
	wantCode(t, "eve changes it", update(eve, ptr("x")).ApplicationproblemJSON404, "not_found")
	wantCode(t, "eve deletes it", must(eve.DeleteChatChannelWithResponse(ctx, chat.Id)).ApplicationproblemJSON404, "not_found")
	same(t, "eve's list", len(must(eve.ListChatChannelsWithResponse(ctx, nil)).JSON200.Items), 0)

	// The shared channel of a team.
	team, evesTeam := create(t, ann, "Core", nil).JSON201, create(t, eve, "Core", nil).JSON201
	share := func(c *apiclient.ClientWithResponses, team uuid.UUID, id string) *apiclient.UpdateTeamResponse {
		return must(c.UpdateTeamWithResponse(ctx, team, nil, apiclient.TeamUpdate{SharedChatChannelId: &id}))
	}
	same(t, "set", share(ann, team.Id, strings.ToUpper(chat.Id.String())).JSON200.SharedChatChannelId, &chat.Id)
	same(t, "a new name keeps it", must(ann.UpdateTeamWithResponse(ctx, team.Id, nil, apiclient.TeamUpdate{Name: ptr("Edge")})).JSON200.SharedChatChannelId, &chat.Id)
	wantCode(t, "delete it", must(ann.DeleteChatChannelWithResponse(ctx, chat.Id)).ApplicationproblemJSON409, "in_use")
	same(t, "no identifier", pointers(share(ann, team.Id, "x").ApplicationproblemJSON422), "/shared_chat_channel_id")
	same(t, "one that does not exist", pointers(share(ann, team.Id, uuid.NewString()).ApplicationproblemJSON422), "/shared_chat_channel_id")
	same(t, "one of another organization", pointers(share(eve, evesTeam.Id, chat.Id.String()).ApplicationproblemJSON422), "/shared_chat_channel_id")
	same(t, "remove", share(ann, team.Id, "").JSON200.SharedChatChannelId == nil, true)
	same(t, "delete it now", must(ann.DeleteChatChannelWithResponse(ctx, chat.Id)).StatusCode(), 204)
}

func TestEscalationPolicyFromCreationToDeletion(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	r := newRoster(t, f)
	ctx := t.Context()
	schedule, chat := r.schedule(t, "Primary", "UTC", r.daily()), *createChat(t, r.ClientWithResponses, "42").JSON201
	step := func(kind apiclient.EscalationStepTargetType, id uuid.UUID, minutes int32) apiclient.EscalationStep {
		return apiclient.EscalationStep{TargetType: kind, TargetId: id, WaitMinutes: minutes}
	}
	steps := []apiclient.EscalationStep{step("schedule", schedule.Id, 1), step("user", r.ann, 5), step("team", r.team, 10), step("chat_channel", chat.Id, 60)}
	add := func(name string, change func(*apiclient.EscalationPolicyCreate)) *apiclient.CreateEscalationPolicyResponse {
		body := apiclient.EscalationPolicyCreate{TeamId: r.team, Name: name, Steps: steps}
		if change != nil {
			change(&body)
		}
		return must(r.CreateEscalationPolicyWithResponse(ctx, nil, body))
	}
	created := add("Night", nil)
	if created.JSON201 == nil {
		t.Fatalf("%d %s", created.StatusCode(), created.Body)
	}
	wantCode(t, "delete the schedule of a step", must(r.DeleteScheduleWithResponse(ctx, schedule.Id)).ApplicationproblemJSON409, "in_use")
	policy := *created.JSON201
	same(t, "created", policy, apiclient.EscalationPolicy{
		Id: policy.Id, TeamId: r.team, Name: "Night", Steps: steps, RepeatCount: 0, AckTimeoutMinutes: 30, CreatedAt: at, UpdatedAt: at,
	})
	same(t, "location", created.HTTPResponse.Header.Get("Location"), "/v1/escalation_policies/"+policy.Id.String())
	day := *add("Day", func(b *apiclient.EscalationPolicyCreate) {
		b.Steps, b.RepeatCount, b.AckTimeoutMinutes = steps[1:2], ptr(int32(5)), ptr(int32(1440))
	}).JSON201
	same(t, "the limits", []int32{day.RepeatCount, day.AckTimeoutMinutes}, []int32{5, 1440})
	same(t, "list", must(r.ListEscalationPoliciesWithResponse(ctx, nil)).JSON200.Items, []apiclient.EscalationPolicy{day, policy})
	wantCode(t, "a taken name", add("Day", nil).ApplicationproblemJSON409, "name_taken")

	f.clock.Advance(time.Hour)
	update := func(u apiclient.EscalationPolicyUpdate) *apiclient.UpdateEscalationPolicyResponse {
		return must(r.UpdateEscalationPolicyWithResponse(ctx, policy.Id, nil, u))
	}
	same(t, "an empty update", update(apiclient.EscalationPolicyUpdate{}).JSON200, &policy)
	policy.Name, policy.RepeatCount, policy.UpdatedAt = "Weekend", 2, at.Add(time.Hour)
	same(t, "some fields", update(apiclient.EscalationPolicyUpdate{Name: ptr("Weekend"), RepeatCount: ptr(int32(2))}).JSON200, &policy)
	policy.Steps = []apiclient.EscalationStep{steps[3], steps[1]}
	same(t, "the steps", update(apiclient.EscalationPolicyUpdate{Steps: &policy.Steps}).JSON200, &policy)
	same(t, "no steps", pointers(update(apiclient.EscalationPolicyUpdate{Steps: &[]apiclient.EscalationStep{}}).ApplicationproblemJSON422), "/steps")
	same(t, "a step for nobody", pointers(update(apiclient.EscalationPolicyUpdate{Steps: &[]apiclient.EscalationStep{steps[1], step("user", uuid.New(), 1)}}).ApplicationproblemJSON422), "/steps/1/target_id")
	same(t, "after all", must(r.GetEscalationPolicyWithResponse(ctx, policy.Id)).JSON200, &policy)

	wantCode(t, "delete a target", must(r.DeleteChatChannelWithResponse(ctx, chat.Id)).ApplicationproblemJSON409, "in_use")
	wantCode(t, "delete the user", must(r.DeleteUserWithResponse(ctx, r.ann)).ApplicationproblemJSON409, "in_use")
	wantCode(t, "delete the team", must(r.DeleteTeamWithResponse(ctx, r.team)).ApplicationproblemJSON409, "in_use")
	if err := f.exec("UPDATE integration SET escalation_policy_id = $1", policy.Id); err != nil {
		t.Fatal(err)
	}
	remove := func() *apiclient.DeleteEscalationPolicyResponse {
		return must(r.DeleteEscalationPolicyWithResponse(ctx, policy.Id))
	}
	wantCode(t, "delete it while an integration uses it", remove().ApplicationproblemJSON409, "in_use")
	if err := f.exec("UPDATE integration SET escalation_policy_id = NULL"); err != nil {
		t.Fatal(err)
	}
	same(t, "delete it", remove().StatusCode(), 204)
	wantCode(t, "delete it again", remove().ApplicationproblemJSON404, "not_found")

	eve := f.client(t, "eve")
	evesTeam := create(t, eve, "Core", nil).JSON201
	wantCode(t, "eve gets it", must(eve.GetEscalationPolicyWithResponse(ctx, day.Id)).ApplicationproblemJSON404, "not_found")
	wantCode(t, "eve changes it", must(eve.UpdateEscalationPolicyWithResponse(ctx, day.Id, nil, apiclient.EscalationPolicyUpdate{Name: ptr("x")})).ApplicationproblemJSON404, "not_found")
	wantCode(t, "eve deletes it", must(eve.DeleteEscalationPolicyWithResponse(ctx, day.Id)).ApplicationproblemJSON404, "not_found")
	for i, s := range steps {
		got := must(eve.CreateEscalationPolicyWithResponse(ctx, nil, apiclient.EscalationPolicyCreate{TeamId: evesTeam.Id, Name: "P", Steps: steps[i : i+1]}))
		same(t, "eve pages a "+string(s.TargetType)+" of ann", pointers(got.ApplicationproblemJSON422), "/steps/0/target_id")
	}
}

func TestInvalidEscalationPolicies(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	r := newRoster(t, f)
	for _, tt := range []struct {
		name   string
		change func(*apiclient.EscalationPolicyCreate)
		want   string
	}{
		{"no name", func(p *apiclient.EscalationPolicyCreate) { p.Name = "" }, "/name"},
		{"a team that does not exist", func(p *apiclient.EscalationPolicyCreate) { p.TeamId = uuid.New() }, "/team_id"},
		{"no steps", func(p *apiclient.EscalationPolicyCreate) { p.Steps = nil }, "/steps"},
		{"21 steps", func(p *apiclient.EscalationPolicyCreate) {
			for len(p.Steps) < 21 {
				p.Steps = append(p.Steps, p.Steps[0])
			}
		}, "/steps"},
		{"six repeats", func(p *apiclient.EscalationPolicyCreate) { p.RepeatCount = ptr(int32(6)) }, "/repeat_count"},
		{"a negative repeat", func(p *apiclient.EscalationPolicyCreate) { p.RepeatCount = ptr(int32(-1)) }, "/repeat_count"},
		{"4 minutes to work on it", func(p *apiclient.EscalationPolicyCreate) { p.AckTimeoutMinutes = ptr(int32(4)) }, "/ack_timeout_minutes"},
		{"more than a day", func(p *apiclient.EscalationPolicyCreate) { p.AckTimeoutMinutes = ptr(int32(1441)) }, "/ack_timeout_minutes"},
		{"no wait", func(p *apiclient.EscalationPolicyCreate) { p.Steps[0].WaitMinutes = 0 }, "/steps/0/wait_minutes"},
		{"a long wait", func(p *apiclient.EscalationPolicyCreate) { p.Steps[0].WaitMinutes = 61 }, "/steps/0/wait_minutes"},
		{"an unknown target", func(p *apiclient.EscalationPolicyCreate) { p.Steps[0].TargetType = "robot" }, "/steps/0/target_type"},
		{"a target of another type", func(p *apiclient.EscalationPolicyCreate) { p.Steps[0].TargetType = "schedule" }, "/steps/0/target_id"},
	} {
		body := apiclient.EscalationPolicyCreate{TeamId: r.team, Name: "P", Steps: []apiclient.EscalationStep{{TargetType: "user", TargetId: r.ann, WaitMinutes: 1}}}
		tt.change(&body)
		same(t, tt.name, pointers(must(r.CreateEscalationPolicyWithResponse(t.Context(), nil, body)).ApplicationproblemJSON422), tt.want)
	}
	same(t, "nothing was stored", len(must(r.ListEscalationPoliciesWithResponse(t.Context(), nil)).JSON200.Items), 0)
}
