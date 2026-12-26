// SPDX-License-Identifier: Apache-2.0

package ingest_test

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sonphfs/excubitorhq/internal/app/ingest"
	"github.com/sonphfs/excubitorhq/internal/clock"
	"github.com/sonphfs/excubitorhq/internal/platform/db"
	"github.com/sonphfs/excubitorhq/internal/platform/db/dbtest"
	"github.com/sonphfs/excubitorhq/internal/platform/token"
	"github.com/sonphfs/excubitorhq/internal/store"
)

// The criteria of requirement A1 (docs/specs/acceptance-criteria.md) that need
// the HTTP server and the database together (backlog task EXC-386).

var (
	at  = time.Date(2027, 1, 4, 9, 0, 0, 0, time.UTC)
	org = store.Default.OrganizationID
)

const maxBody = 1 << 20

// site is an ingest server on a database of its own.
type site struct {
	url   string
	store *store.Store
	// rows returns what is stored, in the order of arrival.
	rows func(t *testing.T) []row
	// hold keeps back every commit of an event until release is called, and
	// waiting says whether one is held back.
	hold    func(t *testing.T) (release func())
	waiting func(t *testing.T) bool
}

type row struct{ IntegrationID, Payload string }

func newSite(t *testing.T) *site {
	t.Helper()
	pool := dbtest.Pool(t)
	if err := db.EnsurePartitions(t.Context(), pool, at); err != nil {
		t.Fatal(err)
	}
	s := &site{store: store.New(pool)}
	s.rows = func(t *testing.T) (all []row) {
		t.Helper()
		// A payload that came before is stored once, with its first event.
		found, err := pool.Query(t.Context(), `SELECT e.integration_id::text, coalesce(e.raw_payload, b.raw_payload)
			FROM alert_event AS e LEFT JOIN alert_event AS b ON b.id = e.body_event_id ORDER BY e.id`)
		if err != nil {
			t.Fatal(err)
		}
		defer found.Close()
		for found.Next() {
			var id string
			var payload []byte
			if err := found.Scan(&id, &payload); err != nil {
				t.Fatal(err)
			}
			all = append(all, row{id, string(payload)})
		}
		if found.Err() != nil {
			t.Fatal(found.Err())
		}
		return all
	}
	s.hold = func(t *testing.T) func() {
		t.Helper()
		lock, err := pool.Begin(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		release := func() { _ = lock.Rollback(context.WithoutCancel(t.Context())) } // a second call does nothing
		t.Cleanup(release)
		if _, err := lock.Exec(t.Context(), "LOCK TABLE alert_event IN SHARE MODE"); err != nil {
			t.Fatal(err)
		}
		return release
	}
	s.waiting = func(t *testing.T) (waiting bool) {
		t.Helper()
		if err := pool.QueryRow(t.Context(), `SELECT EXISTS (SELECT FROM pg_locks WHERE NOT granted
			AND database = (SELECT oid FROM pg_database WHERE datname = current_database()))`).Scan(&waiting); err != nil {
			t.Fatal(err)
		}
		return waiting
	}
	if err := s.store.EnsureDefault(t.Context(), "generic", at); err != nil {
		t.Fatal(err)
	}
	events := ingest.NewBatcher(s.store)
	ctx, stop := context.WithCancel(context.WithoutCancel(t.Context()))
	done := make(chan struct{})
	go func() { events.Run(ctx); close(done) }()
	server := httptest.NewServer(&ingest.Handler{
		Tokens: s.store, Events: events, Clock: clock.NewFake(at), Logger: slog.New(slog.NewTextHandler(t.Output(), nil)), MaxBody: maxBody,
	})
	t.Cleanup(func() { server.Close(); stop(); <-done })
	s.url = server.URL + ingest.Path
	return s
}

// integration makes an integration of a type and a token for it.
func (s *site) integration(t *testing.T, sourceType string) (id, token string) {
	t.Helper()
	source, err := s.store.CreateSource(t.Context(), org, store.Source{Name: "Source " + sourceType, SourceType: sourceType}, at)
	if err != nil {
		t.Fatal(err)
	}
	token, _, err = s.store.CreateToken(t.Context(), org, source.ID, at, nil)
	if err != nil {
		t.Fatal(err)
	}
	return source.ID, token
}

// send posts a body and returns the status. The token goes into a header
// unless it is empty.
func (s *site) send(t *testing.T, path, token, body string) int {
	t.Helper()
	r, err := http.NewRequestWithContext(t.Context(), http.MethodPost, s.url+path, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	answer, err := http.DefaultClient.Do(r)
	if err != nil {
		t.Error(err)
		return 0
	}
	defer func() { _ = answer.Body.Close() }()
	_, _ = io.Copy(io.Discard, answer.Body)
	return answer.StatusCode
}

// AC-A1-01: a real payload of each type is one unchanged row of its
// integration.
func TestEachTypeStoresItsPayload(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	var want []row
	for _, file := range []string{"generic/every-field", "alertmanager/firing", "grafana/firing"} {
		sourceType, _, _ := strings.Cut(file, "/")
		payload, err := os.ReadFile("../../expr/presets/" + file + ".payload.json")
		if err != nil {
			t.Fatal(err)
		}
		id, token := s.integration(t, sourceType)
		if status := s.send(t, sourceType, token, string(payload)); status != http.StatusAccepted {
			t.Errorf("%s: status %d, want 202", sourceType, status)
		}
		want = append(want, row{id, string(payload)})
		if got := s.rows(t); !slices.Equal(got, want) {
			t.Fatalf("%s: stored %q, want %q", sourceType, got, want)
		}
	}
}

// AC-A1-03: while the database holds the write back, the source gets no 202.
func TestNoAnswerBeforeTheCommit(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	_, token := s.integration(t, "generic")
	release := s.hold(t)
	answered := make(chan int, 1)
	go func() { answered <- s.send(t, "generic", token, `{"title":"x"}`) }()

	wall := clock.NewSystem()
	for tries := 0; !s.waiting(t); tries++ {
		if tries == 1000 {
			t.Fatal("the write does not wait for the lock")
		}
		_ = wall.Sleep(t.Context(), 10*time.Millisecond)
	}
	_ = wall.Sleep(t.Context(), 100*time.Millisecond) // time for a wrong answer
	select {
	case status := <-answered:
		t.Fatalf("status %d before the commit", status)
	default:
	}
	if got := s.rows(t); len(got) != 0 {
		t.Fatalf("stored %q before the commit", got)
	}
	release()
	if status := <-answered; status != http.StatusAccepted || len(s.rows(t)) != 1 {
		t.Errorf("status %d with %d events, want 202 with one", status, len(s.rows(t)))
	}
}

// AC-A1-04 to AC-A1-06 and AC-A1-11: what is stored, and what is not.
func TestWhatIsStored(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		send   func(s *site, good string) []int
		status []int
		stored []string
	}{
		"AC-A1-04: a token of nobody": {func(s *site, _ string) []int {
			return []int{s.send(t, "generic", token.New(token.Integration), `{"title":"x"}`)}
		}, []int{401}, nil},
		"AC-A1-05: what nobody can read": {func(s *site, good string) []int {
			return []int{s.send(t, "generic", good, `{"title":`), s.send(t, "generic", good, `{"no":"title"}`), s.send(t, "generic", good, "")}
		}, []int{202, 202, 202}, []string{`{"title":`, `{"no":"title"}`, ""}},
		"AC-A1-06: the token in a header and in the URL": {func(s *site, good string) []int {
			return []int{s.send(t, "generic", good, `{"title":"x"}`), s.send(t, "generic/"+good, "", `{"title":"x"}`)}
		}, []int{202, 202}, []string{`{"title":"x"}`, `{"title":"x"}`}},
		"AC-A1-11: more than the limit": {func(s *site, good string) []int {
			return []int{s.send(t, "generic", good, strings.Repeat("a", maxBody+1))}
		}, []int{413}, nil},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := newSite(t)
			_, good := s.integration(t, "generic")
			if got := tt.send(s, good); !slices.Equal(got, tt.status) {
				t.Errorf("status %v, want %v", got, tt.status)
			}
			var stored []string
			for _, r := range s.rows(t) {
				stored = append(stored, r.Payload)
			}
			if !slices.Equal(stored, tt.stored) {
				t.Errorf("stored %q, want %q", stored, tt.stored)
			}
		})
	}
}
