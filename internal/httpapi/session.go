// SPDX-License-Identifier: Apache-2.0

package httpapi

import (
	"context"
	"crypto/subtle"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/sonphfs/excubitorhq/internal/auth"
	"github.com/sonphfs/excubitorhq/internal/clock"
	"github.com/sonphfs/excubitorhq/internal/httpapi/gen"
	"github.com/sonphfs/excubitorhq/internal/platform/token"
	"github.com/sonphfs/excubitorhq/internal/store"
)

const (
	// A browser takes a cookie with the prefix __Host- only over HTTPS and
	// from the host itself, so no other host of the domain can set it.
	sessionCookie   = "__Host-excubitor_session"
	sessionLifetime = 7 * 24 * time.Hour
	csrfHeader      = "X-CSRF-Token"
	signInPath      = baseURL + "/session"
)

// errUnauthenticated means that a request proves no caller.
var errUnauthenticated = errors.New("unauthenticated")

// Authenticate returns the function for Config that reads the API token or
// the session of a request. A request with the header Authorization is
// judged by that alone.
func Authenticate(s *store.Store, c clock.Clock) func(*http.Request) (Caller, error) {
	return func(r *http.Request) (Caller, error) {
		if header := r.Header.Get("Authorization"); header != "" {
			raw, found := strings.CutPrefix(header, "Bearer ")
			// Another kind of token is not even looked up.
			if !found || !strings.HasPrefix(raw, token.API) {
				return Caller{}, errUnauthenticated
			}
			who, err := s.UserOfAPIToken(r.Context(), raw, c.Now())
			if errors.Is(err, store.ErrNotFound) {
				return Caller{}, errUnauthenticated
			}
			return Caller{OrganizationID: who.OrganizationID, UserID: who.UserID, Role: who.Role, apiToken: who.APITokenID, scope: who.Scope}, err
		}
		cookie, err := r.Cookie(sessionCookie)
		if err != nil {
			return Caller{}, errUnauthenticated
		}
		who, err := s.UserOfSession(r.Context(), cookie.Value, c.Now())
		if errors.Is(err, store.ErrNotFound) {
			return Caller{}, errUnauthenticated
		}
		if err != nil {
			return Caller{}, err
		}
		if !safe(r.Method) && subtle.ConstantTimeCompare([]byte(r.Header.Get(csrfHeader)), []byte(csrfToken(cookie.Value))) != 1 {
			return Caller{}, newProblem(r.Context(), http.StatusForbidden, "csrf_token_invalid",
				"A change with a session needs the header "+csrfHeader+" with the csrf_token of the session.")
		}
		return Caller{OrganizationID: who.OrganizationID, UserID: who.UserID, Role: who.Role, session: cookie.Value}, nil
	}
}

func safe(method string) bool { return method == http.MethodGet || method == http.MethodHead }

// csrfToken belongs to one session and does not tell its value. Another
// website can make a browser send the cookie, but cannot read this.
func csrfToken(session string) string { return token.Text("csrf:" + session) }

func sessionCookieOf(value string, lifetime time.Duration) *string {
	maxAge := int(lifetime.Seconds())
	if maxAge == 0 {
		maxAge = -1 // written as 0: delete it now
	}
	text := (&http.Cookie{
		Name: sessionCookie, Value: value, Path: "/", MaxAge: maxAge, HttpOnly: true, Secure: true, SameSite: http.SameSiteStrictMode,
	}).String()
	return &text
}

// checkPassword returns the ID and the password hash of the user if the
// password is right. It answers the same, after the same time, whether the
// user does not exist, has no password or has another one.
func (a *api) checkPassword(ctx context.Context, organizationID, email, password string) (userID, hash string, err error) {
	address, _ := ctx.Value(addressKey).(string)
	if wait := a.attempts.Take(address, email); wait > 0 {
		p := newProblem(ctx, http.StatusTooManyRequests, "too_many_attempts", "Too many attempts. Wait before the next one.")
		p.retryAfter = wait
		return "", "", p
	}
	userID, hash, err = a.Store.Password(ctx, organizationID, email)
	if err != nil {
		return "", "", err
	}
	ok, err := auth.CheckPassword(ctx, password, hash)
	if err != nil {
		return "", "", err
	}
	if !ok {
		a.Logger.WarnContext(ctx, "wrong password or unknown user", "request_id", requestID(ctx), "address", address)
		// Also for an unknown address, or the time would tell which ones exist.
		if err := a.refused(ctx, userID); err != nil {
			return "", "", err
		}
		return "", "", signInFailed(ctx)
	}
	a.attempts.Forget(address, email)
	return userID, hash, nil
}

func signInFailed(ctx context.Context) error {
	return newProblem(ctx, http.StatusUnauthorized, "sign_in_failed", "The email address or the password is wrong.")
}

func (a *api) CreateSession(ctx context.Context, r gen.CreateSessionRequestObject) (gen.CreateSessionResponseObject, error) {
	// There is one organization until 1.0 (ADR-0009).
	organization, now := store.Default.OrganizationID, a.Clock.Now()
	email, err := auth.NormalizeEmail(r.Body.Email)
	if err != nil {
		return nil, signInFailed(ctx)
	}
	id, hash, err := a.checkPassword(ctx, organization, email, r.Body.Password)
	if err != nil {
		return nil, err
	}
	var raw string
	var user store.User
	err = a.change(ctx, func(ctx context.Context) (err error) {
		entryOf(ctx).by(id)
		raw, err = a.Store.CreateSession(ctx, organization, id, hash, now, now.Add(sessionLifetime))
		if errors.Is(err, store.ErrNotFound) { // the password has just changed
			return signInFailed(ctx)
		}
		if err != nil {
			return err
		}
		user, err = a.Store.User(ctx, organization, id)
		return err
	})
	if err != nil {
		return nil, err
	}
	return gen.CreateSession201JSONResponse{
		Body:    gen.Session{User: toUser(user), CsrfToken: csrfToken(raw)},
		Headers: gen.CreateSession201ResponseHeaders{SetCookie: sessionCookieOf(raw, sessionLifetime), CacheControl: new("no-store")},
	}, nil
}

func (a *api) GetSession(ctx context.Context, _ gen.GetSessionRequestObject) (gen.GetSessionResponseObject, error) {
	caller := callerOf(ctx)
	if caller.session == "" {
		return nil, noSession(ctx)
	}
	user, err := a.Store.User(ctx, caller.OrganizationID, caller.UserID)
	if err != nil {
		return nil, err
	}
	return gen.GetSession200JSONResponse{
		Body:    gen.Session{User: toUser(user), CsrfToken: csrfToken(caller.session)},
		Headers: gen.GetSession200ResponseHeaders{CacheControl: new("no-store")},
	}, nil
}

func (a *api) DeleteSession(ctx context.Context, _ gen.DeleteSessionRequestObject) (gen.DeleteSessionResponseObject, error) {
	caller := callerOf(ctx)
	if caller.session == "" {
		return nil, noSession(ctx)
	}
	if err := a.Store.EndSession(ctx, caller.OrganizationID, caller.session); err != nil {
		return nil, err
	}
	return gen.DeleteSession204Response{Headers: gen.DeleteSession204ResponseHeaders{SetCookie: sessionCookieOf("", 0)}}, nil
}

func noSession(ctx context.Context) error {
	return newProblem(ctx, http.StatusNotFound, "not_found", "This request was not made with a session.")
}

func (a *api) ChangePassword(ctx context.Context, r gen.ChangePasswordRequestObject) (gen.ChangePasswordResponseObject, error) {
	var f fields
	if err := auth.CheckNewPassword(r.Body.NewPassword); err != nil {
		f.add("/new_password", err.Error())
	}
	if err := f.problem(ctx); err != nil {
		return nil, err
	}
	caller := callerOf(ctx)
	user, err := a.Store.User(ctx, caller.OrganizationID, caller.UserID)
	if err != nil {
		return nil, err
	}
	if _, _, err := a.checkPassword(ctx, caller.OrganizationID, user.Email, r.Body.CurrentPassword); err != nil {
		return nil, err
	}
	hash, err := auth.HashPassword(ctx, r.Body.NewPassword)
	if err != nil {
		return nil, err
	}
	err = a.change(ctx, func(ctx context.Context) error {
		return a.Store.SetPassword(ctx, caller.OrganizationID, caller.UserID, hash, a.Clock.Now())
	})
	if err != nil {
		return nil, err
	}
	return gen.ChangePassword204Response{Headers: gen.ChangePassword204ResponseHeaders{SetCookie: sessionCookieOf("", 0)}}, nil
}
