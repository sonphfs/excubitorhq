// SPDX-License-Identifier: Apache-2.0

package db

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	// daysAhead is how many future days always have a partition (ADR-0010).
	daysAhead = 7
	// dropLockTimeout is how long a drop waits for its lock. New alerts wait
	// behind it, so it gives up soon and is tried again later.
	dropLockTimeout = "1s"
)

// The name of a partition is this and the day.
const partitionLayout = "alert_event_p20060102"

// EnsurePartitions creates the missing partitions of alert_event for the UTC
// day of now and the 7 days after it. It is safe to repeat.
func EnsurePartitions(ctx context.Context, pool *pgxpool.Pool, now time.Time) error {
	for i := range daysAhead + 1 {
		day := now.UTC().AddDate(0, 0, i).Format(time.DateOnly)
		if _, err := pool.Exec(ctx, "SELECT alert_event_create_partition($1::text::date)", day); err != nil {
			return fmt.Errorf("create the alert_event partition of %s: %w", day, err)
		}
	}
	return nil
}

// Partitions is the state of the partitions of alert_event after a run of
// MaintainPartitions.
type Partitions struct {
	Dropped []string
	// Overdue are the partitions past the retention time that still exist.
	// They hold events that the engine has not processed, or were in use.
	Overdue []string
	// TomorrowMissing warns that ingest will stop at midnight UTC.
	TomorrowMissing bool
}

// MaintainPartitions creates the partitions for the coming days, and drops
// those whose whole day is older than the retention time. It returns the
// state even with an error, or nil if it could not read it.
func MaintainPartitions(ctx context.Context, pool *pgxpool.Pool, now time.Time, retentionDays int) (*Partitions, error) {
	problems := EnsurePartitions(ctx, pool, now)
	existing, err := partitions(ctx, pool)
	if err != nil {
		return nil, errors.Join(problems, err)
	}
	today := now.UTC().Truncate(24 * time.Hour)
	state := &Partitions{TomorrowMissing: true}
	for _, day := range existing {
		if day.Equal(today.AddDate(0, 0, 1)) {
			state.TomorrowMissing = false
		}
		// The day has ended retentionDays ago or earlier.
		if day.AddDate(0, 0, 1+retentionDays).After(now) {
			continue
		}
		name := day.Format(partitionLayout)
		dropped, busy, err := dropPartition(ctx, pool, name)
		if err != nil {
			problems = errors.Join(problems, fmt.Errorf("drop %s: %w", name, err))
		}
		switch {
		case busy: // another replica reports the result
		case dropped:
			state.Dropped = append(state.Dropped, name)
		default:
			state.Overdue = append(state.Overdue, name)
		}
	}
	return state, problems
}

// partitions returns the days that have a partition, the oldest first. A
// partition with another name is not ours to drop.
func partitions(ctx context.Context, pool *pgxpool.Pool) ([]time.Time, error) {
	rows, err := pool.Query(ctx, `SELECT c.relname FROM pg_inherits AS i JOIN pg_class AS c ON c.oid = i.inhrelid
		WHERE i.inhparent = 'alert_event'::regclass ORDER BY c.relname`)
	if err != nil {
		return nil, fmt.Errorf("list the partitions of alert_event: %w", err)
	}
	names, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, fmt.Errorf("list the partitions of alert_event: %w", err)
	}
	var days []time.Time
	for _, name := range names {
		if day, err := time.Parse(partitionLayout, name); err == nil {
			days = append(days, day)
		}
	}
	return days, nil
}

// dropPartition removes a partition with all its events. It leaves one alone
// that still has an event for the engine: that would be a lost alert. It is
// busy if another replica is dropping it.
func dropPartition(ctx context.Context, pool *pgxpool.Pool, name string) (dropped, busy bool, err error) {
	table := pgx.Identifier{name}.Sanitize()
	alone, err := Alone(ctx, pool, name, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT set_config('lock_timeout', $1, true)", dropLockTimeout); err != nil {
			return err
		}
		// Another replica can have dropped it a moment ago.
		var exists bool
		// Not to_regclass, which can answer from an old cache.
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT FROM pg_inherits AS i JOIN pg_class AS c ON c.oid = i.inhrelid
			WHERE i.inhparent = 'alert_event'::regclass AND c.relname = $1)`, name).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			dropped = true // by another replica
			return nil
		}
		var waiting bool
		if err := tx.QueryRow(ctx, "SELECT EXISTS (SELECT FROM "+table+" WHERE processed_at IS NULL)").Scan(&waiting); err != nil || waiting {
			return err
		}
		if _, err := tx.Exec(ctx, "DROP TABLE "+table); err != nil {
			return err
		}
		dropped = true
		return nil
	})
	return dropped && err == nil, !alone && err == nil, err
}
