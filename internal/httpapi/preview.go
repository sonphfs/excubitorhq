// SPDX-License-Identifier: Apache-2.0

package httpapi

import (
	"context"
	"errors"

	"github.com/google/uuid"

	"github.com/sonphfs/excubitorhq/internal/escalation"
	"github.com/sonphfs/excubitorhq/internal/expr"
	"github.com/sonphfs/excubitorhq/internal/httpapi/gen"
	"github.com/sonphfs/excubitorhq/internal/routing"
)

func (a *api) PreviewAlert(ctx context.Context, r gen.PreviewAlertRequestObject) (gen.PreviewAlertResponseObject, error) {
	now := a.Clock.Now().UTC()
	at := now
	if r.Body.At != nil {
		at = r.Body.At.UTC()
	}
	if at.Before(now) || at.After(now.Add(onCallRange)) {
		var f fields
		f.add("/at", "must be between now and 90 days from now")
		return nil, f.problem(ctx)
	}
	organization, id := callerOf(ctx).OrganizationID, r.IntegrationId.String()
	integration, err := a.Store.Source(ctx, organization, id)
	if err != nil {
		return nil, integrationError(ctx, err)
	}
	answer := gen.AlertPreview{At: at, UserIds: []uuid.UUID{}, IncompleteSteps: []gen.IncompleteStep{}, FailedRoutes: []gen.FailedRoute{}}
	alert, err := a.mappings.Read(ctx, integration.SourceType, integration.MappingExpression, []byte(r.Body.Payload))
	if err != nil {
		answer.Outcome, answer.Error = gen.Unreadable, new(err.Error())
		return gen.PreviewAlert200JSONResponse(answer), nil
	}
	answer.Alert = normalized(alert)
	if alert.Status != expr.Firing {
		answer.Outcome = gen.Resolves
		return gen.PreviewAlert200JSONResponse(answer), nil
	}
	p, err := a.Store.Preview(ctx, organization, id, alert.Severity, at, func(rules []routing.Rule, atWork bool) routing.Choice {
		return a.conditions.Choose(ctx, alert, rules, atWork)
	})
	if err != nil {
		return nil, integrationError(ctx, err)
	}
	if p.Route.Rule != routing.Default {
		answer.Route = numbered(p.Route.Rule + 1)
	}
	for _, failure := range p.Route.Failures {
		answer.FailedRoutes = append(answer.FailedRoutes, gen.FailedRoute{
			Route: *numbered(failure.Rule + 1), Detail: failure.Err.Error(), MissingLabel: errors.Is(failure.Err, expr.ErrNoLabel),
		})
	}
	answer.EscalationPolicyId = optionalID(p.PolicyID)
	if !p.HeldUntil.IsZero() {
		answer.HeldUntil = &p.HeldUntil
	}
	for _, notice := range p.First.Notices {
		answer.IncompleteSteps = append(answer.IncompleteSteps, gen.IncompleteStep{Step: *numbered(notice.At.Step), UserIds: toIDs(notice.UserIDs)})
	}
	if p.First.At == (escalation.Position{}) {
		answer.Outcome = gen.ReachesNobody
		return gen.PreviewAlert200JSONResponse(answer), nil
	}
	answer.Outcome, answer.Step = gen.Pages, numbered(p.First.At.Step)
	answer.UserIds, answer.ChatChannelId = toIDs(p.First.UserIDs), optionalID(p.First.ChatChannel)
	return gen.PreviewAlert200JSONResponse(answer), nil
}

func numbered(n int) *int32 { return new(int32(n)) } //nolint:gosec // of a route or a step

func toIDs(texts []string) []uuid.UUID {
	ids := make([]uuid.UUID, len(texts))
	for i, text := range texts {
		ids[i] = uuid.MustParse(text)
	}
	return ids
}
