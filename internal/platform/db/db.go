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
	StatementTimeout time.Duration // 0 is none
	LockTimeout      time.Duration // 0 is the default of the server; not with PollOnly

	// PollOnly is for a database behind PgBouncer in transaction mode, where
	// two transactions may use two connections. Nothing may then depend on
	// the state of a connection: no LISTEN, no named prepared statements,
	// and no StatementTimeout, because PgBouncer refuses the parameter. Set
	// it with ALTER ROLE instead (docs/running.md).
	PollOnly bool

	// Acquired hears how long each caller has waited for a connection, also
	// if it got none. It may be nil.
	Acquired func(waited time.Duration)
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
		params["statement_timeout"] = milliseconds(o.StatementTimeout)
		if o.LockTimeout > 0 {
			params["lock_timeout"] = milliseconds(o.LockTimeout)
		}
	}

	if o.Acquired != nil {
		config.ConnConfig.Tracer = acquireTracer{clock.NewSystem(), o.Acquired}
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

func milliseconds(d time.Duration) string { return strconv.FormatInt(d.Milliseconds(), 10) }

// acquireTracer measures the wait for a connection. pgx accepts only a tracer
// of queries, so it is one that does nothing for them.
type acquireTracer struct {
	clock    clock.Clock
	acquired func(waited time.Duration)
}

type acquireBegan struct{}

func (t acquireTracer) TraceAcquireStart(ctx context.Context, _ *pgxpool.Pool, _ pgxpool.TraceAcquireStartData) context.Context {
	return context.WithValue(ctx, acquireBegan{}, t.clock.Now())
}

func (t acquireTracer) TraceAcquireEnd(ctx context.Context, _ *pgxpool.Pool, _ pgxpool.TraceAcquireEndData) {
	if began, ok := ctx.Value(acquireBegan{}).(time.Time); ok {
		t.acquired(t.clock.Now().Sub(began))
	}
}

func (acquireTracer) TraceQueryStart(ctx context.Context, _ *pgx.Conn, _ pgx.TraceQueryStartData) context.Context {
	return ctx
}

func (acquireTracer) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

// TimeSource reads the time of PostgreSQL, the only authority for business
// time (ADR-0012).
func TimeSource(pool *pgxpool.Pool) clock.Source {
	return func(ctx context.Context) (now time.Time, err error) {
		err = pool.QueryRow(ctx, clock.PostgresQuery).Scan(&now)
		return now, err
	}
}
