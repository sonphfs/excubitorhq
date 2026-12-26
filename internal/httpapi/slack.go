// SPDX-License-Identifier: Apache-2.0

package httpapi

import (
	"context"
	"net/http"

	"github.com/sonphfs/excubitorhq/internal/httpapi/gen"
)

func (a *api) CreateSlackLinkCode(ctx context.Context, _ gen.CreateSlackLinkCodeRequestObject) (gen.CreateSlackLinkCodeResponseObject, error) {
	caller := callerOf(ctx)
	if caller.session == "" { // as for Telegram
		return nil, newProblem(ctx, http.StatusForbidden, "session_required", "Sign in to link a Slack account. An API token cannot do this.")
	}
	if !a.Slack {
		return nil, newProblem(ctx, http.StatusConflict, "slack_not_configured", "The server has no Slack app. An operator sets its token.")
	}
	now := a.Clock.Now()
	expires := now.Add(linkCodeLifetime)
	code, err := a.Store.CreateLinkCode(ctx, caller.OrganizationID, caller.UserID, "slack", now, expires)
	if err != nil {
		return nil, err
	}
	return gen.CreateSlackLinkCode201JSONResponse{
		Body:    gen.SlackLinkCode{Code: code, Command: "/excubitor link " + code, ExpiresAt: expires},
		Headers: gen.CreateSlackLinkCode201ResponseHeaders{CacheControl: new("no-store")},
	}, nil
}
