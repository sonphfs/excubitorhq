// SPDX-License-Identifier: Apache-2.0

// Package ingest receives alerts over HTTP. It answers 202 only after the
// payload is committed, and it does not look into the payload.
package ingest

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/sonphfs/excubitorhq/internal/clock"
	"github.com/sonphfs/excubitorhq/internal/platform/obs"
	"github.com/sonphfs/excubitorhq/internal/store"
)

// Path is where the endpoints begin. After it comes the format, and then the
// token if the source cannot send a header (api/openapi.yaml).
const Path = "/v1/ingest/"

const (
	// maxDepth is how deep a JSON payload may be nested. Those of
	// Alertmanager and Grafana have 4 levels.
	maxDepth = 100
	// minToken is shorter than every token. It saves a query.
	minToken = 32
	// patience is how long a source waits for the database, twice at most.
	// Without a limit all requests of an outage would pile up.
	patience = 10 * time.Second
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

// NoDatabase is the Tokens of a handler that stands in while there is no
// store yet: it answers 503, and counts it.
var NoDatabase Tokens = noDatabase{}

type noDatabase struct{}

func (noDatabase) IntegrationOfToken(context.Context, string, time.Time) (store.Integration, error) {
	return store.Integration{}, errors.New("the database cannot be used yet")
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
	// MaxBody is the largest payload in bytes.
	MaxBody int64
	Limits  *Limits            // nil for none
	Metrics *obs.IngestMetrics // may be nil
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	began, reading := h.Clock.Now(), time.Duration(0)
	format, token, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, Path), "/")
	if !slices.Contains(formats, format) {
		h.Metrics.Rejected(obs.RejectedUnknownPath) // and no more: the path is a text from outside
		problem(w, http.StatusNotFound, "Send alerts to "+Path+"generic, "+Path+"alertmanager or "+Path+"grafana.")
		return
	}
	answered := func(status int) { h.Metrics.Answered(obs.Source(format), status, h.Clock.Now().Sub(began)-reading) }
	refuse := func(status int, reason obs.Rejection, detail string) {
		problem(w, status, detail)
		h.Metrics.Rejected(reason)
		answered(status)
	}
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		refuse(http.StatusMethodNotAllowed, obs.RejectedWrongMethod, "")
		return
	}
	logger := h.Logger.With("request_id", rand.Text())
	if token == "" {
		token = bearer(r)
	}
	tooMany := func(wait time.Duration, ofIntegration bool) {
		reason, detail := obs.RejectedAddressRate, "Too many requests without a valid token come from this address."
		if ofIntegration {
			reason, detail = obs.RejectedIntegrationRate, "This integration sends too many requests. Send the alert again later."
		}
		retryAfter(w, wait)
		refuse(http.StatusTooManyRequests, reason, detail)
	}
	if wait, ofIntegration := h.Limits.before(r, token, began); wait > 0 {
		tooMany(wait, ofIntegration)
		return
	}
	integration, err := h.integration(r.Context(), token)
	if !errors.Is(err, store.ErrNotFound) {
		h.Limits.valid(r)
	}
	if errors.Is(err, store.ErrNotFound) {
		w.Header().Set("WWW-Authenticate", "Bearer")
		refuse(http.StatusUnauthorized, obs.RejectedUnauthenticated, "Send a valid integration token as \"Authorization: Bearer <token>\", or as the last part of the URL.")
		return
	}
	if err != nil {
		logger.Error("token not checked", "error", err.Error())
		unavailable(w)
		answered(http.StatusServiceUnavailable)
		return
	}
	arriving := h.Clock.Now()
	if wait := h.Limits.after(token, integration.ID, arriving); wait > 0 {
		tooMany(wait, true)
		return
	}
	overQuota := func(size int) bool {
		wait := h.Limits.overQuota(integration, size, arriving)
		if wait > 0 {
			retryAfter(w, wait)
			refuse(http.StatusTooManyRequests, obs.RejectedQuota, "This integration has used up its quota for today, which ends at midnight UTC.")
		}
		return wait > 0
	}
	if overQuota(0) {
		return
	}
	payload, err := io.ReadAll(http.MaxBytesReader(w, r.Body, h.MaxBody))
	reading = h.Clock.Now().Sub(arriving)
	if _, tooLarge := errors.AsType[*http.MaxBytesError](err); tooLarge {
		refuse(http.StatusRequestEntityTooLarge, obs.RejectedTooLarge, fmt.Sprintf("The payload is larger than %d bytes.", h.MaxBody))
		return
	}
	if timeout, ok := errors.AsType[net.Error](err); ok && timeout.Timeout() {
		refuse(http.StatusRequestTimeout, obs.RejectedTooSlow, "The payload did not arrive in time.")
		return
	}
	if err != nil {
		refuse(http.StatusBadRequest, obs.RejectedUnreadable, "The body could not be read.")
		return
	}
	if overQuota(len(payload)) {
		return
	}
	if tooDeep(payload) {
		refuse(http.StatusBadRequest, obs.RejectedTooDeep, fmt.Sprintf("The JSON is nested deeper than %d levels.", maxDepth))
		return
	}

	logger = logger.With("organization_id", integration.OrganizationID, "integration_id", integration.ID)
	storing, cancel := context.WithTimeout(r.Context(), patience)
	defer cancel()
	id, err := h.Events.Insert(storing, integration.OrganizationID, store.NewEvent{
		IntegrationID: integration.ID, ReceivedAt: h.Clock.Now(), ContentType: r.Header.Get("Content-Type"), Payload: payload,
	})
	if err != nil {
		logger.Error("event not stored", "error", err.Error())
		unavailable(w)
		answered(http.StatusServiceUnavailable)
		return
	}
	h.Limits.stored(integration, len(payload), arriving)
	logger.Debug("event stored", "alert_event_id", id)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusAccepted)
	_, _ = io.WriteString(w, `{"status":"accepted"}`+"\n") // the event is safe either way
	answered(http.StatusAccepted)
}

// tooDeep reports whether JSON is nested too deep to be worth reading. Other
// text is not: the engine refuses it by its first character.
func tooDeep(payload []byte) bool {
	text := bytes.TrimLeft(payload, " \t\r\n")
	if len(text) == 0 || text[0] != '{' && text[0] != '[' {
		return false
	}
	depth, inString := 0, false
	for i := 0; i < len(text); i++ {
		switch c := text[i]; {
		case inString && c == '\\':
			i++ // the next character does not end the string
		case c == '"':
			inString = !inString
		case inString:
		case c == '{' || c == '[':
			if depth++; depth > maxDepth {
				return true
			}
		case c == '}' || c == ']':
			depth--
		}
	}
	return false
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
	ctx, cancel := context.WithTimeout(ctx, patience)
	defer cancel()
	return h.Tokens.IntegrationOfToken(ctx, token, h.Clock.Now())
}

// retryAfter rounds up: a header has whole seconds only.
func retryAfter(w http.ResponseWriter, wait time.Duration) {
	w.Header().Set("Retry-After", strconv.Itoa(int((wait+time.Second-1)/time.Second)))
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
