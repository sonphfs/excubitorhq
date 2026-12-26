// SPDX-License-Identifier: Apache-2.0

package ingest

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/sonphfs/excubitorhq/internal/platform/obs"
	"github.com/sonphfs/excubitorhq/internal/store"
)

// batches records what is written. The commit of a batch waits for commit.
type batches struct {
	commit chan error

	mu      sync.Mutex
	next    int64
	written []string // the organization and the number of events
	ids     map[string]int64
}

func (b *batches) InsertEvents(_ context.Context, organizationID string, events []store.NewEvent) ([]int64, error) {
	if err := <-b.commit; err != nil {
		return nil, err
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.written = append(b.written, fmt.Sprint(organizationID, " ", len(events)))
	ids := make([]int64, len(events))
	for i, e := range events {
		b.next++
		ids[i], b.ids[string(e.Payload)] = b.next, b.next
	}
	return ids, nil
}

// batching runs do with a batcher and stops it at the end.
func batching(t *testing.T, do func(t *testing.T, s *batches, insert func(ctx context.Context, organizationID, payload string) <-chan error, stop func())) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		s := &batches{commit: make(chan error), ids: map[string]int64{}}
		b, metrics := NewBatcher(s), obs.NewMetrics()
		b.Metrics = metrics.Ingest()
		ctx, cancel := context.WithCancel(t.Context())
		stopped := make(chan struct{})
		go func() { defer close(stopped); b.Run(ctx) }()
		do(t, s, func(ctx context.Context, organizationID, payload string) <-chan error {
			answer := make(chan error, 1)
			go func() {
				id, err := b.Insert(ctx, organizationID, store.NewEvent{Payload: []byte(payload)})
				s.mu.Lock()
				defer s.mu.Unlock()
				if err == nil && (id == 0 || id != s.ids[payload]) {
					err = fmt.Errorf("the ID is %d, and that of the event is %d", id, s.ids[payload])
				}
				answer <- err
			}()
			synctest.Wait()
			return answer
		}, cancel)
		cancel()
		<-stopped
		// Each commit is counted, and none that failed.
		if want := fmt.Sprintf("excubitor_ingest_commit_batch_events_count %d\n", len(s.written)); !strings.Contains(scrape(metrics), want) {
			t.Errorf("no line %s in\n%s", want, scrape(metrics))
		}
	})
}

func pending(answer <-chan error) bool {
	synctest.Wait()
	return len(answer) == 0
}

func TestEventsGatherWhileTheDatabaseIsBusy(t *testing.T) {
	batching(t, func(t *testing.T, s *batches, insert func(context.Context, string, string) <-chan error, _ func()) {
		var answers []<-chan error
		for i := range writers + maxEvents + 10 {
			answers = append(answers, insert(t.Context(), "a", fmt.Sprint(i)))
		}
		if !pending(answers[0]) {
			t.Error("an answer came before the commit")
		}
		s.commit <- nil // one alone
		synctest.Wait()
		s.commit <- nil // the other alone
		synctest.Wait()
		s.commit <- nil
		s.commit <- nil
		for i, answer := range answers {
			if err := <-answer; err != nil {
				t.Errorf("event %d: %v", i, err)
			}
		}
		slices.Sort(s.written)
		if want := []string{"a 1", "a 1", "a 10", "a 100"}; !slices.Equal(s.written, want) {
			t.Errorf("batches %v, want %v", s.written, want)
		}
	})
}

func TestLargePayloadsEndABatch(t *testing.T) {
	batching(t, func(t *testing.T, s *batches, insert func(context.Context, string, string) <-chan error, _ func()) {
		var answers []<-chan error
		for i := range writers + 6 {
			answers = append(answers, insert(t.Context(), "a", fmt.Sprint(i)+strings.Repeat("x", maxPayload)))
		}
		for range writers + 2 {
			s.commit <- nil
			synctest.Wait()
		}
		for _, answer := range answers {
			if err := <-answer; err != nil {
				t.Error(err)
			}
		}
		slices.Sort(s.written)
		if want := []string{"a 1", "a 1", "a 2", "a 4"}; !slices.Equal(s.written, want) {
			t.Errorf("batches %v, want %v", s.written, want)
		}
	})
}

// Organizations do not share a transaction, so one cannot fail another.
func TestAFailedCommitReachesItsRequestsOnly(t *testing.T) {
	batching(t, func(t *testing.T, s *batches, insert func(context.Context, string, string) <-chan error, _ func()) {
		var answers []<-chan error
		for i := range writers {
			answers = append(answers, insert(t.Context(), "a", fmt.Sprint(i)))
		}
		var mixed []<-chan error
		for i, organizationID := range []string{"a", "b", "a", "b"} {
			mixed = append(mixed, insert(t.Context(), organizationID, fmt.Sprint("mixed ", i)))
		}
		broken := errors.New("broken")
		for range answers {
			s.commit <- nil
			synctest.Wait()
		}
		s.commit <- broken
		s.commit <- nil
		var failed []bool
		for _, answer := range mixed {
			failed = append(failed, errors.Is(<-answer, broken))
		}
		if failed[0] != failed[2] || failed[1] != failed[3] || failed[0] == failed[1] {
			t.Errorf("failed: %v, want both events of one organization", failed)
		}
		for _, answer := range answers {
			if err := <-answer; err != nil {
				t.Error(err)
			}
		}
	})
}

func TestARequestThatGoesAwayDoesNotBlock(t *testing.T) {
	batching(t, func(t *testing.T, s *batches, insert func(context.Context, string, string) <-chan error, _ func()) {
		var answers []<-chan error
		for i := range writers {
			answers = append(answers, insert(t.Context(), "a", fmt.Sprint(i)))
		}
		ctx, leave := context.WithTimeout(t.Context(), time.Second)
		defer leave()
		gone := insert(ctx, "a", "gone")
		if err := <-gone; !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("got %v", err)
		}
		for _, answer := range answers {
			s.commit <- nil
			_ = answer
		}
		for _, answer := range answers {
			if err := <-answer; err != nil {
				t.Error(err)
			}
		}
		if slices.Contains(s.written, "a 2") || s.ids["gone"] != 0 {
			t.Error("the event of a request that went away before was stored")
		}
	})
}

func TestStopFinishesTheCommit(t *testing.T) {
	batching(t, func(t *testing.T, s *batches, insert func(context.Context, string, string) <-chan error, stop func()) {
		answer := insert(t.Context(), "a", "last")
		stop()
		if !pending(answer) {
			t.Fatal("an answer came before the commit")
		}
		s.commit <- nil
		if err := <-answer; err != nil {
			t.Error(err)
		}
	})
}
