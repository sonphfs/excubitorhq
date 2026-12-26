// SPDX-License-Identifier: Apache-2.0

// Package httpapi implements the REST API on the server stub that is
// generated from api/openapi.yaml (ADR-0014). The conventions are in
// docs/design/api-contract.md.
package httpapi

import (
	"cmp"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/sonphfs/excubitorhq/internal/auth"
	"github.com/sonphfs/excubitorhq/internal/clock"
	"github.com/sonphfs/excubitorhq/internal/expr"
	"github.com/sonphfs/excubitorhq/internal/httpapi/gen"
	"github.com/sonphfs/excubitorhq/internal/platform/clientip"
	"github.com/sonphfs/excubitorhq/internal/store"
)

const (
	baseURL = "/v1"
	maxBody = 1 << 20
	// patience is how long a request may take, which is mostly the wait for
	// the database. A statement may take 10 seconds (cmd/excubitor/pools.go).
	patience = 15 * time.Second
)

// Caller is who sends a request.
type Caller struct {
	OrganizationID string
	UserID         string // empty for a service token
	Role           string // auth.Admin or auth.User

	session  string // the value of the cookie, if the request has one
	apiToken string // the ID of the API token, if the request has one
	scope    string // of that token
}

// id identifies the caller within the organization.
func (c Caller) id() string { return cmp.Or(c.UserID, c.apiToken) }

// Config holds what the API needs. Every field except Audit, Proxies and those
// of the channels is required.
type Config struct {
	Store  *store.Store
	Clock  clock.Clock
	Logger *slog.Logger
	// Audit receives a copy of every audit record. Nil means Logger.
	Audit *slog.Logger
	// Authenticate returns the caller of a request. A request that proves
	// none gets the answer 401 for an empty Caller. It decides before
	// anything else looks at the request, except for a sign-in.
	Authenticate func(*http.Request) (Caller, error)
	// Telegram is nil if the server has no bot.
	Telegram Bot
	// Proxies say truly where a request comes from.
	Proxies clientip.Proxies
	Slack   bool // the server has an app
}

type api struct {
	Config
	attempts *auth.Attempts
	browsers *http.CrossOriginProtection
	// Compiled expressions of the integrations.
	mappings   expr.Cache
	conditions expr.Conditions
}

var _ gen.StrictServerInterface = (*api)(nil)

// New returns the handler of every path under /v1, except the ingest
// endpoints (app/ingest).
func New(c Config) http.Handler {
	if c.Audit == nil {
		c.Audit = c.Logger
	}
	a := &api{Config: c, attempts: auth.NewAttempts(c.Clock), browsers: http.NewCrossOriginProtection()}
	router := chi.NewRouter()
	router.NotFound(func(w http.ResponseWriter, r *http.Request) {
		write(w, newProblem(r.Context(), http.StatusNotFound, "not_found", "This path does not exist."))
	})
	router.MethodNotAllowed(func(w http.ResponseWriter, r *http.Request) {
		write(w, newProblem(r.Context(), http.StatusMethodNotAllowed, "method_not_allowed", "This path does not take the method "+r.Method+"."))
	})
	strict := gen.NewStrictHandlerWithOptions(a, []gen.StrictMiddlewareFunc{a.audit, authorize}, gen.StrictHTTPServerOptions{
		RequestErrorHandlerFunc:  a.refuse,
		ResponseErrorHandlerFunc: a.fail,
	})
	gen.HandlerWithOptions(strict, gen.ChiServerOptions{BaseURL: baseURL, BaseRouter: router, ErrorHandlerFunc: a.refuse})
	return a.admit(router)
}

type contextKey int

const (
	requestIDKey contextKey = iota
	callerKey
	addressKey
	entryKey
)

func requestID(ctx context.Context) string {
	id, _ := ctx.Value(requestIDKey).(string)
	return id
}

func callerOf(ctx context.Context) Caller {
	c, ok := ctx.Value(callerKey).(Caller)
	if !ok {
		panic("httpapi: a handler runs without a caller")
	}
	return c
}

// admit lets only authenticated requests through.
func (a *api) admit(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), patience)
		defer cancel()
		ctx = context.WithValue(ctx, requestIDKey, rand.Text())
		ctx = context.WithValue(ctx, addressKey, clientip.Key(a.Proxies.Of(r)))
		r = r.WithContext(ctx)
		// A browser says when another website has caused a request. This also
		// protects the sign-in, which has no session yet.
		if a.browsers.Check(r) != nil {
			write(w, newProblem(ctx, http.StatusForbidden, "cross_origin", "Another website has sent this request."))
			return
		}
		if r.Method != http.MethodPost || r.URL.Path != signInPath {
			caller, err := a.Authenticate(r)
			if err != nil && !errors.Is(err, errUnauthenticated) {
				a.fail(w, r, err)
				return
			}
			if err != nil || caller.OrganizationID == "" || caller.id() == "" {
				write(w, newProblem(ctx, http.StatusUnauthorized, "unauthenticated", "Sign in, or send a valid API token."))
				return
			}
			r = r.WithContext(context.WithValue(ctx, callerKey, caller))
		}
		r.Body = http.MaxBytesReader(w, r.Body, maxBody)
		next.ServeHTTP(w, r)
	})
}

// refuse answers a request that the generated code could not read.
func (a *api) refuse(w http.ResponseWriter, r *http.Request, err error) {
	ctx := r.Context()
	if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
		write(w, newProblem(ctx, http.StatusRequestEntityTooLarge, "body_too_large", "The body is larger than 1 MiB."))
		return
	}
	detail := "The body is not the JSON that this operation expects."
	if name := parameterName(err); name != "" {
		detail = "The parameter " + name + " is not valid."
	}
	// The error can quote the input, so it goes to the log only.
	a.Logger.DebugContext(ctx, "request refused", "request_id", requestID(ctx), "error", err.Error())
	write(w, newProblem(ctx, http.StatusBadRequest, "malformed_request", detail))
}

func parameterName(err error) string {
	if e, ok := errors.AsType[*gen.InvalidParamFormatError](err); ok {
		return e.ParamName
	}
	if e, ok := errors.AsType[*gen.TooManyValuesForParamError](err); ok {
		return e.ParamName
	}
	return ""
}

// fail answers when a handler returns an error: a *problem as it is, and
// anything else as a failure of the database.
func (a *api) fail(w http.ResponseWriter, r *http.Request, err error) {
	ctx := r.Context()
	if p, ok := errors.AsType[*problem](err); ok {
		write(w, p)
		return
	}
	caller, _ := ctx.Value(callerKey).(Caller) // none in a sign-in
	a.Logger.ErrorContext(ctx, "request failed", "request_id", requestID(ctx),
		"organization_id", caller.OrganizationID, "error", err.Error())
	unavailable(ctx, w)
}

func unavailable(ctx context.Context, w http.ResponseWriter) {
	w.Header().Set("Retry-After", "5")
	write(w, newProblem(ctx, http.StatusServiceUnavailable, "unavailable", "The request could not be carried out. Send it again later."))
}

// Unavailable answers every request as New does without a database. It stands
// in while there is no store yet.
var Unavailable http.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
	unavailable(context.WithValue(r.Context(), requestIDKey, rand.Text()), w)
})

// once runs a change. With an Idempotency-Key, a repeat of the request gets
// the first result and changes nothing. The request is identified by the
// operation, the resource and the body.
func once[T any](ctx context.Context, a *api, key *string, operation, resource string, body any, do func(*store.Store) (T, error)) (T, error) {
	if key == nil {
		return do(a.Store)
	}
	var result T
	ran := false
	if n := len([]rune(*key)); n < 1 || n > 255 || !printable(*key) {
		return result, newProblem(ctx, http.StatusBadRequest, "malformed_request", "The Idempotency-Key must have 1 to 255 printable characters.")
	}
	request, err := json.Marshal([]any{operation, resource, body})
	if err != nil {
		return result, err
	}
	caller := callerOf(ctx)
	answer, err := a.Store.Once(ctx, store.IdempotentRequest{
		OrganizationID: caller.OrganizationID, UserID: caller.id(), Key: *key, Hash: sha256.Sum256(request),
	}, a.Clock.Now(), func(tx *store.Store) ([]byte, error) {
		ran = true
		result, err := do(tx)
		if err != nil {
			return nil, err
		}
		return json.Marshal(result)
	})
	switch {
	case errors.Is(err, store.ErrKeyInUse):
		return result, newProblem(ctx, http.StatusConflict, "idempotency_key_in_use", "The first request with this Idempotency-Key is still running.")
	case errors.Is(err, store.ErrKeyReused):
		return result, newProblem(ctx, http.StatusUnprocessableEntity, "idempotency_key_reused", "This Idempotency-Key was used for a different request.")
	case err != nil:
		return result, err
	}
	if !ran {
		nothingChanged(ctx)
	}
	return result, json.Unmarshal(answer, &result)
}
