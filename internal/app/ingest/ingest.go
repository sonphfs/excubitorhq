// SPDX-License-Identifier: Apache-2.0

// Package ingest receives alerts over HTTP. It answers 202 only after the
// payload is committed, and it does not look into the payload.
package ingest

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/sonphfs/excubitorhq/internal/clock"
	"github.com/sonphfs/excubitorhq/internal/store"
)

// Path is where the endpoints begin. After it comes the format, and then the
// token if the source cannot send a header (api/openapi.yaml).
const Path = "/v1/ingest/"

const (
	// maxPayload is the default body limit of the API contract.
	maxPayload = 1 << 20
	// minToken is shorter than every token. It saves a query.
	minToken = 32
)

// formats are the known sources. The integration decides how the engine reads
// a payload, not the path: an alert at the wrong path is not lost.
var formats = []string{"generic", "alertmanager", "grafana"}

// Tokens finds the integration of a token.
type Tokens interface {
	// IntegrationOfToken returns store.ErrNotFound for a token that does not
	// work.
	IntegrationOfToken(ctx context.Context, token string, now time.Time) (store.Integration, error)
}

// Events keeps received payloads. Batcher does.
type Events interface {
	Insert(ctx context.Context, organizationID string, event store.NewEvent) (int64, error)
}

// Handler accepts alerts on every path that begins with Path.
type Handler struct {
	Tokens Tokens
	Events Events
	Clock  clock.Clock
	Logger *slog.Logger
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	format, token, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, Path), "/")
	if !slices.Contains(formats, format) {
		problem(w, http.StatusNotFound, "Send alerts to "+Path+"generic, "+Path+"alertmanager or "+Path+"grafana.")
		return
	}
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		problem(w, http.StatusMethodNotAllowed, "")
		return
	}
	logger := h.Logger.With("request_id", rand.Text())
	if token == "" {
		token = bearer(r)
	}
	integration, err := h.integration(r.Context(), token)
	if errors.Is(err, store.ErrNotFound) {
		w.Header().Set("WWW-Authenticate", "Bearer")
		problem(w, http.StatusUnauthorized, "Send a valid integration token as \"Authorization: Bearer <token>\", or as the last part of the URL.")
		return
	}
	if err != nil {
		logger.Error("token not checked", "error", err.Error())
		unavailable(w)
		return
	}
	payload, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxPayload))
	if _, tooLarge := errors.AsType[*http.MaxBytesError](err); tooLarge {
		problem(w, http.StatusRequestEntityTooLarge, "The payload is larger than 1 MiB.")
		return
	}
	if err != nil {
		problem(w, http.StatusBadRequest, "The body could not be read.")
		return
	}

	logger = logger.With("organization_id", integration.OrganizationID, "integration_id", integration.ID)
	id, err := h.Events.Insert(r.Context(), integration.OrganizationID, store.NewEvent{
		IntegrationID: integration.ID, ReceivedAt: h.Clock.Now(), ContentType: r.Header.Get("Content-Type"), Payload: payload,
	})
	if err != nil {
		logger.Error("event not stored", "error", err.Error())
		unavailable(w)
		return
	}
	logger.Debug("event stored", "alert_event_id", id)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusAccepted)
	_, _ = io.WriteString(w, `{"status":"accepted"}`+"\n") // the event is safe either way
}

func bearer(r *http.Request) string {
	scheme, token, _ := strings.Cut(r.Header.Get("Authorization"), " ")
	if !strings.EqualFold(scheme, "Bearer") {
		return ""
	}
	return token
}

func (h *Handler) integration(ctx context.Context, token string) (store.Integration, error) {
	if len(token) < minToken {
		return store.Integration{}, store.ErrNotFound
	}
	return h.Tokens.IntegrationOfToken(ctx, token, h.Clock.Now())
}

func unavailable(w http.ResponseWriter) {
	w.Header().Set("Retry-After", "5")
	problem(w, http.StatusServiceUnavailable, "The alert was not stored. Send it again.")
}

// problem writes an RFC 9457 answer.
func problem(w http.ResponseWriter, status int, detail string) {
	body := map[string]any{"type": "about:blank", "title": http.StatusText(status), "status": status}
	if detail != "" {
		body["detail"] = detail
	}
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body) // the caller may have gone away
}
