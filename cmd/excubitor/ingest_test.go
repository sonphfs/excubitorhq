// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/sonphfs/excubitorhq/internal/app/config"
	"github.com/sonphfs/excubitorhq/internal/app/ingest"
	"github.com/sonphfs/excubitorhq/internal/clock"
	"github.com/sonphfs/excubitorhq/internal/platform/db/dbtest"
	secrets "github.com/sonphfs/excubitorhq/internal/platform/token"
)

// The acceptance test of EXC-152: a process that is killed while it writes
// batches loses nothing that it has accepted.
func TestNothingAcceptedIsLostInAKill(t *testing.T) {
	t.Parallel()
	_, telegramURL := startTelegram(t)
	databaseURL := dbtest.New(t)
	s := startServer(t, databaseURL, telegramURL, "ingest")

	const senders, before = 32, 500
	var mu sync.Mutex
	var accepted []string
	enough := make(chan struct{})
	failed := make(chan struct{}, senders)
	client := &http.Client{Transport: &http.Transport{MaxIdleConnsPerHost: senders}}
	var running sync.WaitGroup
	for sender := range senders {
		running.Go(func() {
			for i := 0; ; i++ {
				payload := fmt.Sprintf(`{"title":"%d-%d"}`, sender, i)
				r, err := http.NewRequestWithContext(t.Context(), http.MethodPost, "http://"+s.address+ingest.Path+"generic/"+ingestToken, strings.NewReader(payload))
				if err != nil {
					t.Error(err)
					return
				}
				answer, err := client.Do(r)
				if err != nil {
					failed <- struct{}{} // killed
					return
				}
				_, _ = io.Copy(io.Discard, answer.Body)
				_ = answer.Body.Close()
				if answer.StatusCode != http.StatusAccepted {
					t.Errorf("status %d", answer.StatusCode)
					failed <- struct{}{}
					return
				}
				mu.Lock()
				if accepted = append(accepted, payload); len(accepted) == before {
					close(enough)
				}
				mu.Unlock()
			}
		})
	}
	select {
	case <-enough:
	case <-failed:
		t.Error("a sender failed before the kill")
	}
	if err := s.command.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	running.Wait()

	rows, err := dbtest.Open(t, databaseURL).Query(t.Context(), "SELECT convert_from(raw_payload, 'UTF8') FROM alert_event")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	stored := map[string]int{}
	for rows.Next() {
		var payload string
		if err := rows.Scan(&payload); err != nil {
			t.Fatal(err)
		}
		stored[payload]++
	}
	if rows.Err() != nil {
		t.Fatal(rows.Err())
	}
	for _, payload := range accepted {
		if stored[payload] != 1 {
			t.Errorf("%s was accepted and is stored %d times", payload, stored[payload])
		}
	}
	t.Logf("%d accepted, %d stored", len(accepted), len(stored))
}

// A request that has begun before SIGTERM still gets its 202.
func TestSIGTERMFinishesARequest(t *testing.T) {
	t.Parallel()
	_, telegramURL := startTelegram(t)
	s := startServer(t, dbtest.New(t), telegramURL, "ingest")
	connection, err := (&net.Dialer{}).DialContext(t.Context(), "tcp", s.address)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = connection.Close() }()
	const body = `{"title":"slow"}`
	_, err = fmt.Fprintf(connection, "POST %sgeneric HTTP/1.1\r\nHost: x\r\nAuthorization: Bearer %s\r\nContent-Length: %d\r\n\r\n%s",
		ingest.Path, ingestToken, len(body), body[:4])
	if err != nil {
		t.Fatal(err)
	}
	wall := clock.NewSystem()
	_ = wall.Sleep(t.Context(), 200*time.Millisecond) // the handler is reading
	if err := s.command.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	_ = wall.Sleep(t.Context(), 200*time.Millisecond) // the server is stopping
	if _, err := io.WriteString(connection, body[4:]); err != nil {
		t.Fatal(err)
	}
	answer, err := http.ReadResponse(bufio.NewReader(connection), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer answer.Body.Close()
	if answer.StatusCode != http.StatusAccepted {
		t.Errorf("status %d, want 202", answer.StatusCode)
	}
	<-s.logged
	if err := s.command.Wait(); err != nil {
		t.Errorf("the server did not stop cleanly: %v", err)
	}
}

// AC-N15-03, the acceptance test of EXC-357: one token sends at ten times its
// limit, and the source with another token does not notice.
func TestAFloodDoesNotSlowOtherSources(t *testing.T) {
	t.Parallel()
	const rate, seconds, normal = 20, 4, 25
	_, telegramURL := startTelegram(t)
	databaseURL := dbtest.New(t)
	server := startServer(t, databaseURL, telegramURL, "ingest", config.IngestRate+"="+strconv.Itoa(rate))
	pool := dbtest.Open(t, databaseURL)
	other := strings.Repeat("another-", 4)
	if _, err := pool.Exec(t.Context(), `WITH i AS (
			INSERT INTO integration (organization_id, id, name, source_type, created_at, updated_at)
			SELECT organization_id, gen_random_uuid(), 'Other', source_type, now(), now() FROM integration RETURNING *)
		INSERT INTO integration_token (organization_id, id, integration_id, token_prefix, token_hash, created_at)
		SELECT organization_id, gen_random_uuid(), id, 'other', $1, now() FROM i`, secrets.Hash(other)); err != nil {
		t.Fatal(err)
	}
	wall := clock.NewSystem()
	client := &http.Client{Transport: &http.Transport{MaxIdleConnsPerHost: 64}}
	defer client.CloseIdleConnections()
	send := func(token string) (status int, retryAfter string, took time.Duration) {
		r, err := http.NewRequestWithContext(t.Context(), http.MethodPost, "http://"+server.address+ingest.Path+"generic/"+token, strings.NewReader(`{"title":"x"}`))
		if err != nil {
			t.Error(err)
			return 0, "", 0
		}
		began := wall.Now()
		answer, err := client.Do(r)
		if err != nil {
			t.Error(err)
			return 0, "", 0
		}
		_, _ = io.Copy(io.Discard, answer.Body)
		_ = answer.Body.Close()
		return answer.StatusCode, answer.Header.Get("Retry-After"), wall.Now().Sub(began)
	}
	// p99 of the source that keeps to its limit, whose requests must all pass.
	measure := func() time.Duration {
		var all []time.Duration
		for range normal * seconds {
			status, _, took := send(other)
			if status != http.StatusAccepted {
				t.Errorf("the other source gets status %d", status)
			}
			all = append(all, took)
			_ = wall.Sleep(t.Context(), time.Second/normal)
		}
		slices.Sort(all)
		return all[(len(all)-1)*99/100]
	}

	quiet := measure()
	// What the first source may save up is gone before the measurement.
	for {
		if status, _, _ := send(ingestToken); status == http.StatusTooManyRequests {
			break
		}
	}
	var accepted, refused atomic.Int32
	var running sync.WaitGroup
	flooding, stop := context.WithCancel(t.Context())
	for range 10 {
		running.Go(func() {
			for wall.Sleep(flooding, time.Second/rate) == nil {
				switch status, retryAfter, _ := send(ingestToken); {
				case status == http.StatusTooManyRequests && retryAfter == "1":
					refused.Add(1)
				case status == http.StatusAccepted:
					accepted.Add(1)
				default:
					t.Errorf("the flood gets status %d, Retry-After %q", status, retryAfter)
				}
			}
		})
	}
	flooded := measure()
	stop()
	running.Wait()
	t.Logf("p99 of the other source: %v, and %v in a flood of which %d requests were accepted and %d refused", quiet, flooded, accepted.Load(), refused.Load())
	if flooded > max(500*time.Millisecond, 3*quiet) {
		t.Errorf("p99 of the other source: %v in the flood, %v without it", flooded, quiet)
	}
	if accepted.Load() > rate*(2*seconds+2) || refused.Load() < 2*accepted.Load() {
		t.Errorf("%d requests of the flood accepted, %d refused", accepted.Load(), refused.Load())
	}
	if _, metrics := get(t, "http://"+server.internal+"/metrics"); !strings.Contains(metrics, `excubitor_ingest_rejected_total{reason="integration_rate"}`) || strings.Contains(metrics, `{reason="integration_rate"} 0`) {
		t.Error("the refused requests are not counted")
	}
}

// TestMeasureIngest prints how long a request waits for its 202, over HTTP
// and with 2 KB payloads. It proves nothing by itself, so it runs only when
// asked (docs/testing.md).
func TestMeasureIngest(t *testing.T) {
	if os.Getenv("EXCUBITOR_TEST_MEASURE") == "" {
		t.Skip("EXCUBITOR_TEST_MEASURE is not set")
	}
	_, telegramURL := startTelegram(t)
	s := startServer(t, dbtest.New(t), telegramURL, "ingest", config.IngestRate+"=100000")
	payload := fmt.Sprintf(`{"title":"x","text":%q}`, strings.Repeat("a", 2000))
	client := &http.Client{Transport: &http.Transport{MaxIdleConnsPerHost: 256}}
	var mu sync.Mutex
	var took []time.Duration
	wall := clock.NewSystem()
	send := func(due time.Time) {
		r, err := http.NewRequestWithContext(t.Context(), http.MethodPost, "http://"+s.address+ingest.Path+"generic/"+ingestToken, strings.NewReader(payload))
		if err != nil {
			t.Error(err)
			return
		}
		answer, err := client.Do(r)
		if err != nil {
			t.Error(err)
			return
		}
		_, _ = io.Copy(io.Discard, answer.Body)
		_ = answer.Body.Close()
		mu.Lock()
		defer mu.Unlock()
		if took = append(took, wall.Now().Sub(due)); answer.StatusCode != http.StatusAccepted {
			t.Errorf("status %d", answer.StatusCode)
		}
	}
	report := func(what string, d time.Duration) {
		slices.Sort(took)
		at := func(share float64) time.Duration {
			return took[int(share*float64(len(took)-1))].Round(10 * time.Microsecond)
		}
		t.Logf("%s: %d requests, %.0f/s, p50 %v, p99 %v, max %v", what, len(took), float64(len(took))/d.Seconds(), at(0.5), at(0.99), at(1))
		took = nil
	}

	// Requests come on time even if the server is slow, and their time
	// counts from when they were due.
	const rate, length = 500, 20 * time.Second
	var running sync.WaitGroup
	begin := wall.Now()
	for i := range int(rate * length / time.Second) {
		due := begin.Add(time.Duration(i) * time.Second / rate)
		_ = wall.Sleep(t.Context(), due.Sub(wall.Now()))
		running.Go(func() { send(due) })
	}
	running.Wait()
	report("500 a second", length)

	const senders, rush = 64, 5 * time.Second
	begin = wall.Now()
	for range senders {
		running.Go(func() {
			for wall.Now().Sub(begin) < rush {
				send(wall.Now())
			}
		})
	}
	running.Wait()
	report("64 senders without a pause", rush)
}
