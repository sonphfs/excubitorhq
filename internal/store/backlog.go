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
	Rows   int64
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
