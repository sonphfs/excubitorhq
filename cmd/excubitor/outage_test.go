// SPDX-License-Identifier: Apache-2.0

package main

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/sonphfs/excubitorhq/internal/app/config"
	"github.com/sonphfs/excubitorhq/internal/app/ingest"
	"github.com/sonphfs/excubitorhq/internal/clock"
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

// AC-N13-01 and AC-N13-02 in real time, which is most of what this test takes.
// Package breakglass tests every case with a clock of its own.
func TestPeopleHearThatPagingIsDown(t *testing.T) {
	t.Parallel()
	link, databaseURL := dbtest.NewLink(t, dbtest.New(t))
	fake, telegramURL := startTelegram(t)
	startServer(t, databaseURL, telegramURL, "ingest", config.BreakGlassChatID+"=77", config.BreakGlassToken+"=2:another")
	wall := clock.NewSystem()
	link.Cut()
	cut := wall.Now()
	arrives := func(count int, text string) {
		t.Helper()
		for len(requestsOf(fake, "sendMessage")) < count {
			if wall.Now().Sub(cut) > 90*time.Second {
				t.Fatalf("90 seconds without the message %q", text)
			}
			_ = wall.Sleep(t.Context(), 100*time.Millisecond)
		}
		m := requestsOf(fake, "sendMessage")[count-1]
		if m.Token != "2:another" || !strings.Contains(string(m.Body), `"77"`) || !strings.Contains(m.Shown.Text, text) {
			t.Errorf("message %d = %s, want %q in the chat 77 from the other bot", count, m.Body, text)
		}
	}
	arrives(1, "Paging is down")
	t.Logf("the message has arrived after %v", wall.Now().Sub(cut))
	link.Restore()
	cut = wall.Now()
	arrives(2, "Paging works again")
}
