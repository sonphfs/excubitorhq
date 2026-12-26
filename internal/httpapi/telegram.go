// SPDX-License-Identifier: Apache-2.0

package httpapi

import (
	"context"
	"net/http"
	"net/url"
	"time"

	"github.com/sonphfs/excubitorhq/internal/httpapi/gen"
)

const (
	linkCodeLifetime = 15 * time.Minute
	usernameTimeout  = 3 * time.Second
)

// Bot is what the API knows about the Telegram bot of the server.
type Bot interface {
	// Username returns the name for links to the bot, without the @.
	Username(ctx context.Context) (string, error)
}

func (a *api) CreateTelegramLinkCode(ctx context.Context, _ gen.CreateTelegramLinkCodeRequestObject) (gen.CreateTelegramLinkCodeResponseObject, error) {
	caller := callerOf(ctx)
	// Or whoever finds a token could get the pages of its owner, and act for
	// them after the token is gone.
	if caller.session == "" {
		return nil, newProblem(ctx, http.StatusForbidden, "session_required", "Sign in to link a Telegram account. An API token cannot do this.")
	}
	if a.Telegram == nil {
		return nil, newProblem(ctx, http.StatusConflict, "telegram_not_configured", "The server has no Telegram bot. An operator sets its token.")
	}
	now := a.Clock.Now()
	expires := now.Add(linkCodeLifetime)
	var code string
	err := a.change(ctx, func(ctx context.Context) (err error) {
		code, err = a.Store.CreateLinkCode(ctx, caller.OrganizationID, caller.UserID, "telegram", now, expires)
		return err
	})
	if err != nil {
		return nil, err
	}
	body := gen.TelegramLinkCode{Code: code, ExpiresAt: expires}
	named, cancel := context.WithTimeout(ctx, usernameTimeout)
	defer cancel()
	if username, err := a.Telegram.Username(named); err == nil && username != "" {
		body.Url = new("https://t.me/" + url.PathEscape(username) + "?start=" + code)
	} else {
		// The code works without the link.
		a.Logger.WarnContext(ctx, "the name of the Telegram bot is unknown", "request_id", requestID(ctx), "error", err)
	}
	return gen.CreateTelegramLinkCode201JSONResponse{
		Body: body, Headers: gen.CreateTelegramLinkCode201ResponseHeaders{CacheControl: new("no-store")},
	}, nil
}
