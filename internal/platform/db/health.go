// SPDX-License-Identifier: Apache-2.0

package db

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// useSQL needs a database that takes writes, and a new page on the
// disk of the database. An update of a row that exists would not notice a full
// disk, because it finds room in an old page. The column has a fixed length,
// so there is no second table for long values.
const useSQL = `
CREATE TEMPORARY TABLE excubitor_check (checked bigint) ON COMMIT DROP;
INSERT INTO excubitor_check VALUES (1);`

// Health checks a database over a connection of its own, so that a role that
// uses up its pool does not look like an outage.
type Health struct {
	URL     string
	Options Options

	pool *pgxpool.Pool // nil until the database has answered
}

// Check returns an error if the database cannot be used, for writes too. It
// leaves nothing behind. Do not call it twice at the same time.
func (h *Health) Check(ctx context.Context) (err error) {
	if h.pool == nil {
		if h.pool, err = Open(ctx, h.URL, h.Options); err != nil {
			return err
		}
	}
	// Without parameters, both statements are one transaction.
	if _, err := h.pool.Exec(ctx, useSQL, pgx.QueryExecModeSimpleProtocol); err != nil {
		return fmt.Errorf("write to the database: %w", err)
	}
	return nil
}

// Close ends the connection.
func (h *Health) Close() {
	if h.pool != nil {
		h.pool.Close()
		h.pool = nil
	}
}
