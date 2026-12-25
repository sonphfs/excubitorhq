// SPDX-License-Identifier: Apache-2.0

package httpapi

import (
	"context"
	"errors"
	"math"
	"net/http"
	"strconv"
	"strings"

	"github.com/sonphfs/excubitorhq/internal/httpapi/gen"
	"github.com/sonphfs/excubitorhq/internal/store"
)

func toUnmappableEvent(e store.UnmappableEvent) gen.UnmappableEvent {
	return gen.UnmappableEvent{Id: e.ID, ReceivedAt: e.ReceivedAt, ContentType: optional(e.ContentType), PayloadSize: e.PayloadSize, Error: e.Error}
}

func (a *api) ListUnmappableEvents(ctx context.Context, r gen.ListUnmappableEventsRequestObject) (gen.ListUnmappableEventsResponseObject, error) {
	organization, id := callerOf(ctx).OrganizationID, r.IntegrationId.String()
	if _, err := a.Store.Source(ctx, organization, id); err != nil {
		return nil, integrationError(ctx, err)
	}
	items, next, err := list(ctx, r.Params.Cursor, r.Params.Limit, toUnmappableEvent, func(after string, limit int32) ([]store.UnmappableEvent, error) {
		before := int64(math.MaxInt64)
		if after != "" {
			var err error
			if before, err = strconv.ParseInt(after, 10, 64); err != nil {
				return nil, badCursor(ctx)
			}
		}
		return a.Store.UnmappableEvents(ctx, organization, id, before, limit)
	}, func(e store.UnmappableEvent) string { return strconv.FormatInt(e.ID, 10) })
	if err != nil {
		return nil, err
	}
	return gen.ListUnmappableEvents200JSONResponse{Items: items, NextCursor: next}, nil
}

func (a *api) GetUnmappableEvent(ctx context.Context, r gen.GetUnmappableEventRequestObject) (gen.GetUnmappableEventResponseObject, error) {
	organization, id := callerOf(ctx).OrganizationID, r.IntegrationId.String()
	if _, err := a.Store.Source(ctx, organization, id); err != nil {
		return nil, integrationError(ctx, err)
	}
	e, err := a.Store.UnmappableEvent(ctx, organization, id, r.EventId)
	if errors.Is(err, store.ErrNotFound) {
		return nil, newProblem(ctx, http.StatusNotFound, "not_found", "This integration has no such event.")
	}
	if err != nil {
		return nil, err
	}
	return gen.GetUnmappableEvent200JSONResponse{
		Id: e.ID, ReceivedAt: e.ReceivedAt, ContentType: optional(e.ContentType), PayloadSize: e.PayloadSize, Error: e.Error,
		Payload: strings.ToValidUTF8(string(e.Payload), "\uFFFD"),
	}, nil
}
