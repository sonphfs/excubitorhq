// SPDX-License-Identifier: Apache-2.0

package httpapi

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/sonphfs/excubitorhq/internal/httpapi/gen"
	"github.com/sonphfs/excubitorhq/internal/store"
)

const (
	maxServiceName = 100
	maxTier        = 20
	maxURL         = 2000
)

// tier checks a value that may be empty.
func (f *fields) tier(pointer string, value *string) {
	if value != nil && *value != "" {
		f.text(pointer, *value, maxTier)
	}
}

// link checks a URL that people open from a message. It may be empty.
func (f *fields) link(pointer string, value *string) {
	if value == nil || *value == "" {
		return
	}
	u, err := url.Parse(*value)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || utf8.RuneCountInString(*value) > maxURL {
		f.add(pointer, "must be an https URL without a user name, with at most 2000 characters")
	}
}

// optional returns nil for an empty text, which leaves the field out.
func optional(text string) *string {
	if text == "" {
		return nil
	}
	return &text
}

func toService(s store.Service) gen.Service {
	return gen.Service{
		Id: uuid.MustParse(s.ID), TeamId: uuid.MustParse(s.TeamID), Name: s.Name, Tier: optional(s.Tier), RunbookUrl: optional(s.RunbookURL),
		CreatedAt: s.CreatedAt, UpdatedAt: s.UpdatedAt,
	}
}

func serviceError(ctx context.Context, err error) error {
	switch {
	case errors.Is(err, store.ErrNotFound):
		return newProblem(ctx, http.StatusNotFound, "not_found", "This service does not exist.")
	case errors.Is(err, store.ErrTaken):
		return newProblem(ctx, http.StatusConflict, "name_taken", "Another service has this name.")
	case errors.Is(err, store.ErrInUse):
		return newProblem(ctx, http.StatusConflict, "in_use", "An integration still sends alerts about this service.")
	case errors.Is(err, store.ErrNoReference):
		return (&fields{{Pointer: "/team_id", Detail: "is not a team of the organization"}}).problem(ctx)
	}
	return err
}

func (a *api) ListServices(ctx context.Context, r gen.ListServicesRequestObject) (gen.ListServicesResponseObject, error) {
	items, next, err := list(ctx, r.Params.Cursor, r.Params.Limit, toService, func(after string, limit int32) ([]store.Service, error) {
		return a.Store.Services(ctx, callerOf(ctx).OrganizationID, after, limit)
	}, func(s store.Service) string { return s.Name })
	if err != nil {
		return nil, err
	}
	return gen.ListServices200JSONResponse{Items: items, NextCursor: next}, nil
}

func (a *api) CreateService(ctx context.Context, r gen.CreateServiceRequestObject) (gen.CreateServiceResponseObject, error) {
	var f fields
	f.text("/name", r.Body.Name, maxServiceName)
	f.tier("/tier", r.Body.Tier)
	f.link("/runbook_url", r.Body.RunbookUrl)
	if err := f.problem(ctx); err != nil {
		return nil, err
	}
	service, err := once(ctx, a, r.Params.IdempotencyKey, "createService", "", r.Body, func(s *store.Store) (gen.Service, error) {
		v := store.Service{TeamID: r.Body.TeamId.String(), Name: r.Body.Name}
		set(&v.Tier, r.Body.Tier)
		set(&v.RunbookURL, r.Body.RunbookUrl)
		return result(ctx, toService, serviceError)(s.CreateService(ctx, callerOf(ctx).OrganizationID, v, a.Clock.Now()))
	})
	if err != nil {
		return nil, err
	}
	location := baseURL + "/services/" + service.Id.String()
	return gen.CreateService201JSONResponse{Body: service, Headers: gen.CreateService201ResponseHeaders{Location: &location}}, nil
}

func (a *api) GetService(ctx context.Context, r gen.GetServiceRequestObject) (gen.GetServiceResponseObject, error) {
	service, err := result(ctx, toService, serviceError)(a.Store.Service(ctx, callerOf(ctx).OrganizationID, r.ServiceId.String()))
	if err != nil {
		return nil, err
	}
	return gen.GetService200JSONResponse(service), nil
}

func (a *api) UpdateService(ctx context.Context, r gen.UpdateServiceRequestObject) (gen.UpdateServiceResponseObject, error) {
	var f fields
	if r.Body.Name != nil {
		f.text("/name", *r.Body.Name, maxServiceName)
	}
	f.tier("/tier", r.Body.Tier)
	f.link("/runbook_url", r.Body.RunbookUrl)
	if err := f.problem(ctx); err != nil {
		return nil, err
	}
	id := r.ServiceId.String()
	service, err := once(ctx, a, r.Params.IdempotencyKey, "updateService", id, r.Body, func(s *store.Store) (gen.Service, error) {
		return result(ctx, toService, serviceError)(s.UpdateService(ctx, callerOf(ctx).OrganizationID, id, a.Clock.Now(), func(v *store.Service) {
			if r.Body.TeamId != nil {
				v.TeamID = r.Body.TeamId.String()
			}
			set(&v.Name, r.Body.Name)
			set(&v.Tier, r.Body.Tier)
			set(&v.RunbookURL, r.Body.RunbookUrl)
		}))
	})
	if err != nil {
		return nil, err
	}
	return gen.UpdateService200JSONResponse(service), nil
}

func (a *api) DeleteService(ctx context.Context, r gen.DeleteServiceRequestObject) (gen.DeleteServiceResponseObject, error) {
	if err := a.Store.DeleteService(ctx, callerOf(ctx).OrganizationID, r.ServiceId.String()); err != nil {
		return nil, serviceError(ctx, err)
	}
	return gen.DeleteService204Response{}, nil
}
