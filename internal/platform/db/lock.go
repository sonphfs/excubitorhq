// SPDX-License-Identifier: Apache-2.0

package db

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Alone runs do in a transaction if no other replica is running something
// under the same name, and returns whether it did. It is for periodic work
// that every replica starts and one has to do (ADR-0005). It does not wait.
// The lock ends with the transaction, also when the replica dies, and works
// through PgBouncer in transaction mode.
func Alone(ctx context.Context, pool *pgxpool.Pool, name string, do func(tx pgx.Tx) error) (alone bool, err error) {
	err = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, "SELECT pg_try_advisory_xact_lock(hashtext($1))", name).Scan(&alone); err != nil || !alone {
			return err
		}
		return do(tx)
	})
	return alone, err
}
