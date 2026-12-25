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
	return gen.ApiToken{Id: uuid.MustParse(t.ID), Name: t.Name, Prefix: t.Prefix, CreatedAt: t.CreatedAt}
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

func (a *api) CreateApiToken(ctx context.Context, r gen.CreateApiTokenRequestObject) (gen.CreateApiTokenResponseObject, error) {
	caller := callerOf(ctx)
	// Or whoever finds a token could make others that outlive it.
	if caller.session == "" {
		return nil, newProblem(ctx, http.StatusForbidden, "session_required", "Sign in to create a token. An API token cannot create another one.")
	}
	var f fields
	f.text("/name", r.Body.Name, maxTokenName)
	if err := f.problem(ctx); err != nil {
		return nil, err
	}
	raw, t, err := a.Store.CreateAPIToken(ctx, caller.OrganizationID, caller.UserID, r.Body.Name, a.Clock.Now())
	if err != nil {
		return nil, err
	}
	return gen.CreateApiToken201JSONResponse{
		Body:    gen.NewApiToken{Id: uuid.MustParse(t.ID), Name: t.Name, Prefix: t.Prefix, CreatedAt: t.CreatedAt, Token: raw},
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
