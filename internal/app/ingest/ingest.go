// SPDX-License-Identifier: Apache-2.0

// Package ingest receives alerts over HTTP. It answers 202 only after the
// payload is committed, and it does not look into the payload.
package ingest

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/sonphfs/excubitorhq/internal/clock"
	"github.com/sonphfs/excubitorhq/internal/store"
)

// Path is the endpoint for the generic format (api/openapi.yaml).
const Path = "/v1/ingest/generic"

// maxPayload is the default body limit of the API contract.
const maxPayload = 1 << 20

// EventStore keeps received payloads.
type EventStore interface {
	InsertEvent(ctx context.Context, i store.Integration, receivedAt time.Time, contentType string, payload []byte) (int64, error)
}

// Handler accepts alerts of one integration.
type Handler struct {
	store       EventStore
	clock       clock.Clock
	logger      *slog.Logger
	integration store.Integration
	tokenHash   [sha256.Size]byte
}

// NewHandler returns a handler that accepts requests with this token.
func NewHandler(s EventStore, c clock.Clock, logger *slog.Logger, i store.Integration, token string) *Handler {
	return &Handler{store: s, clock: c, logger: logger, integration: i, tokenHash: sha256.Sum256([]byte(token))}
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		problem(w, http.StatusMethodNotAllowed, "")
		return
	}
	if !h.authorized(r) {
		w.Header().Set("WWW-Authenticate", "Bearer")
		problem(w, http.StatusUnauthorized, "Send the integration token as \"Authorization: Bearer <token>\".")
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

	logger := h.logger.With("request_id", rand.Text(),
		"organization_id", h.integration.OrganizationID, "integration_id", h.integration.ID)
	id, err := h.store.InsertEvent(r.Context(), h.integration, h.clock.Now(), r.Header.Get("Content-Type"), payload)
	if err != nil {
		logger.Error("event not stored", "error", err.Error())
		w.Header().Set("Retry-After", "5")
		problem(w, http.StatusServiceUnavailable, "The alert was not stored. Send it again.")
		return
	}
	logger.Debug("event stored", "alert_event_id", id)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusAccepted)
	_, _ = io.WriteString(w, `{"status":"accepted"}`+"\n") // the event is safe either way
}

func (h *Handler) authorized(r *http.Request) bool {
	scheme, token, found := strings.Cut(r.Header.Get("Authorization"), " ")
	if !found || !strings.EqualFold(scheme, "Bearer") {
		return false
	}
	hash := sha256.Sum256([]byte(token))
	return subtle.ConstantTimeCompare(hash[:], h.tokenHash[:]) == 1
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
