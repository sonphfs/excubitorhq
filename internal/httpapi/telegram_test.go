// SPDX-License-Identifier: Apache-2.0

package httpapi_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/sonphfs/excubitorhq/internal/httpapi"
	"github.com/sonphfs/excubitorhq/internal/store"
)

type botNamed string

func (b botNamed) Username(context.Context) (string, error) {
	if b == "" {
		return "", errors.New("telegram: status 502")
	}
	return string(b), nil
}

func TestATelegramLinkCode(t *testing.T) {
	t.Parallel()
	for _, bot := range []httpapi.Bot{botNamed("pager_bot"), botNamed(""), nil} {
		f := newSignInWith(t, bot)
		cookie, csrf := f.signIn(t, password)
		answer := must(f.with(t, "Cookie", cookie, "X-CSRF-Token", csrf).CreateTelegramLinkCodeWithResponse(t.Context()))
		if bot == nil {
			wantCode(t, "without a bot", answer.ApplicationproblemJSON409, "telegram_not_configured")
			continue
		}
		if answer.JSON201 == nil {
			t.Fatalf("%d %s", answer.StatusCode(), answer.Body)
		}
		got := answer.JSON201
		same(t, "Cache-Control", answer.HTTPResponse.Header.Get("Cache-Control"), "no-store")
		same(t, "the end", got.ExpiresAt.UTC(), at.Add(15*time.Minute))
		switch {
		case bot == botNamed(""):
			if got.Url != nil {
				t.Errorf("a link without the name of the bot: %s", *got.Url)
			}
		case got.Url == nil || *got.Url != "https://t.me/pager_bot?start="+got.Code:
			t.Errorf("link %v for the code %s", got.Url, got.Code)
		}

		user, err := f.store.LinkChatAccount(t.Context(), store.Default.OrganizationID, got.Code, store.ChatAccount{Provider: "telegram", ID: "5"}, at)
		if err != nil || user.ID != f.admin.ID {
			t.Errorf("the code belongs to %+v, %v", user, err)
		}

		raw, _, err := f.store.CreateAPIToken(t.Context(), store.Default.OrganizationID, f.admin.ID, "x", at)
		if err != nil {
			t.Fatal(err)
		}
		wantCode(t, "with an API token", must(f.with(t, "Authorization", "Bearer "+raw).CreateTelegramLinkCodeWithResponse(t.Context())).ApplicationproblemJSON403, "session_required")
	}
}
