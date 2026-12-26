// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sonphfs/excubitorhq/internal/app/engine"
	"github.com/sonphfs/excubitorhq/internal/app/ingest"
	"github.com/sonphfs/excubitorhq/internal/clock"
	"github.com/sonphfs/excubitorhq/internal/platform/db"
	"github.com/sonphfs/excubitorhq/internal/platform/db/dbtest"
	"github.com/sonphfs/excubitorhq/internal/store"
)

// The second acceptance test of EXC-357: one token sends at its limit for 10
// minutes, and alert_event stays below the quota, also after the engine has
// read the events.
func TestAlertEventStaysWithinTheQuota(t *testing.T) {
	t.Parallel()
	const rate, quota = 10, 5 << 20
	pool := dbtest.Open(t, dbtest.New(t))
	c := clock.NewFake(time.Date(2027, 1, 4, 9, 0, 0, 0, time.UTC))
	if err := db.EnsurePartitions(t.Context(), pool, c.Now()); err != nil {
		t.Fatal(err)
	}
	s := store.New(pool)
	if err := s.EnsureDefault(t.Context(), "generic", c.Now()); err != nil {
		t.Fatal(err)
	}
	if err := s.SetDefaultToken(t.Context(), ingestToken, c.Now()); err != nil {
		t.Fatal(err)
	}
	quiet := slog.New(slog.DiscardHandler)
	ctx, stop := context.WithCancel(t.Context())
	var running sync.WaitGroup
	defer running.Wait()
	defer stop()
	events := ingest.NewBatcher(s)
	running.Go(func() { events.Run(ctx) })
	limits := ingest.NewLimits(rate, quota, nil, quiet)
	handler := &ingest.Handler{Tokens: s, Events: events, Clock: c, Logger: quiet, MaxBody: 1 << 20, Limits: limits}

	// Many at once, so that they share commits.
	const senders = 10
	statuses, sent := map[int]int{}, int64(0)
	var mu sync.Mutex
	for second := range 10 * 60 {
		var group sync.WaitGroup
		for sender := range senders {
			group.Go(func() {
				// From 100 bytes to 6 KB that hardly get smaller, half of
				// them in what the engine keeps a second time.
				text := random(second*senders+sender, sender*sender*32)
				payload := fmt.Sprintf(`{"title":"Disk %d of host %d is full","labels":{"text":%q},"text":%q}`, sender, second, text, text)
				r := httptest.NewRequestWithContext(ctx, http.MethodPost, ingest.Path+"generic", strings.NewReader(payload))
				r.Header.Set("Authorization", "Bearer "+ingestToken)
				w := httptest.NewRecorder()
				handler.ServeHTTP(w, r)
				mu.Lock()
				defer mu.Unlock()
				if statuses[w.Code]++; w.Code == http.StatusAccepted {
					sent += store.EventBytes(len(payload))
				}
			})
		}
		group.Wait()
		if err := limits.Save(ctx, s); err != nil {
			t.Fatal(err)
		}
		c.Advance(time.Second)
	}
	if statuses[http.StatusAccepted] == 0 || statuses[http.StatusTooManyRequests] == 0 || len(statuses) != 2 {
		t.Fatalf("statuses %v", statuses)
	}
	if i, err := s.IntegrationOfToken(ctx, ingestToken, c.Now()); err != nil || i.UsedToday != sent || sent > quota+senders*store.EventBytes(10_000) {
		t.Errorf("counted %d bytes, sent %d, %v; the quota is %d", i.UsedToday, sent, err, quota)
	}

	running.Go(func() {
		_ = (&engine.Engine{
			Inbox: s, Timers: s, Clock: c, Logger: quiet, OrganizationID: store.Default.OrganizationID, ChatID: "42", RecordShifts: s.RecordShifts,
			MaintainPartitions: func(context.Context, time.Time) error { return nil },
		}).Run(ctx)
	})
	waitUntil(t, "the engine has read the events", func() bool {
		var left int
		return pool.QueryRow(ctx, "SELECT count(*) FROM alert_event WHERE processed_at IS NULL").Scan(&left) == nil && left == 0
	})
	var size int64
	if err := pool.QueryRow(ctx, "SELECT sum(pg_total_relation_size(relid)) FROM pg_partition_tree('alert_event')").Scan(&size); err != nil {
		t.Fatal(err)
	}
	t.Logf("%d of %d requests accepted, %d bytes counted, %d in alert_event", statuses[http.StatusAccepted], 10*60*senders, sent, size)
	if size > quota {
		t.Errorf("alert_event has %d bytes, more than the quota of %d", size, quota)
	}
}

// random returns a text that is always the same for a seed.
func random(seed, length int) string {
	var text strings.Builder
	for i := 0; text.Len() < length; i++ {
		sum := sha256.Sum256(fmt.Append(nil, seed, " ", i))
		text.WriteString(base64.StdEncoding.EncodeToString(sum[:]))
	}
	return text.String()[:length]
}
