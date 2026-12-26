// SPDX-License-Identifier: Apache-2.0

package store

import (
	"context"
	"fmt"
	"time"

	"github.com/sonphfs/excubitorhq/internal/store/gen"
)

// Backlog is what waits in a queue.
type Backlog struct {
	Rows   int64         // that wait
	Taken  int64         // that a process is working on; only the outbox knows them
	Oldest time.Duration // how long the first of them has waited; 0 if there is none
}

// InboxBacklog returns the events that no engine has processed. They wait
// since they were received.
func (s *Store) InboxBacklog(ctx context.Context, organizationID string, now time.Time) (Backlog, error) {
	row, err := s.queries.InboxBacklog(ctx, gen.InboxBacklogParams{OrganizationID: organizationID, Column2: now})
	if err != nil {
		return Backlog{}, fmt.Errorf("read the backlog of the inbox: %w", err)
	}
	return Backlog{Rows: row.Count, Oldest: now.Sub(row.Oldest)}, nil
}

// TimerBacklog returns the timers that are due and not executed. They wait
// since they fell due.
func (s *Store) TimerBacklog(ctx context.Context, organizationID string, now time.Time) (Backlog, error) {
	row, err := s.queries.TimerBacklog(ctx, gen.TimerBacklogParams{OrganizationID: organizationID, Column2: now})
	if err != nil {
		return Backlog{}, fmt.Errorf("read the backlog of the timers: %w", err)
	}
	return Backlog{Rows: row.Count, Oldest: now.Sub(row.Oldest)}, nil
}

// OutboxBacklog returns the notifications that are not sent yet. They wait
// since they were created, also while the next try is not due.
func (s *Store) OutboxBacklog(ctx context.Context, organizationID string, now time.Time) (Backlog, error) {
	row, err := s.queries.OutboxBacklog(ctx, gen.OutboxBacklogParams{OrganizationID: organizationID, Column2: now})
	if err != nil {
		return Backlog{}, fmt.Errorf("read the backlog of the outbox: %w", err)
	}
	return Backlog{Rows: row.Pending, Taken: row.Sending, Oldest: now.Sub(row.Oldest)}, nil
}
