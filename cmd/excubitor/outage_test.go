// SPDX-License-Identifier: Apache-2.0

package main

import (
	"net/http"
	"strings"
	"testing"

	"github.com/sonphfs/excubitorhq/internal/app/ingest"
	"github.com/sonphfs/excubitorhq/internal/platform/db/dbtest"
	"github.com/sonphfs/excubitorhq/internal/platform/token"
)

// Rows 1, 2 and 14 of the table in ADR-0033: the server answers while
// PostgreSQL is away, at its start and later, and needs no restart.
func TestTheServerAnswersWithoutADatabase(t *testing.T) {
	t.Parallel()
	link, databaseURL := dbtest.NewLink(t, dbtest.New(t))
	link.Cut()
	_, telegramURL := startTelegram(t)
	s := launchServer(t, databaseURL, telegramURL, "ingest,api")

	unknown := token.New(token.API) // the API has to look for it
	ask := func(method, url, bearer string) (int, http.Header) {
		request, err := http.NewRequestWithContext(t.Context(), method, url, strings.NewReader(`{"title":"The disk is full"}`))
		if err != nil {
			t.Fatal(err)
		}
		request.Header.Set("Authorization", "Bearer "+bearer)
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		_ = response.Body.Close()
		return response.StatusCode, response.Header
	}
	alert := func() (int, http.Header) {
		return ask(http.MethodPost, "http://"+s.address+ingest.Path+"generic", ingestToken)
	}
	me := func() (int, http.Header) { return ask(http.MethodGet, "http://"+s.api+"/v1/me", unknown) }
	refused := func(when string) {
		t.Helper()
		check := func(what string, status int, h http.Header) {
			t.Helper()
			if status != http.StatusServiceUnavailable || h.Get("Retry-After") != "5" || h.Get("Content-Type") != "application/problem+json" {
				t.Errorf("%s, %s: status %d %v, want 503 with Retry-After", when, what, status, h)
			}
		}
		status, header := alert()
		check("ingest", status, header)
		status, header = me()
		check("api", status, header)
	}
	works := func() bool {
		stored, _ := alert()
		answered, _ := me()
		return stored == http.StatusAccepted && answered == http.StatusUnauthorized
	}
	refused("before the database is there")
	link.Restore()
	waitUntil(t, "the server works", works)
	link.Cut()
	refused("after the database is gone")
	link.Restore()
	waitUntil(t, "the server works again", works)

	// The 503 before the start of the role are in the metric too.
	if _, body := get(t, "http://"+s.internal+"/metrics"); !strings.Contains(body, `excubitor_ingest_requests_total{code="503",source="generic"}`) {
		t.Error("/metrics has no 503 of ingest")
	}
}
