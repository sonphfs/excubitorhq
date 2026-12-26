// SPDX-License-Identifier: Apache-2.0

// Package store reads and writes business data. The queries are in the
// directory queries, and sqlc turns them into the package gen. The rules for
// both are in docs/store.md: the organization comes first (ADR-0009), and
// the time is an argument (ADR-0012).
package store

import (
	"context"
	"crypto/rand"
	"fmt"
	"reflect"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/sonphfs/excubitorhq/internal/store/gen"
)

// Store runs queries on one pool, or inside one transaction.
type Store struct {
	db interface {
		Begin(ctx context.Context) (pgx.Tx, error)
	}
	queries *gen.Queries
	bodies  *bodies

	created       map[string]int                  // by channel, the notifications of this transaction; nil outside of one
	reportCreated func(channel string, count int) // nil if nobody wants to know
}

// New returns a store on pool.
func New(pool *pgxpool.Pool) *Store {
	db := onPool{pool}
	return &Store{db: db, queries: gen.New(db), bodies: &bodies{}}
}

// ReportCreated has report called after each transaction that has created
// notifications. Call it before the store is in use.
func (s *Store) ReportCreated(report func(channel string, count int)) { s.reportCreated = report }

// inTx runs do in one transaction. It commits when do returns nil, and rolls
// back when do returns an error or panics. Do must use only the queries it
// receives: those of the store run outside of the transaction.
func (s *Store) inTx(ctx context.Context, do func(*gen.Queries) error) error {
	return s.InTx(ctx, func(tx *Store) error { return do(tx.queries) })
}

// InTx is inTx for a function that calls methods of the store. Those of tx
// run inside the transaction, each in a savepoint if it writes several rows.
// After an error of one, do must return: PostgreSQL refuses to go on.
func (s *Store) InTx(ctx context.Context, do func(tx *Store) error) error {
	created := map[string]int{}
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		return do(&Store{db: tx, queries: s.queries.WithTx(tx), bodies: s.bodies, created: created})
	})
	if err != nil {
		return err
	}
	for channel, count := range created {
		_ = s.countCreated(channel, int64(count), nil) // a transaction around this one can still fail
	}
	return nil
}

// countCreated is for a query that has created notifications.
func (s *Store) countCreated(channel string, rows int64, err error) error {
	switch {
	case rows == 0:
	case s.created != nil: // the transaction reports them
		s.created[channel] += int(rows)
	case s.reportCreated != nil:
		s.reportCreated(channel, int(rows))
	}
	return err
}

// update reads and locks a row, lets change edit it, and writes it. A row
// that change leaves as it is keeps its update time. Change must replace a
// slice, not edit its elements.
func update[T any](ctx context.Context, s *Store, change func(*T), read func(*gen.Queries) (T, error), write func(*gen.Queries, T) (T, error)) (T, error) {
	var row T
	err := s.inTx(ctx, func(q *gen.Queries) error {
		before, err := read(q)
		if err != nil {
			return err
		}
		row = before
		if change(&row); reflect.DeepEqual(row, before) {
			return nil
		}
		row, err = write(q, row)
		return err
	})
	if err != nil {
		var none T
		return none, err
	}
	return row, nil
}

// Integration names one alert source of one organization.
type Integration struct {
	OrganizationID string
	ID             string
	// UsedToday is the sum of EventBytes of what it has sent on this UTC day.
	UsedToday int64
}

// Default is the only integration until integrations can be managed (M1a).
// The fixed identifiers let every process find it without asking.
var Default = Integration{
	OrganizationID: "00000000-0000-4000-8000-000000000001",
	ID:             "00000000-0000-4000-8000-000000000002",
}

// EnsureDefault creates the default organization and integration if they are
// missing. sourceType, a setting of the server, says how the integration
// reads payloads.
func (s *Store) EnsureDefault(ctx context.Context, sourceType string, now time.Time) error {
	err := s.inTx(ctx, func(q *gen.Queries) error {
		err := q.EnsureOrganization(ctx, gen.EnsureOrganizationParams{
			OrganizationID: Default.OrganizationID, Name: "Default", CreatedAt: now,
		})
		if err != nil {
			return err
		}
		return q.EnsureIntegration(ctx, gen.EnsureIntegrationParams{
			OrganizationID: Default.OrganizationID, ID: Default.ID, Name: "Default", SourceType: sourceType, CreatedAt: now,
		})
	})
	if err != nil {
		return fmt.Errorf("create the default integration: %w", err)
	}
	return nil
}

// orNull returns nil for an empty text, which the database stores as NULL.
func orNull(text string) *string {
	if text == "" {
		return nil
	}
	return &text
}

// orEmpty is the reverse of orNull.
func orEmpty(text *string) string {
	if text == nil {
		return ""
	}
	return *text
}

// LockConfiguration waits until no other transaction holds this lock, and
// keeps it until the end of its own. It lets no two configurations of an
// organization be applied at the same time. Other requests do not wait.
func (s *Store) LockConfiguration(ctx context.Context, organizationID string) error {
	if err := s.queries.LockConfiguration(ctx, organizationID); err != nil {
		return translate(err)
	}
	return nil
}

// newID returns a random UUID (version 4).
func newID() string {
	var b [16]byte
	_, _ = rand.Read(b[:]) // never fails: it ends the process instead
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:])
}
