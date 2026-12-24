// SPDX-License-Identifier: Apache-2.0

// Package db opens connections to PostgreSQL, applies the schema migrations
// and looks after the partitions of alert_event.
package db

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/sonphfs/excubitorhq/internal/clock"
)

// Options sets the limits of one pool. Every role has its own (ADR-0002).
type Options struct {
	Name             string // shown by PostgreSQL as part of application_name
	MaxConns         int32
	StatementTimeout time.Duration

	// PollOnly is for a database behind PgBouncer in transaction mode, where
	// two transactions may use two connections. Nothing may then depend on
	// the state of a connection: no LISTEN, no named prepared statements,
	// and no StatementTimeout, because PgBouncer refuses the parameter. Set
	// it with ALTER ROLE instead (docs/running.md).
	PollOnly bool
}

// Open connects to the database at url and checks that it answers.
func Open(ctx context.Context, url string, o Options) (*pgxpool.Pool, error) {
	config, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, fmt.Errorf("database URL: %w", err)
	}
	config.MaxConns = o.MaxConns
	params := config.ConnConfig.RuntimeParams
	params["application_name"] = "excubitor-" + o.Name
	if o.PollOnly {
		config.ConnConfig.DefaultQueryExecMode = pgx.QueryExecModeCacheDescribe
	} else {
		params["statement_timeout"] = strconv.FormatInt(o.StatementTimeout.Milliseconds(), 10)
	}

	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		return nil, fmt.Errorf("open the database: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("connect to the database: %w", err)
	}
	return pool, nil
}

// TimeSource reads the time of PostgreSQL, the only authority for business
// time (ADR-0012).
func TimeSource(pool *pgxpool.Pool) clock.Source {
	return func(ctx context.Context) (now time.Time, err error) {
		err = pool.QueryRow(ctx, clock.PostgresQuery).Scan(&now)
		return now, err
	}
}

// daysAhead is how many future days always have a partition (ADR-0010).
const daysAhead = 7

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
