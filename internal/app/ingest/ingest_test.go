// SPDX-License-Identifier: Apache-2.0

package ingest

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/sonphfs/excubitorhq/internal/apiclient"
	"github.com/sonphfs/excubitorhq/internal/clock"
	"github.com/sonphfs/excubitorhq/internal/store"
)

const token = "a-made-up-token-of-32-characters" //nolint:gosec // not a real token

type fakeStore struct {
	payloads []string
	err      error
}

func (s *fakeStore) InsertEvent(_ context.Context, _ store.Integration, _ time.Time, _ string, payload []byte) (int64, error) {
	if s.err != nil {
		return 0, s.err
	}
	s.payloads = append(s.payloads, string(payload))
	return 1, nil
}

func TestAnswers(t *testing.T) {
	for _, tt := range []struct {
		name, method, auth, body string
		err                      error
		want, stored             int
	}{
		{name: "accepted", auth: "Bearer " + token, body: `{"title":"x"}`, want: 202, stored: 1},
		{name: "scheme in lower case", auth: "bearer " + token, body: `{}`, want: 202, stored: 1},
		{name: "not JSON is kept too", auth: "Bearer " + token, body: `oops`, want: 202, stored: 1},
		{name: "largest payload", auth: "Bearer " + token, body: strings.Repeat("a", maxPayload), want: 202, stored: 1},
		{name: "too large", auth: "Bearer " + token, body: strings.Repeat("a", maxPayload+1), want: 413},
		{name: "no token", want: 401},
		{name: "wrong token", auth: "Bearer wrong", want: 401},
		{name: "another scheme", auth: "Basic " + token, want: 401},
		{name: "wrong method", method: "GET", auth: "Bearer " + token, want: 405},
		{name: "database down", auth: "Bearer " + token, body: `{}`, err: errors.New("down: secret detail"), want: 503},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := &fakeStore{err: tt.err}
			h := NewHandler(s, clock.NewSystem(), slog.New(slog.DiscardHandler), store.Default, token)
			method := tt.method
			if method == "" {
				method = "POST"
			}
			r := httptest.NewRequest(method, Path, strings.NewReader(tt.body))
			r.Header.Set("Authorization", tt.auth)
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			if w.Code != tt.want || len(s.payloads) != tt.stored {
				t.Fatalf("status %d, %d stored; want %d, %d", w.Code, len(s.payloads), tt.want, tt.stored)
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
			if strings.Contains(w.Body.String(), "secret detail") {
				t.Error("the answer shows an internal error")
			}
		})
	}
}

// The handler is written by hand, so this test ties it to the spec.
func TestTheGeneratedClientCanSendAnAlert(t *testing.T) {
	s := &fakeStore{}
	server := httptest.NewServer(NewHandler(s, clock.NewSystem(), slog.New(slog.DiscardHandler), store.Default, token))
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
	if want := `{"labels":{"disk":"a"},"title":"Disk is full"}`; len(s.payloads) != 1 || s.payloads[0] != want {
		t.Errorf("stored %q, want %q", s.payloads, want)
	}
}
