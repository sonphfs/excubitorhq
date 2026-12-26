// SPDX-License-Identifier: Apache-2.0

package ingest

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/sonphfs/excubitorhq/internal/clock"
	"github.com/sonphfs/excubitorhq/internal/platform/clientip"
	"github.com/sonphfs/excubitorhq/internal/platform/obs"
	"github.com/sonphfs/excubitorhq/internal/store"
)

var start = time.Date(2027, 1, 4, 9, 0, 0, 0, time.UTC)

// anyToken makes each token that begins with a letter an integration.
type anyToken struct {
	fakeStore
	used int64 // today, by each integration
}

func (s *anyToken) IntegrationOfToken(_ context.Context, sent string, _ time.Time) (store.Integration, error) {
	s.lookups++
	if strings.HasPrefix(sent, "-") {
		return store.Integration{}, store.ErrNotFound
	}
	return store.Integration{OrganizationID: store.Default.OrganizationID, ID: sent[:1], UsedToday: s.used}, s.lookupErr
}

func (s *anyToken) Insert(context.Context, string, store.NewEvent) (int64, error) { return 1, nil }

func (s *anyToken) AddUsage(_ context.Context, _ store.Integration, _ time.Time, bytes int64) error {
	s.used += bytes
	return nil
}

type limitedHandler struct {
	*Handler
	store   *anyToken
	clock   *clock.Fake
	metrics *obs.Metrics
	log     *bytes.Buffer
}

func newLimited(rate int) *limitedHandler {
	l := &limitedHandler{store: &anyToken{}, clock: clock.NewFake(start), metrics: obs.NewMetrics(), log: &bytes.Buffer{}}
	logger := slog.New(slog.NewTextHandler(l.log, nil))
	proxies, _ := clientip.Parse("10.0.0.1")
	l.Handler = &Handler{Tokens: l.store, Events: l.store, Clock: l.clock, Logger: logger, MaxBody: maxPayload, Limits: NewLimits(rate, 0, proxies, logger), Metrics: l.metrics.Ingest()}
	return l
}

// send returns how many of the requests got each status, and the last
// Retry-After.
func (l *limitedHandler) send(count int, token, from, forwarded string) (statuses map[int]int, retryAfter string) {
	statuses = map[int]int{}
	for range count {
		r := httptest.NewRequest(http.MethodPost, Path+"generic", strings.NewReader("{}"))
		r.Header.Set("Authorization", "Bearer "+strings.Repeat(token, minToken))
		r.RemoteAddr = from + ":4000"
		if forwarded != "" {
			r.Header.Set("X-Forwarded-For", forwarded)
		}
		w := httptest.NewRecorder()
		l.ServeHTTP(w, r)
		statuses[w.Code]++
		retryAfter = w.Header().Get("Retry-After")
	}
	return statuses, retryAfter
}

func (l *limitedHandler) expect(t *testing.T, what string, got map[int]int, want string) {
	t.Helper()
	if text := fmt.Sprint(got); text != "map["+want+"]" {
		t.Errorf("%s: %s, want %s", what, text, want)
	}
}

// AC-N15-03, without the time that it takes.
func TestAnIntegrationOverItsLimit(t *testing.T) {
	l := newLimited(2)
	got, wait := l.send(50, "a", "192.0.2.1", "")
	l.expect(t, "a burst", got, "202:40 429:10")
	if wait != "1" {
		t.Errorf("Retry-After %q, want 1", wait)
	}
	if l.store.lookups != 40 {
		t.Errorf("%d queries, want none for what is refused", l.store.lookups)
	}
	got, _ = l.send(5, "b", "192.0.2.1", "")
	l.expect(t, "another integration at the same address", got, "202:5")
	l.clock.Advance(3 * time.Second)
	got, _ = l.send(10, "a", "192.0.2.2", "")
	l.expect(t, "three seconds later, from another address", got, "202:6 429:4")
	l.clock.Advance(time.Hour)
	got, _ = l.send(50, "a", "192.0.2.1", "")
	l.expect(t, "after a quiet hour", got, "202:40 429:10")
	if line := `excubitor_ingest_rejected_total{reason="integration_rate"} 24` + "\n"; !strings.Contains(scrape(l.metrics), line) {
		t.Errorf("no %s", line)
	}
	if count := strings.Count(l.log.String(), "the integration sends too many requests"); count != 2 {
		t.Errorf("%d warnings, want one for each time", count)
	}
}

func TestGuessingTokensIsLimited(t *testing.T) {
	const most = addressRate * burst
	l := newLimited(1_000_000)
	got, _ := l.send(most+10, "a", "192.0.2.1", "")
	l.expect(t, "valid tokens do not count", got, "202:"+strconv.Itoa(most+10))
	got, wait := l.send(most+10, "-", "192.0.2.1", "")
	l.expect(t, "guesses", got, fmt.Sprintf("401:%d 429:10", most))
	if wait != "1" {
		t.Errorf("Retry-After %q, want 1", wait)
	}
	got, _ = l.send(1, "a", "192.0.2.1", "")
	l.expect(t, "the same address", got, "429:1")
	got, _ = l.send(1, "-", "192.0.2.2", "")
	l.expect(t, "another address", got, "401:1")
	if line := `excubitor_ingest_rejected_total{reason="address_rate"} 11` + "\n"; !strings.Contains(scrape(l.metrics), line) {
		t.Errorf("no %s", line)
	}

	// While the database is down, sources with a valid token do not use up
	// the limit of their address.
	l.store.lookupErr = context.DeadlineExceeded
	got, _ = l.send(most+10, "a", "192.0.2.3", "")
	l.expect(t, "no database", got, "503:"+strconv.Itoa(most+10))
}

// AC-N15-05.
func TestOnlyATrustedProxyNamesTheSender(t *testing.T) {
	const most = addressRate * burst
	l := newLimited(10)
	l.send(most, "-", "192.0.2.1", "")
	got, _ := l.send(1, "-", "192.0.2.1", "198.51.100.1")
	l.expect(t, "a header from anybody", got, "429:1")
	got, _ = l.send(1, "-", "10.0.0.1", "198.51.100.1")
	l.expect(t, "a sender behind the proxy", got, "401:1")
	got, _ = l.send(1, "-", "10.0.0.1", "192.0.2.1")
	l.expect(t, "one that is over the limit, behind the proxy", got, "429:1")
	l.send(3, "a", "192.0.2.9", "198.51.100.1")
	if count := strings.Count(l.log.String(), "a proxy that is not trusted"); count != 1 {
		t.Errorf("%d warnings about a proxy, want 1", count)
	}
}

// AC-N15-04. The payload of send has 2 bytes.
func TestTheDailyQuota(t *testing.T) {
	l := newLimited(100)
	l.Limits.dailyBytes = 100_000
	for _, tt := range []struct {
		used int64
		want string
		log  string // what is new in it
	}{
		{0, "202:1", ""},
		{85_000, "202:1", "has used most of its daily bytes"},
		{100_000 - 1024 - 4, "202:1", ""},
		{100_000 - 1024 - 3, "429:1", "alerts refused until the next day"},
		{100_000, "429:1", ""},
	} {
		l.log.Reset()
		l.store.used = tt.used
		clear(l.Limits.used) // what the requests before have added
		got, wait := l.send(1, "a", "192.0.2.1", "")
		l.expect(t, fmt.Sprint(tt.used, " bytes before"), got, tt.want)
		if refused := strings.HasPrefix(tt.want, "429"); refused != (wait == "54000") { // from 9:00 to midnight
			t.Errorf("%d bytes before: Retry-After %q", tt.used, wait)
		}
		if log := l.log.String(); (tt.log == "") != (log == "") || !strings.Contains(log, tt.log) {
			t.Errorf("%d bytes before: log %q, want %q", tt.used, log, tt.log)
		}
	}
	if line := `excubitor_ingest_rejected_total{reason="daily_quota"} 2` + "\n"; !strings.Contains(scrape(l.metrics), line) {
		t.Errorf("no %s", line)
	}

	// What this process has stored counts at once, and once.
	l = newLimited(100)
	l.Limits.dailyBytes = 100_000
	l.store.used = 100_000 - 4000
	got, _ := l.send(5, "a", "192.0.2.1", "")
	l.expect(t, "a few that are not in the database yet", got, "202:3 429:2")
	for range 2 {
		if err := l.Limits.Save(t.Context(), l.store); err != nil {
			t.Fatal(err)
		}
	}
	got, _ = l.send(1, "a", "192.0.2.1", "")
	l.expect(t, "after they are saved", got, "429:1")
	if l.store.used != 100_000-4000+3*1028 {
		t.Errorf("%d bytes saved", l.store.used)
	}
	l.Limits.dailyBytes = 0
	got, _ = l.send(1, "a", "192.0.2.1", "")
	l.expect(t, "no quota", got, "202:1")
}

func TestTheMemoryOfTheLimitsIsBounded(t *testing.T) {
	b := newBuckets(1)
	for i := range maxSenders + 10 {
		b.take(strconv.Itoa(i), start, true)
	}
	if len(b.entries) > maxSenders {
		t.Errorf("%d senders", len(b.entries))
	}
}
