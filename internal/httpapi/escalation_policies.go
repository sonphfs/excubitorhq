// SPDX-License-Identifier: Apache-2.0

package httpapi

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/sonphfs/excubitorhq/internal/escalation"
	"github.com/sonphfs/excubitorhq/internal/httpapi/gen"
	"github.com/sonphfs/excubitorhq/internal/store"
)

const (
	maxPolicyName = 100
	maxSteps      = 20
)

func toEscalationPolicy(v store.Policy) gen.EscalationPolicy {
	steps := make([]gen.EscalationStep, len(v.Steps))
	for i, step := range v.Steps {
		steps[i] = gen.EscalationStep{
			TargetType: gen.EscalationStepTargetType(step.Kind), TargetId: uuid.MustParse(step.TargetID), WaitMinutes: int32(step.Wait / time.Minute), //nolint:gosec // the table allows an hour
		}
	}
	return gen.EscalationPolicy{
		Id: uuid.MustParse(v.ID), TeamId: uuid.MustParse(v.TeamID), Name: v.Name, Steps: steps,
		RepeatCount: int32(v.Repeat), AckTimeoutMinutes: int32(v.AckTimeout / time.Minute), //nolint:gosec // the table allows 0 to 5
		CreatedAt: v.CreatedAt, UpdatedAt: v.UpdatedAt,
	}
}

func escalationPolicyError(ctx context.Context, err error) error {
	if step, ok := errors.AsType[*store.StepError](err); ok && errors.Is(err, store.ErrNoReference) {
		return (&fields{{Pointer: fmt.Sprintf("/steps/%d/target_id", step.Index), Detail: "does not exist in the organization"}}).problem(ctx)
	}
	switch {
	case errors.Is(err, store.ErrNotFound):
		return newProblem(ctx, http.StatusNotFound, "not_found", "This escalation policy does not exist.")
	case errors.Is(err, store.ErrTaken):
		return newProblem(ctx, http.StatusConflict, "name_taken", "Another escalation policy has this name.")
	case errors.Is(err, store.ErrInUse):
		return newProblem(ctx, http.StatusConflict, "in_use", "An integration still sends its alerts to this escalation policy.")
	case errors.Is(err, store.ErrNoReference):
		return (&fields{{Pointer: "/team_id", Detail: "is not a team of the organization"}}).problem(ctx)
	}
	return err
}

// between checks a number that may be missing.
func (f *fields) between(pointer string, value *int32, low, high int32) {
	if value != nil && (*value < low || *value > high) {
		f.add(pointer, fmt.Sprintf("must be from %d to %d", low, high))
	}
}

func (f *fields) steps(steps []gen.EscalationStep) {
	if len(steps) == 0 || len(steps) > maxSteps {
		f.add("/steps", fmt.Sprintf("must have 1 to %d steps", maxSteps))
		return
	}
	for i, step := range steps {
		f.between(fmt.Sprintf("/steps/%d/wait_minutes", i), &step.WaitMinutes, int32(escalation.MinWait/time.Minute), int32(escalation.MaxWait/time.Minute))
		switch escalation.TargetKind(step.TargetType) {
		case escalation.Schedule, escalation.User, escalation.Team, escalation.ChatChannel:
		default:
			f.add(fmt.Sprintf("/steps/%d/target_type", i), "must be schedule, user, team or chat_channel")
		}
	}
}

func (f *fields) policyLimits(repeat, ackTimeout *int32) {
	f.between("/repeat_count", repeat, 0, escalation.MaxRepeat)
	f.between("/ack_timeout_minutes", ackTimeout, 5, 24*60)
}

func setPolicy(v *store.Policy, repeat, ackTimeout *int32, steps []gen.EscalationStep) {
	if repeat != nil {
		v.Repeat = int(*repeat)
	}
	if ackTimeout != nil {
		v.AckTimeout = time.Duration(*ackTimeout) * time.Minute
	}
	if steps == nil {
		return
	}
	v.Steps = nil
	for _, step := range steps {
		v.Steps = append(v.Steps, escalation.Step{
			Kind: escalation.TargetKind(step.TargetType), TargetID: step.TargetId.String(), Wait: time.Duration(step.WaitMinutes) * time.Minute,
		})
	}
}

func (a *api) ListEscalationPolicies(ctx context.Context, r gen.ListEscalationPoliciesRequestObject) (gen.ListEscalationPoliciesResponseObject, error) {
	items, next, err := list(ctx, r.Params.Cursor, r.Params.Limit, toEscalationPolicy, func(after string, limit int32) ([]store.Policy, error) {
		return a.Store.Policies(ctx, callerOf(ctx).OrganizationID, after, limit)
	}, func(v store.Policy) string { return v.Name })
	if err != nil {
		return nil, err
	}
	return gen.ListEscalationPolicies200JSONResponse{Items: items, NextCursor: next}, nil
}

func (a *api) CreateEscalationPolicy(ctx context.Context, r gen.CreateEscalationPolicyRequestObject) (gen.CreateEscalationPolicyResponseObject, error) {
	var f fields
	f.text("/name", r.Body.Name, maxPolicyName)
	f.policyLimits(r.Body.RepeatCount, r.Body.AckTimeoutMinutes)
	f.steps(r.Body.Steps)
	if err := f.problem(ctx); err != nil {
		return nil, err
	}
	policy, err := once(ctx, a, r.Params.IdempotencyKey, "createEscalationPolicy", "", r.Body, func(s *store.Store) (gen.EscalationPolicy, error) {
		v := store.Policy{TeamID: r.Body.TeamId.String(), Name: r.Body.Name}
		setPolicy(&v, r.Body.RepeatCount, r.Body.AckTimeoutMinutes, r.Body.Steps)
		return result(ctx, toEscalationPolicy, escalationPolicyError)(s.CreatePolicy(ctx, callerOf(ctx).OrganizationID, v, a.Clock.Now()))
	})
	if err != nil {
		return nil, err
	}
	location := baseURL + "/escalation_policies/" + policy.Id.String()
	return gen.CreateEscalationPolicy201JSONResponse{Body: policy, Headers: gen.CreateEscalationPolicy201ResponseHeaders{Location: &location}}, nil
}

func (a *api) GetEscalationPolicy(ctx context.Context, r gen.GetEscalationPolicyRequestObject) (gen.GetEscalationPolicyResponseObject, error) {
	policy, err := result(ctx, toEscalationPolicy, escalationPolicyError)(a.Store.Policy(ctx, callerOf(ctx).OrganizationID, r.EscalationPolicyId.String()))
	if err != nil {
		return nil, err
	}
	return gen.GetEscalationPolicy200JSONResponse(policy), nil
}

func (a *api) UpdateEscalationPolicy(ctx context.Context, r gen.UpdateEscalationPolicyRequestObject) (gen.UpdateEscalationPolicyResponseObject, error) {
	var f fields
	if r.Body.Name != nil {
		f.text("/name", *r.Body.Name, maxPolicyName)
	}
	f.policyLimits(r.Body.RepeatCount, r.Body.AckTimeoutMinutes)
	var steps []gen.EscalationStep
	if r.Body.Steps != nil {
		steps = *r.Body.Steps
		f.steps(steps)
	}
	if err := f.problem(ctx); err != nil {
		return nil, err
	}
	id := r.EscalationPolicyId.String()
	policy, err := once(ctx, a, r.Params.IdempotencyKey, "updateEscalationPolicy", id, r.Body, func(s *store.Store) (gen.EscalationPolicy, error) {
		return result(ctx, toEscalationPolicy, escalationPolicyError)(s.UpdatePolicy(ctx, callerOf(ctx).OrganizationID, id, a.Clock.Now(), func(v *store.Policy) {
			if r.Body.TeamId != nil {
				v.TeamID = r.Body.TeamId.String()
			}
			set(&v.Name, r.Body.Name)
			setPolicy(v, r.Body.RepeatCount, r.Body.AckTimeoutMinutes, steps)
		}))
	})
	if err != nil {
		return nil, err
	}
	return gen.UpdateEscalationPolicy200JSONResponse(policy), nil
}

func (a *api) DeleteEscalationPolicy(ctx context.Context, r gen.DeleteEscalationPolicyRequestObject) (gen.DeleteEscalationPolicyResponseObject, error) {
	if err := a.Store.DeletePolicy(ctx, callerOf(ctx).OrganizationID, r.EscalationPolicyId.String()); err != nil {
		return nil, escalationPolicyError(ctx, err)
	}
	return gen.DeleteEscalationPolicy204Response{}, nil
}
