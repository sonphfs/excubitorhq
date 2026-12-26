// SPDX-License-Identifier: Apache-2.0

package store

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// onPool runs each statement in the transaction that Transaction has put into
// the context, or on any connection of the pool if there is none.
type onPool struct{ pool *pgxpool.Pool }

// executor is what a pool and a transaction have in common.
type executor interface {
	Begin(ctx context.Context) (pgx.Tx, error)
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// at uses itself as the key, so that a transaction counts for its pool only.
func (p onPool) at(ctx context.Context) executor {
	if tx, ok := ctx.Value(p).(pgx.Tx); ok {
		return tx
	}
	return p.pool
}

func (p onPool) Begin(ctx context.Context) (pgx.Tx, error) { return p.at(ctx).Begin(ctx) }

func (p onPool) Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	return p.at(ctx).Exec(ctx, sql, args...)
}

func (p onPool) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	return p.at(ctx).Query(ctx, sql, args...)
}

func (p onPool) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	return p.at(ctx).QueryRow(ctx, sql, args...)
}

// Transaction runs do in one transaction. Everything that do calls on this
// store with the context it receives belongs to it, so do can be code that
// knows nothing about the transaction. It commits when do returns nil. As
// with InTx, do must return after an error of the store, and it must not
// share the context with another goroutine.
func (s *Store) Transaction(ctx context.Context, do func(ctx context.Context) error) error {
	db, ok := s.db.(onPool)
	if !ok {
		panic("store: Transaction inside of InTx")
	}
	return pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error { return do(context.WithValue(ctx, db, tx)) })
}
