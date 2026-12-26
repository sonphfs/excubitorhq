// SPDX-License-Identifier: Apache-2.0

package ingest

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sonphfs/excubitorhq/internal/apiclient"
	"github.com/sonphfs/excubitorhq/internal/clock"
	"github.com/sonphfs/excubitorhq/internal/platform/obs"
	"github.com/sonphfs/excubitorhq/internal/store"
)

const token = "a-made-up-token-of-32-characters" //nolint:gosec // not a real token

const maxPayload = 1 << 20

// fakeStore knows one token.
type fakeStore struct {
	payloads            []string
	lookups             int
	lookupErr, storeErr error
}

func (s *fakeStore) IntegrationOfToken(_ context.Context, sent string, _ time.Time) (store.Integration, error) {
	s.lookups++
	if s.lookupErr != nil {
		return store.Integration{}, s.lookupErr
	}
	if sent != token {
		return store.Integration{}, store.ErrNotFound
	}
	return store.Default, nil
}

func (s *fakeStore) Insert(_ context.Context, organizationID string, e store.NewEvent) (int64, error) {
	if organizationID != store.Default.OrganizationID || e.IntegrationID != store.Default.ID {
		return 0, errors.New("another integration")
	}
	if s.storeErr != nil {
		return 0, s.storeErr
	}
	s.payloads = append(s.payloads, string(e.Payload))
	return 1, nil
}

// AC-N15-01 and 02.
func TestAnswers(t *testing.T) {
	const good = "Bearer " + token
	down := errors.New("down: secret detail")
	for _, tt := range []struct {
		name, method, path, auth, body string
		lookupErr, storeErr            error
		want, stored                   int
		lookups                        int
		reason                         string // why it was rejected
	}{
		{name: "accepted", path: "generic", auth: good, body: `{"title":"x"}`, want: 202, stored: 1, lookups: 1},
		{name: "scheme in lower case", path: "generic", auth: "bearer " + token, body: `{}`, want: 202, stored: 1, lookups: 1},
		{name: "Alertmanager", path: "alertmanager", auth: good, body: `{}`, want: 202, stored: 1, lookups: 1},
		{name: "Grafana", path: "grafana", auth: good, body: `{}`, want: 202, stored: 1, lookups: 1},
		{name: "token in the URL", path: "grafana/" + token, body: `{}`, want: 202, stored: 1, lookups: 1},
		{name: "the URL wins, a proxy may add a header", path: "generic/" + token, auth: "Basic eDp5", body: `{}`, want: 202, stored: 1, lookups: 1},
		{name: "not JSON is kept too", path: "generic", auth: good, body: "oops\x00\xff", want: 202, stored: 1, lookups: 1},
		{name: "cut off JSON", path: "alertmanager", auth: good, body: `{"alerts":[{`, want: 202, stored: 1, lookups: 1},
		{name: "empty", path: "generic", auth: good, want: 202, stored: 1, lookups: 1},
		{name: "largest payload", path: "generic", auth: good, body: strings.Repeat("a", maxPayload), want: 202, stored: 1, lookups: 1},
		{name: "too large", path: "generic", auth: good, body: strings.Repeat("a", maxPayload+1), want: 413, lookups: 1, reason: "body_too_large"},
		{name: "deepest JSON", path: "generic", auth: good, body: strings.Repeat("[", maxDepth) + strings.Repeat("]", maxDepth), want: 202, stored: 1, lookups: 1},
		{name: "too deep", path: "generic", auth: good, body: " \n" + strings.Repeat(`{"a":`, maxDepth+1), want: 400, lookups: 1, reason: "nested_too_deep"},
		{name: "wide is not deep", path: "generic", auth: good, body: "[" + strings.Repeat("[{}],", 1000) + "0]", want: 202, stored: 1, lookups: 1},
		{name: "brackets in strings", path: "generic", auth: good, body: `{"a\\\"[":"` + strings.Repeat(`[\"{`, maxDepth) + `"}`, want: 202, stored: 1, lookups: 1},
		{name: "brackets in other text", path: "generic", auth: good, body: "log: " + strings.Repeat("[", maxDepth+1), want: 202, stored: 1, lookups: 1},
		{name: "no token", path: "generic", want: 401, reason: "unauthenticated"},
		{name: "short token", path: "generic", auth: "Bearer wrong", want: 401, reason: "unauthenticated"},
		{name: "wrong token", path: "generic", auth: good + "x", want: 401, lookups: 1, reason: "unauthenticated"},
		{name: "wrong token in the URL", path: "generic/" + token + "x", auth: good, want: 401, lookups: 1, reason: "unauthenticated"},
		{name: "another scheme", path: "generic", auth: "Basic " + token, want: 401, reason: "unauthenticated"},
		{name: "wrong method", method: "GET", path: "generic", auth: good, want: 405, reason: "wrong_method"},
		{name: "unknown format", path: "nagios", auth: good, want: 404, reason: "unknown_path"},
		{name: "no format", path: "", auth: good, want: 404, reason: "unknown_path"},
		{name: "database down before the check", path: "generic", auth: good, body: `{}`, lookupErr: down, want: 503, lookups: 1},
		{name: "database down after the check", path: "generic", auth: good, body: `{}`, storeErr: down, want: 503, lookups: 1},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := &fakeStore{lookupErr: tt.lookupErr, storeErr: tt.storeErr}
			var log bytes.Buffer
			h := &Handler{Tokens: s, Events: s, Clock: clock.NewSystem(), Logger: slog.New(slog.NewTextHandler(&log, &slog.HandlerOptions{Level: slog.LevelDebug})), MaxBody: maxPayload}
			metrics := obs.NewMetrics()
			h.Metrics = metrics.Ingest()
			method := tt.method
			if method == "" {
				method = "POST"
			}
			r := httptest.NewRequest(method, Path+tt.path, strings.NewReader(tt.body))
			r.Header.Set("Authorization", tt.auth)
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			if w.Code != tt.want || len(s.payloads) != tt.stored || s.lookups != tt.lookups {
				t.Fatalf("status %d, %d stored, %d lookups; want %d, %d, %d", w.Code, len(s.payloads), s.lookups, tt.want, tt.stored, tt.lookups)
			}
			if tt.stored == 1 && s.payloads[0] != tt.body {
				t.Error("the payload was changed")
			}
			wantType := "application/problem+json"
			if tt.want == 202 {
				wantType = "application/json"
			}
			if got := w.Header().Get("Content-Type"); got != wantType {
				t.Errorf("content type %s, want %s", got, wantType)
			}
			if tt.want == 503 && w.Header().Get("Retry-After") == "" {
				t.Error("a 503 does not say when to try again")
			}
			if strings.Contains(w.Body.String(), "secret detail") {
				t.Error("the answer shows an internal error")
			}
			if strings.Contains(log.String()+w.Body.String(), token) {
				t.Errorf("the token is in the log or in the answer: %s", log.String())
			}
			source, _, _ := strings.Cut(tt.path, "/")
			counted := scrape(metrics)
			line := fmt.Sprintf(`excubitor_ingest_requests_total{code="%d",source="%s"} 1`+"\n", tt.want, source)
			if tt.reason == "unknown_path" {
				line = `excubitor_ingest_requests_total{code="202",source="generic"} 0` + "\n"
				if strings.Contains(counted, `code="404"`) || strings.Contains(counted, "nagios") {
					t.Error("a path from outside became a label")
				}
			}
			if !strings.Contains(counted, line) {
				t.Errorf("no line %s in\n%s", line, counted)
			}
			if tt.reason != "" && !strings.Contains(counted, `excubitor_ingest_rejected_total{reason="`+tt.reason+`"} 1`+"\n") {
				t.Errorf("not counted as %s:\n%s", tt.reason, counted)
			}
		})
	}
}

// The files are what Alertmanager 0.34.1 and Grafana 13.3.2 sent to a
// webhook, byte for byte.
func TestRealPayloads(t *testing.T) {
	for file, path := range map[string]string{
		"alertmanager-firing": "alertmanager", "alertmanager-resolved": "alertmanager",
		"grafana-firing": "grafana", "grafana-resolved": "grafana",
	} {
		body, err := os.ReadFile("../../expr/presets/" + strings.Replace(file, "-", "/", 1) + ".payload.json")
		if err != nil {
			t.Fatal(err)
		}
		var alert struct{ Status string }
		if _, want, _ := strings.Cut(file, "-"); json.Unmarshal(body, &alert) != nil || alert.Status != want {
			t.Errorf("%s has the status %q", file, alert.Status)
		}
		s := &fakeStore{}
		r := httptest.NewRequest("POST", Path+path, bytes.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		(&Handler{Tokens: s, Events: s, Clock: clock.NewSystem(), Logger: slog.New(slog.DiscardHandler), MaxBody: maxPayload}).ServeHTTP(w, r)
		if w.Code != 202 || len(s.payloads) != 1 || s.payloads[0] != string(body) {
			t.Errorf("%s: status %d, %d stored", file, w.Code, len(s.payloads))
		}
	}
}

// The handler is written by hand, so this test ties it to the spec. AC-A1-10:
// the client is generated, so it has only what the spec describes.
func TestTheGeneratedClientCanSendAnAlert(t *testing.T) {
	s := &fakeStore{}
	server := httptest.NewServer(&Handler{Tokens: s, Events: s, Clock: clock.NewSystem(), Logger: slog.New(slog.DiscardHandler), MaxBody: maxPayload})
	defer server.Close()
	client, err := apiclient.NewClientWithResponses(server.URL + "/v1")
	if err != nil {
		t.Fatal(err)
	}
	alert := apiclient.IngestPayload{"title": "Disk is full", "labels": map[string]any{"disk": "a"}}

	refused, err := client.IngestGenericWithResponse(t.Context(), alert)
	if err != nil {
		t.Fatal(err)
	}
	if p := refused.ApplicationproblemJSON401; p == nil || p.Status != 401 {
		t.Errorf("without a token: %d %s", refused.StatusCode(), refused.Body)
	}
	accepted, err := client.IngestGenericWithResponse(t.Context(), alert, func(_ context.Context, r *http.Request) error {
		r.Header.Set("Authorization", "Bearer "+token)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if a := accepted.JSON202; a == nil || a.Status != apiclient.Accepted {
		t.Errorf("answer: %d %s", accepted.StatusCode(), accepted.Body)
	}
	inURL, err := client.IngestAlertmanagerByUrlWithResponse(t.Context(), token, alert)
	if err != nil {
		t.Fatal(err)
	}
	if inURL.JSON202 == nil {
		t.Errorf("token in the URL: %d %s", inURL.StatusCode(), inURL.Body)
	}
	grafana, err := client.IngestGrafanaByUrlWithResponse(t.Context(), token, alert)
	if err != nil {
		t.Fatal(err)
	}
	if grafana.JSON202 == nil {
		t.Errorf("Grafana: %d %s", grafana.StatusCode(), grafana.Body)
	}
	want := `{"labels":{"disk":"a"},"title":"Disk is full"}`
	if !slices.Equal(s.payloads, []string{want, want, want}) {
		t.Errorf("stored %q, want %q three times", s.payloads, want)
	}
}

func scrape(m *obs.Metrics) string {
	w := httptest.NewRecorder()
	m.Handler().ServeHTTP(w, httptest.NewRequest("GET", "/metrics", nil))
	return w.Body.String()
}

// The wait for the sender is not the time of the server.
func TestTheDurationIsThatOfTheServer(t *testing.T) {
	c := clock.NewFake(time.Date(2027, 1, 4, 9, 0, 0, 0, time.UTC))
	s, metrics := &fakeStore{}, obs.NewMetrics()
	body := readerFunc(func([]byte) (int, error) { c.Advance(20 * time.Second); return 0, io.EOF })
	r := httptest.NewRequest("POST", Path+"generic/"+token, body)
	events := insertFunc(func() { c.Advance(300 * time.Millisecond) })
	(&Handler{Tokens: s, Events: events, Clock: c, Logger: slog.New(slog.DiscardHandler), MaxBody: maxPayload, Metrics: metrics.Ingest()}).ServeHTTP(httptest.NewRecorder(), r)
	if got := scrape(metrics); !strings.Contains(got, `excubitor_ingest_request_duration_seconds_sum{source="generic"} 0.3`+"\n") {
		t.Errorf("the duration is not 0.3 seconds:\n%s", got)
	}
}

type readerFunc func([]byte) (int, error)

func (f readerFunc) Read(p []byte) (int, error) { return f(p) }

type insertFunc func()

func (f insertFunc) Insert(context.Context, string, store.NewEvent) (int64, error) {
	f()
	return 1, nil
}

type slowBody struct{}

func (slowBody) Read([]byte) (int, error) { return 0, os.ErrDeadlineExceeded }

func TestABodyThatDoesNotArrive(t *testing.T) {
	s := &fakeStore{}
	r := httptest.NewRequest("POST", Path+"generic/"+token, slowBody{})
	w := httptest.NewRecorder()
	(&Handler{Tokens: s, Events: s, Clock: clock.NewSystem(), Logger: slog.New(slog.DiscardHandler), MaxBody: maxPayload}).ServeHTTP(w, r)
	if w.Code != 408 || len(s.payloads) != 0 {
		t.Errorf("status %d, %d stored", w.Code, len(s.payloads))
	}
}

// Row 1 of the table in ADR-0033, before the server has reached PostgreSQL for
// the first time.
func TestNoDatabase(t *testing.T) {
	t.Parallel()
	metrics := obs.NewMetrics()
	h := &Handler{Tokens: NoDatabase, Clock: clock.NewSystem(), Logger: slog.New(slog.DiscardHandler), MaxBody: 1 << 10, Metrics: metrics.Ingest()}
	r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, Path+"generic", strings.NewReader("{}"))
	r.Header.Set("Authorization", "Bearer "+strings.Repeat("t", minToken))
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != http.StatusServiceUnavailable || w.Header().Get("Retry-After") != "5" {
		t.Errorf("status %d, Retry-After %q", w.Code, w.Header().Get("Retry-After"))
	}
	if !strings.Contains(scrape(metrics), `excubitor_ingest_requests_total{code="503",source="generic"} 1`) {
		t.Error("the answer is not counted")
	}
}
