// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sonphfs/excubitorhq/internal/app"
	"github.com/sonphfs/excubitorhq/internal/app/config"
	"github.com/sonphfs/excubitorhq/internal/app/ingest"
	"github.com/sonphfs/excubitorhq/internal/clock"
	"github.com/sonphfs/excubitorhq/internal/platform/db"
	"github.com/sonphfs/excubitorhq/internal/platform/db/dbtest"
	"github.com/sonphfs/excubitorhq/internal/store"
)

// The guide tells operators how many connections to plan for.
func TestTheBudgetIsTheOneInTheGuide(t *testing.T) {
	guide, err := os.ReadFile("../../docs/running.md")
	if err != nil {
		t.Fatal(err)
	}
	total := int32(0)
	for _, role := range append(app.AllRoles(), mainRole) {
		b, found := budgets[role]
		if !found || b.pool == 0 || b.statementTimeout == 0 {
			t.Errorf("the role %s has no budget", role)
		}
		total += b.pool + b.listen
		row := fmt.Sprintf("| `%s` | %d | %d s |", role, b.pool+b.listen, int(b.statementTimeout.Seconds()))
		if !strings.Contains(string(guide), row) {
			t.Errorf("docs/running.md lacks the row %s", row)
		}
	}
	if total != 25 {
		t.Errorf("%d connections for each replica, want 25", total)
	}
}

// The acceptance test of EXC-196.
func TestASlowAPIDoesNotSlowIngest(t *testing.T) {
	t.Parallel()
	c := config.Config{DatabaseURL: dbtest.New(t)}
	api, err := db.Open(t.Context(), c.DatabaseURL, poolOptions(app.API, c))
	if err != nil {
		t.Fatal(err)
	}
	defer api.Close()
	pool, err := db.Open(t.Context(), c.DatabaseURL, poolOptions(app.Ingest, c))
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	wall := clock.NewSystem()
	if err := db.EnsurePartitions(t.Context(), pool, wall.Now()); err != nil {
		t.Fatal(err)
	}
	s := store.New(pool)
	if err := s.EnsureDefault(t.Context(), "generic", wall.Now()); err != nil {
		t.Fatal(err)
	}
	if err := s.SetDefaultToken(t.Context(), ingestToken, wall.Now()); err != nil {
		t.Fatal(err)
	}

	// More queries of 60 seconds than the api role has connections.
	slow, stop := context.WithCancel(t.Context())
	var running sync.WaitGroup
	defer running.Wait()
	defer stop()
	for range 2 * budgets[app.API].pool {
		running.Go(func() { _, _ = api.Exec(slow, "SELECT pg_sleep(60)") })
	}
	busy := func() bool {
		var count int32
		if err := pool.QueryRow(t.Context(), `SELECT count(*) FROM pg_stat_activity
			WHERE datname = current_database() AND application_name = 'excubitor-api' AND state = 'active'`).Scan(&count); err != nil {
			t.Fatal(err)
		}
		return count == budgets[app.API].pool
	}
	waitUntil(t, "the api role has no connection left", busy)

	events := ingest.NewBatcher(s)
	running.Go(func() { events.Run(slow) })
	handler := &ingest.Handler{Tokens: s, Events: events, Clock: wall, Logger: slog.New(slog.DiscardHandler), MaxBody: 1 << 20}
	mux := http.NewServeMux()
	mux.Handle(ingest.Path, handler)
	for i := range 100 {
		request := httptest.NewRequestWithContext(t.Context(), http.MethodPost, ingest.Path+"generic", strings.NewReader(fmt.Sprintf(`{"title":"alert %d"}`, i)))
		request.Header.Set("Authorization", "Bearer "+ingestToken)
		answer := httptest.NewRecorder()
		began := wall.Now()
		mux.ServeHTTP(answer, request)
		// Far above the usual few milliseconds, far below a wait for the api.
		if took := wall.Now().Sub(began); answer.Code != http.StatusAccepted || took > time.Second {
			t.Fatalf("alert %d: status %d after %v", i, answer.Code, took)
		}
	}
	if !busy() {
		t.Error("the queries of the api role ended too early, so this proves nothing")
	}
}

func TestARunningServerKeepsToItsBudget(t *testing.T) {
	t.Parallel()
	url := dbtest.New(t)
	pool := dbtest.Open(t, url)
	fake, telegramURL := startTelegram(t)
	s := startServer(t, url, telegramURL, "ingest,engine,notifier,api")
	const alerts, messages = 60, 10 // one chat gets no more at once
	var senders sync.WaitGroup
	for i := range alerts {
		senders.Go(func() { s.sendAlert(t, fmt.Sprintf(`{"title":"alert %d"}`, i)) })
	}
	most := map[string]int32{}
	waitUntil(t, "messages arrive", func() bool {
		rows, err := pool.Query(t.Context(), `SELECT application_name, count(*)::int FROM pg_stat_activity
			WHERE datname = current_database() AND application_name LIKE 'excubitor-%' GROUP BY 1`)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		for rows.Next() {
			var name string
			var count int32
			if err := rows.Scan(&name, &count); err != nil {
				t.Fatal(err)
			}
			most[name] = max(most[name], count)
		}
		return len(fake.Requests()) >= messages
	})
	senders.Wait()
	for _, role := range []app.Role{app.Ingest, app.Engine, app.Notifier} {
		if got, limit := most["excubitor-"+string(role)], budgets[role].pool+budgets[role].listen; got == 0 || got > limit {
			t.Errorf("the role %s had %d connections, want 1 to %d", role, got, limit)
		}
	}
}
