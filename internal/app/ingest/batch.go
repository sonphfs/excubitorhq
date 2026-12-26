// SPDX-License-Identifier: Apache-2.0

package ingest

import (
	"context"
	"sync"
	"time"

	"github.com/sonphfs/excubitorhq/internal/platform/obs"
	"github.com/sonphfs/excubitorhq/internal/store"
)

const (
	// writers is how many commits can run at the same time. While they are
	// busy, new events gather for the next one.
	writers = 2
	// maxEvents and maxBytes end a batch. One event may be larger than
	// maxBytes allows for the rest.
	maxEvents = 100
	maxBytes  = 4 << 20
	// writeTimeout is for a database that does not answer at all.
	writeTimeout = 15 * time.Second
)

// EventStore writes events in one transaction. When it returns without an
// error, they are committed.
type EventStore interface {
	InsertEvents(ctx context.Context, organizationID string, events []store.NewEvent) ([]int64, error)
}

// Batcher writes the events of many requests with few commits (EXC-152). It
// never waits for a batch to fill: an event that comes alone is written at
// once, and batches grow by themselves when the database is the slow part.
type Batcher struct {
	Metrics *obs.IngestMetrics // may be nil

	store EventStore
	queue chan *waiting
}

type waiting struct {
	organizationID string
	event          store.NewEvent
	done           chan result
}

type result struct {
	id  int64
	err error
}

// NewBatcher returns a batcher that works while Run does.
func NewBatcher(s EventStore) *Batcher { return &Batcher{store: s, queue: make(chan *waiting)} }

// Insert stores an event and returns its ID after the commit. An error does
// not prove that the event is not stored.
func (b *Batcher) Insert(ctx context.Context, organizationID string, event store.NewEvent) (int64, error) {
	w := &waiting{organizationID: organizationID, event: event, done: make(chan result, 1)}
	select {
	case b.queue <- w:
	case <-ctx.Done():
		return 0, ctx.Err()
	}
	select {
	case r := <-w.done:
		return r.id, r.err
	case <-ctx.Done():
		return 0, ctx.Err()
	}
}

// Run writes until ctx ends. Stop the server before, so that no request is
// left without an answer.
func (b *Batcher) Run(ctx context.Context) {
	var running sync.WaitGroup
	for range writers {
		running.Go(func() {
			for {
				select {
				case first := <-b.queue:
					b.write(ctx, b.gather(first))
				case <-ctx.Done():
					return
				}
			}
		})
	}
	running.Wait()
}

// gather takes what is already in the queue.
func (b *Batcher) gather(first *waiting) []*waiting {
	batch, size := []*waiting{first}, len(first.event.Payload)
	for len(batch) < maxEvents && size < maxBytes {
		select {
		case w := <-b.queue:
			batch = append(batch, w)
			size += len(w.event.Payload)
		default:
			return batch
		}
	}
	return batch
}

// write uses one transaction for each organization of a batch. It goes on
// when ctx ends, because requests wait for the answer.
func (b *Batcher) write(ctx context.Context, batch []*waiting) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), writeTimeout)
	defer cancel()
	byOrganization := map[string][]*waiting{}
	for _, w := range batch {
		byOrganization[w.organizationID] = append(byOrganization[w.organizationID], w)
	}
	for organizationID, group := range byOrganization {
		events := make([]store.NewEvent, len(group))
		for i, w := range group {
			events[i] = w.event
		}
		ids, err := b.store.InsertEvents(ctx, organizationID, events)
		if err == nil {
			b.Metrics.Committed(len(events))
		}
		for i, w := range group {
			if err != nil {
				w.done <- result{err: err}
			} else {
				w.done <- result{id: ids[i]}
			}
		}
	}
}
