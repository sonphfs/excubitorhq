// SPDX-License-Identifier: Apache-2.0

// Package db opens connections to PostgreSQL, applies the schema migrations
// and looks after the partitions of alert_event.
package db

import (
	"context"
	"fmt"
	"net"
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
	// TransactionPause is how long a transaction may do nothing before
	// PostgreSQL ends it. It bounds how long a process that hangs or has
	// lost its network keeps its locks. 0 is no limit; not with PollOnly.
	TransactionPause time.Duration

	// PollOnly is for a database behind PgBouncer in transaction mode, where
	// two transactions may use two connections. Nothing may then depend on
	// the state of a connection: no LISTEN, no named prepared statements,
	// and no limits, because PgBouncer refuses the parameters. Set them with
	// ALTER ROLE instead (docs/running.md).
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
	config.ConnConfig.DialFunc = dialer.DialContext
	if config.ConnConfig.ConnectTimeout == pgxConnectTimeout {
		config.ConnConfig.ConnectTimeout = connectTimeout
	}
	params := config.ConnConfig.RuntimeParams
	params["application_name"] = "excubitor-" + o.Name
	if o.PollOnly {
		config.ConnConfig.DefaultQueryExecMode = pgx.QueryExecModeCacheDescribe
	} else {
		params["statement_timeout"] = milliseconds(o.StatementTimeout)
		if o.LockTimeout > 0 {
			params["lock_timeout"] = milliseconds(o.LockTimeout)
		}
		if o.TransactionPause > 0 {
			params["idle_in_transaction_session_timeout"] = milliseconds(o.TransactionPause)
		}
		// PostgreSQL also has to notice that this process is gone.
		params["tcp_keepalives_idle"] = seconds(keepAlive.Idle)
		params["tcp_keepalives_interval"] = seconds(keepAlive.Interval)
		params["tcp_keepalives_count"] = strconv.Itoa(keepAlive.Count)
		params["tcp_user_timeout"] = milliseconds(userTimeout)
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

// The end of a connection whose other side does not answer any more, for
// example because the network is cut. Without it a query can hang for a
// quarter of an hour, and an idle connection for hours.
var (
	keepAlive = net.KeepAliveConfig{Enable: true, Idle: 5 * time.Second, Interval: 2 * time.Second, Count: 2}
	dialer    = &net.Dialer{KeepAliveConfig: keepAlive, Control: setUserTimeout}
)

const (
	userTimeout       = 10 * time.Second // for data that nobody confirms; keepalive does not cover it
	connectTimeout    = 5 * time.Second  // for each host, unless the URL has connect_timeout
	pgxConnectTimeout = 2 * time.Minute  // what pgx takes if the URL has none
)

func seconds(d time.Duration) string { return strconv.Itoa(int(d.Seconds())) }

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
