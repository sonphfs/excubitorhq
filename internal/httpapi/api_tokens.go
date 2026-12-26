// SPDX-License-Identifier: Apache-2.0

package httpapi

import (
	"context"
	"errors"
	"net/http"

	"github.com/google/uuid"

	"github.com/sonphfs/excubitorhq/internal/httpapi/gen"
	"github.com/sonphfs/excubitorhq/internal/store"
)

const maxTokenName = 80

func toAPIToken(t store.APIToken) gen.ApiToken {
	return gen.ApiToken{
		Id: uuid.MustParse(t.ID), Name: t.Name, Scope: gen.ApiTokenScope(t.Scope), Prefix: t.Prefix,
		CreatedAt: t.CreatedAt, ExpiresAt: t.ExpiresAt, LastUsedAt: t.LastUsedAt,
	}
}

func (a *api) ListApiTokens(ctx context.Context, r gen.ListApiTokensRequestObject) (gen.ListApiTokensResponseObject, error) {
	caller := callerOf(ctx)
	items, next, err := list(ctx, r.Params.Cursor, r.Params.Limit, toAPIToken, func(after string, limit int32) ([]store.APIToken, error) {
		return a.Store.APITokens(ctx, caller.OrganizationID, caller.UserID, after, limit)
	}, func(t store.APIToken) string { return t.ID })
	if err != nil {
		return nil, err
	}
	return gen.ListApiTokens200JSONResponse{Items: items, NextCursor: next}, nil
}

// newToken checks a request for a token and stores it.
func (a *api) newToken(ctx context.Context, f *fields, t store.APIToken, scope *string) (string, store.APIToken, error) {
	caller := callerOf(ctx)
	// Or whoever finds a token could make others that outlive it.
	if caller.session == "" {
		return "", t, newProblem(ctx, http.StatusForbidden, "session_required", "Sign in to create a token. An API token cannot create another one.")
	}
	f.text("/name", t.Name, maxTokenName)
	t.Scope = store.ScopeWrite
	set(&t.Scope, scope)
	if t.Scope != store.ScopeRead && t.Scope != store.ScopeWrite {
		f.add("/scope", "must be read or write")
	}
	now := a.Clock.Now()
	if t.ExpiresAt != nil && !t.ExpiresAt.After(now) {
		f.add("/expires_at", "must be in the future")
	}
	if err := f.problem(ctx); err != nil {
		return "", t, err
	}
	return a.Store.AddAPIToken(ctx, caller.OrganizationID, t, now)
}

func (a *api) CreateApiToken(ctx context.Context, r gen.CreateApiTokenRequestObject) (gen.CreateApiTokenResponseObject, error) {
	raw, t, err := a.newToken(ctx, &fields{}, store.APIToken{UserID: callerOf(ctx).UserID, Name: r.Body.Name, ExpiresAt: r.Body.ExpiresAt}, (*string)(r.Body.Scope))
	if err != nil {
		return nil, err
	}
	return gen.CreateApiToken201JSONResponse{
		Body: gen.NewApiToken{
			Id: uuid.MustParse(t.ID), Name: t.Name, Scope: gen.NewApiTokenScope(t.Scope), Prefix: t.Prefix, CreatedAt: t.CreatedAt, ExpiresAt: t.ExpiresAt, Token: raw,
		},
		Headers: gen.CreateApiToken201ResponseHeaders{CacheControl: new("no-store")},
	}, nil
}

func (a *api) DeleteApiToken(ctx context.Context, r gen.DeleteApiTokenRequestObject) (gen.DeleteApiTokenResponseObject, error) {
	caller := callerOf(ctx)
	err := a.Store.DeleteAPIToken(ctx, caller.OrganizationID, caller.UserID, r.ApiTokenId.String())
	if errors.Is(err, store.ErrNotFound) {
		return nil, newProblem(ctx, http.StatusNotFound, "not_found", "You have no such token.")
	}
	if err != nil {
		return nil, err
	}
	return gen.DeleteApiToken204Response{}, nil
}

func toServiceToken(t store.APIToken) gen.ServiceToken {
	return gen.ServiceToken{
		Id: uuid.MustParse(t.ID), Name: t.Name, Role: gen.ServiceTokenRole(t.Role), Scope: gen.ServiceTokenScope(t.Scope), Prefix: t.Prefix,
		CreatedAt: t.CreatedAt, ExpiresAt: t.ExpiresAt, LastUsedAt: t.LastUsedAt,
	}
}

func (a *api) ListServiceTokens(ctx context.Context, r gen.ListServiceTokensRequestObject) (gen.ListServiceTokensResponseObject, error) {
	items, next, err := list(ctx, r.Params.Cursor, r.Params.Limit, toServiceToken, func(after string, limit int32) ([]store.APIToken, error) {
		return a.Store.ServiceTokens(ctx, callerOf(ctx).OrganizationID, after, limit)
	}, func(t store.APIToken) string { return t.ID })
	if err != nil {
		return nil, err
	}
	return gen.ListServiceTokens200JSONResponse{Items: items, NextCursor: next}, nil
}

func (a *api) CreateServiceToken(ctx context.Context, r gen.CreateServiceTokenRequestObject) (gen.CreateServiceTokenResponseObject, error) {
	var f fields
	f.role("/role", gen.UserRole(r.Body.Role))
	raw, t, err := a.newToken(ctx, &f, store.APIToken{Role: string(r.Body.Role), Name: r.Body.Name, ExpiresAt: r.Body.ExpiresAt}, (*string)(r.Body.Scope))
	if err != nil {
		return nil, err
	}
	return gen.CreateServiceToken201JSONResponse{
		Body: gen.NewServiceToken{
			Id: uuid.MustParse(t.ID), Name: t.Name, Role: gen.NewServiceTokenRole(t.Role), Scope: gen.NewServiceTokenScope(t.Scope), Prefix: t.Prefix,
			CreatedAt: t.CreatedAt, ExpiresAt: t.ExpiresAt, Token: raw,
		},
		Headers: gen.CreateServiceToken201ResponseHeaders{CacheControl: new("no-store")},
	}, nil
}

func (a *api) DeleteServiceToken(ctx context.Context, r gen.DeleteServiceTokenRequestObject) (gen.DeleteServiceTokenResponseObject, error) {
	err := a.Store.DeleteServiceToken(ctx, callerOf(ctx).OrganizationID, r.ServiceTokenId.String())
	if errors.Is(err, store.ErrNotFound) {
		return nil, newProblem(ctx, http.StatusNotFound, "not_found", "This service token does not exist.")
	}
	if err != nil {
		return nil, err
	}
	return gen.DeleteServiceToken204Response{}, nil
}
