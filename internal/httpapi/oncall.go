// SPDX-License-Identifier: Apache-2.0

package httpapi

import (
	"context"
	"net/http"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/sonphfs/excubitorhq/internal/httpapi/gen"
	"github.com/sonphfs/excubitorhq/internal/schedule"
)

const (
	onCallRange   = 90 * 24 * time.Hour
	warningsAhead = 24 * time.Hour
	// instant is the shortest time that the database can tell apart.
	instant = time.Microsecond
)

func (a *api) GetOnCall(ctx context.Context, r gen.GetOnCallRequestObject) (gen.GetOnCallResponseObject, error) {
	now := a.Clock.Now().UTC()
	at := now
	if r.Params.At != nil {
		at = r.Params.At.UTC()
	}
	if now, at = now.Truncate(instant), at.Truncate(instant); at.Before(now) || at.After(now.Add(onCallRange)) {
		return nil, newProblem(ctx, http.StatusBadRequest, "malformed_request", "The parameter at must be between now and 90 days from now.")
	}
	id := r.ScheduleId.String()
	shifts, overrides, err := a.shifts(ctx, id, at, at.Add(instant))
	if err != nil {
		return nil, err
	}
	answer := gen.GetOnCall200JSONResponse{At: at, Warnings: []gen.OnCallWarning{}}
	if len(shifts) > 0 {
		user := uuid.MustParse(shifts[0].Participant)
		answer.UserId = &user
		if i := shifts[0].Override; i >= 0 {
			override := uuid.MustParse(overrides[i])
			answer.OverrideId = &override
		}
	}
	if answer.Warnings, err = a.warnings(ctx, id, now); err != nil {
		return nil, err
	}
	return answer, nil
}

// shifts returns the shifts of a schedule, and the IDs of the overrides that
// they refer to.
func (a *api) shifts(ctx context.Context, id string, from, to time.Time) ([]schedule.Shift, []string, error) {
	rules, overrides, err := a.Store.Rules(ctx, callerOf(ctx).OrganizationID, id, from, to)
	if err != nil {
		return nil, nil, scheduleError(ctx, err)
	}
	shifts, err := schedule.Shifts(rules, from, to)
	return shifts, overrides, err
}

// warnings names the people with a shift soon who cannot be paged, each once.
func (a *api) warnings(ctx context.Context, id string, now time.Time) ([]gen.OnCallWarning, error) {
	organization := callerOf(ctx).OrganizationID
	shifts, _, err := a.shifts(ctx, id, now, now.Add(warningsAhead))
	if err != nil {
		return nil, err
	}
	var people []string
	starts := map[string]time.Time{}
	for _, shift := range shifts {
		if _, found := starts[shift.Participant]; !found {
			starts[shift.Participant] = shift.Start
			people = append(people, shift.Participant)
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
