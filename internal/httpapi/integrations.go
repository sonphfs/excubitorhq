// SPDX-License-Identifier: Apache-2.0

package httpapi

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/sonphfs/excubitorhq/internal/expr"
	"github.com/sonphfs/excubitorhq/internal/httpapi/gen"
	"github.com/sonphfs/excubitorhq/internal/routing"
	"github.com/sonphfs/excubitorhq/internal/store"
)

const (
	maxIntegrationName = 100
	maxOverlap         = 7 * 24 * 60 // minutes
	maxRoutes          = 50
)

func toIntegration(v store.Source) gen.Integration {
	integration := gen.Integration{
		Id: uuid.MustParse(v.ID), ServiceId: optionalID(v.ServiceID), Name: v.Name, SourceType: v.SourceType,
		MappingExpression: optional(v.MappingExpression), EscalationPolicyId: optionalID(v.PolicyID),
		CreatedAt: v.CreatedAt, UpdatedAt: v.UpdatedAt,
	}
	if len(v.Rules) > 0 {
		routes := make([]gen.Route, len(v.Rules))
		for i, rule := range v.Rules {
			routes[i] = gen.Route{Condition: rule.Condition, EscalationPolicyId: uuid.MustParse(rule.PolicyID)}
		}
		integration.Routes = &routes
	}
	return integration
}

// rules checks routes, and changes nothing without a list.
func (f *fields) rules(pointer string, routes *[]gen.Route) (func(*store.Source), error) {
	if routes == nil {
		return func(*store.Source) {}, nil
	}
	if len(*routes) > maxRoutes {
		f.add(pointer, "must have at most 50 routes")
		return nil, nil
	}
	var rules []routing.Rule
	for i, route := range *routes {
		if err := f.condition(fmt.Sprintf("%s/%d/condition", pointer, i), route.Condition); err != nil {
			return nil, err
		}
		rules = append(rules, routing.Rule{Condition: route.Condition, PolicyID: route.EscalationPolicyId.String()})
	}
	return func(v *store.Source) { v.Rules = rules }, nil
}

// condition compiles an expression that is true or false.
func (f *fields) condition(pointer, text string) error {
	if utf8.RuneCountInString(text) > expr.MaxCondition {
		f.add(pointer, fmt.Sprintf("must have at most %d characters", expr.MaxCondition))
		return nil
	}
	_, err := expr.CompileCondition(text)
	if mistake, ok := errors.AsType[*expr.CompileError](err); ok {
		f.add(pointer, mistake.Error())
		return nil
	}
	return err
}

func toIntegrationToken(t store.Token) gen.IntegrationToken {
	return gen.IntegrationToken{Id: uuid.MustParse(t.ID), Prefix: t.Prefix, CreatedAt: t.CreatedAt, ExpiresAt: t.ExpiresAt}
}

func integrationError(ctx context.Context, err error) error {
	if rule, ok := errors.AsType[*store.RuleError](err); ok && errors.Is(err, store.ErrNoPolicy) {
		pointer := fmt.Sprintf("/routes/%d/escalation_policy_id", rule.Index)
		return (&fields{{Pointer: pointer, Detail: "is not an escalation policy of the organization"}}).problem(ctx)
	}
	switch {
	case errors.Is(err, store.ErrNotFound):
		return newProblem(ctx, http.StatusNotFound, "not_found", "This integration does not exist.")
	case errors.Is(err, store.ErrTaken):
		return newProblem(ctx, http.StatusConflict, "name_taken", "Another integration has this name.")
	case errors.Is(err, store.ErrNoPolicy):
		return (&fields{{Pointer: "/escalation_policy_id", Detail: "is not an escalation policy of the organization"}}).problem(ctx)
	case errors.Is(err, store.ErrNoReference):
		return (&fields{{Pointer: "/service_id", Detail: "is not a service of the organization"}}).problem(ctx)
	case errors.Is(err, store.ErrInUse):
		return newProblem(ctx, http.StatusConflict, "in_use", "The server needs its default integration.")
	}
	return err
}

func tokenError(ctx context.Context, err error) error {
	switch {
	case errors.Is(err, store.ErrNotFound):
		return newProblem(ctx, http.StatusNotFound, "not_found", "This integration has no such token.")
	case errors.Is(err, store.ErrInUse):
		return newProblem(ctx, http.StatusConflict, "in_use", "This token is in the settings of the server. Change it there.")
	}
	return err
}

func (f *fields) sourceType(pointer, name string) {
	if _, found := expr.Preset(name); !found {
		f.add(pointer, "must be one of: "+strings.Join(expr.Presets(), ", "))
	}
}

// mapping compiles an expression. It is nil if the expression is not valid.
func (f *fields) mapping(pointer, expression string) (*expr.Mapping, error) {
	if utf8.RuneCountInString(expression) > expr.MaxExpression {
		f.add(pointer, fmt.Sprintf("must have at most %d characters", expr.MaxExpression))
		return nil, nil
	}
	mapping, err := expr.Compile(expression)
	if mistake, ok := errors.AsType[*expr.CompileError](err); ok {
		f.add(pointer, mistake.Error())
		return nil, nil
	}
	return mapping, err
}

// optionalMapping checks an expression that may be missing or empty.
func (f *fields) optionalMapping(pointer string, expression *string) error {
	if expression == nil || *expression == "" {
		return nil
	}
	_, err := f.mapping(pointer, *expression)
	return err
}

func (a *api) TestMapping(ctx context.Context, r gen.TestMappingRequestObject) (gen.TestMappingResponseObject, error) {
	var f fields
	mapping, err := f.mapping("/mapping_expression", r.Body.MappingExpression)
	if err != nil {
		return nil, err
	}
	if err := f.problem(ctx); err != nil {
		return nil, err
	}
	alert, err := mapping.Read(ctx, []byte(r.Body.Payload))
	if err != nil {
		reason := err.Error()
		return gen.TestMapping200JSONResponse{Error: &reason}, nil
	}
	return gen.TestMapping200JSONResponse{Alert: normalized(alert)}, nil
}

func normalized(alert expr.Alert) *gen.NormalizedAlert {
	labels := make(map[string]any, len(alert.Labels))
	for name, value := range alert.Labels {
		labels[name] = value
	}
	return &gen.NormalizedAlert{
		Title: alert.Title, Severity: gen.NormalizedAlertSeverity(alert.Severity), Status: gen.NormalizedAlertStatus(alert.Status),
		Labels: labels, Fingerprint: alert.Fingerprint,
	}
}

func (a *api) ListIntegrations(ctx context.Context, r gen.ListIntegrationsRequestObject) (gen.ListIntegrationsResponseObject, error) {
	items, next, err := list(ctx, r.Params.Cursor, r.Params.Limit, toIntegration, func(after string, limit int32) ([]store.Source, error) {
		return a.Store.Sources(ctx, callerOf(ctx).OrganizationID, after, limit)
	}, func(v store.Source) string { return v.Name })
	if err != nil {
		return nil, err
	}
	return gen.ListIntegrations200JSONResponse{Items: items, NextCursor: next}, nil
}

func (a *api) CreateIntegration(ctx context.Context, r gen.CreateIntegrationRequestObject) (gen.CreateIntegrationResponseObject, error) {
	var f fields
	f.text("/name", r.Body.Name, maxIntegrationName)
	f.sourceType("/source_type", r.Body.SourceType)
	if err := f.optionalMapping("/mapping_expression", r.Body.MappingExpression); err != nil {
		return nil, err
	}
	setRules, err := f.rules("/routes", r.Body.Routes)
	if err != nil {
		return nil, err
	}
	if err := f.problem(ctx); err != nil {
		return nil, err
	}
	integration, err := once(ctx, a, r.Params.IdempotencyKey, "createIntegration", "", r.Body, func(s *store.Store) (gen.Integration, error) {
		v := store.Source{ServiceID: r.Body.ServiceId.String(), PolicyID: r.Body.EscalationPolicyId.String(), Name: r.Body.Name, SourceType: r.Body.SourceType}
		set(&v.MappingExpression, r.Body.MappingExpression)
		setRules(&v)
		return result(ctx, toIntegration, integrationError)(s.CreateSource(ctx, callerOf(ctx).OrganizationID, v, a.Clock.Now()))
	})
	if err != nil {
		return nil, err
	}
	location := baseURL + "/integrations/" + integration.Id.String()
	return gen.CreateIntegration201JSONResponse{Body: integration, Headers: gen.CreateIntegration201ResponseHeaders{Location: &location}}, nil
}

func (a *api) GetIntegration(ctx context.Context, r gen.GetIntegrationRequestObject) (gen.GetIntegrationResponseObject, error) {
	integration, err := result(ctx, toIntegration, integrationError)(a.Store.Source(ctx, callerOf(ctx).OrganizationID, r.IntegrationId.String()))
	if err != nil {
		return nil, err
	}
	return gen.GetIntegration200JSONResponse(integration), nil
}

func (a *api) UpdateIntegration(ctx context.Context, r gen.UpdateIntegrationRequestObject) (gen.UpdateIntegrationResponseObject, error) {
	var f fields
	if r.Body.Name != nil {
		f.text("/name", *r.Body.Name, maxIntegrationName)
	}
	if err := f.optionalMapping("/mapping_expression", r.Body.MappingExpression); err != nil {
		return nil, err
	}
	setRules, err := f.rules("/routes", r.Body.Routes)
	if err != nil {
		return nil, err
	}
	if err := f.problem(ctx); err != nil {
		return nil, err
	}
	id := r.IntegrationId.String()
	integration, err := once(ctx, a, r.Params.IdempotencyKey, "updateIntegration", id, r.Body, func(s *store.Store) (gen.Integration, error) {
		return result(ctx, toIntegration, integrationError)(s.UpdateSource(ctx, callerOf(ctx).OrganizationID, id, a.Clock.Now(), func(v *store.Source) {
			if r.Body.ServiceId != nil {
				v.ServiceID = r.Body.ServiceId.String()
			}
			if r.Body.EscalationPolicyId != nil {
				v.PolicyID = r.Body.EscalationPolicyId.String()
			}
			set(&v.Name, r.Body.Name)
			set(&v.MappingExpression, r.Body.MappingExpression)
			setRules(v)
		}))
	})
	if err != nil {
		return nil, err
	}
	return gen.UpdateIntegration200JSONResponse(integration), nil
}

func (a *api) DeleteIntegration(ctx context.Context, r gen.DeleteIntegrationRequestObject) (gen.DeleteIntegrationResponseObject, error) {
	if err := a.Store.DeleteSource(ctx, callerOf(ctx).OrganizationID, r.IntegrationId.String(), a.Clock.Now()); err != nil {
		return nil, integrationError(ctx, err)
	}
	return gen.DeleteIntegration204Response{}, nil
}

func (a *api) ListIntegrationTokens(ctx context.Context, r gen.ListIntegrationTokensRequestObject) (gen.ListIntegrationTokensResponseObject, error) {
	organization, id := callerOf(ctx).OrganizationID, r.IntegrationId.String()
	if _, err := a.Store.Source(ctx, organization, id); err != nil {
		return nil, integrationError(ctx, err)
	}
	items, next, err := list(ctx, r.Params.Cursor, r.Params.Limit, toIntegrationToken, func(after string, limit int32) ([]store.Token, error) {
		return a.Store.Tokens(ctx, organization, id, after, limit)
	}, func(t store.Token) string { return t.ID })
	if err != nil {
		return nil, err
	}
	return gen.ListIntegrationTokens200JSONResponse{Items: items, NextCursor: next}, nil
}

func (a *api) CreateIntegrationToken(ctx context.Context, r gen.CreateIntegrationTokenRequestObject) (gen.CreateIntegrationTokenResponseObject, error) {
	var overlap *time.Duration
	if minutes := r.Body.ReplaceOthersAfterMinutes; minutes != nil {
		if *minutes < 0 || *minutes > maxOverlap {
			return nil, (&fields{{Pointer: "/replace_others_after_minutes", Detail: "must be between 0 and 10080, which is 7 days"}}).problem(ctx)
		}
		d := time.Duration(*minutes) * time.Minute
		overlap = &d
	}
	raw, t, err := a.Store.CreateToken(ctx, callerOf(ctx).OrganizationID, r.IntegrationId.String(), a.Clock.Now(), overlap)
	if err != nil {
		return nil, integrationError(ctx, err)
	}
	return gen.CreateIntegrationToken201JSONResponse{Id: uuid.MustParse(t.ID), Prefix: t.Prefix, CreatedAt: t.CreatedAt, ExpiresAt: t.ExpiresAt, Token: raw}, nil
}

func (a *api) DeleteIntegrationToken(ctx context.Context, r gen.DeleteIntegrationTokenRequestObject) (gen.DeleteIntegrationTokenResponseObject, error) {
	err := a.Store.DeleteToken(ctx, callerOf(ctx).OrganizationID, r.IntegrationId.String(), r.TokenId.String())
	if err != nil {
		return nil, tokenError(ctx, err)
	}
	return gen.DeleteIntegrationToken204Response{}, nil
}
