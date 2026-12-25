// SPDX-License-Identifier: Apache-2.0

package httpapi

import (
	"context"
	"net/http"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/sonphfs/excubitorhq/internal/httpapi/gen"
	"github.com/sonphfs/excubitorhq/internal/store"
)

const (
	onCallRange   = 90 * 24 * time.Hour
	warningsAhead = 24 * time.Hour
)

func (a *api) GetOnCall(ctx context.Context, r gen.GetOnCallRequestObject) (gen.GetOnCallResponseObject, error) {
	organization := callerOf(ctx).OrganizationID
	v, err := a.Store.Schedule(ctx, organization, r.ScheduleId.String())
	if err != nil {
		return nil, scheduleError(ctx, err)
	}
	now := a.Clock.Now().UTC()
	at := now
	if r.Params.At != nil {
		at = r.Params.At.UTC()
	}
	if at.Before(v.CreatedAt) || at.After(now.Add(onCallRange)) {
		return nil, newProblem(ctx, http.StatusBadRequest, "malformed_request",
			"The parameter at must be between the creation of the schedule and 90 days from now.")
	}
	user, override, err := a.Store.OnCallAt(ctx, organization, v, at)
	if err != nil {
		return nil, err
	}
	answer := gen.GetOnCall200JSONResponse{At: at, UserId: optionalID(user), OverrideId: optionalID(override)}
	answer.Warnings, err = a.warnings(ctx, v, now)
	return answer, err
}

// optionalID returns nil for an empty ID, which leaves the field out.
func optionalID(text string) *uuid.UUID {
	if text == "" {
		return nil
	}
	id := uuid.MustParse(text)
	return &id
}

// warnings names the people with a shift soon who cannot be paged, each once.
func (a *api) warnings(ctx context.Context, v store.Schedule, now time.Time) ([]gen.OnCallWarning, error) {
	organization := callerOf(ctx).OrganizationID
	shifts, err := a.Store.ShiftsAhead(ctx, organization, v, now, now.Add(warningsAhead))
	if err != nil {
		return nil, err
	}
	var people []string
	starts := map[string]time.Time{}
	for _, shift := range shifts {
		if _, found := starts[shift.UserID]; !found {
			starts[shift.UserID] = shift.Start
			people = append(people, shift.UserID)
		}
	}
	reachable, err := a.Store.CanBePaged(ctx, organization, people)
	if err != nil {
		return nil, err
	}
	warnings := []gen.OnCallWarning{}
	for _, person := range people {
		if slices.Contains(reachable, person) {
			continue
		}
		user, err := a.Store.User(ctx, organization, person)
		if err != nil {
			return nil, err
		}
		warnings = append(warnings, gen.OnCallWarning{
			Code: gen.NoPagingChannel, UserId: uuid.MustParse(person), Start: starts[person],
			Detail: user.Name + " has a shift in the next 24 hours, but no verified paging channel. Email does not count.",
		})
	}
	return warnings, nil
}
