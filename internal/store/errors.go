// SPDX-License-Identifier: Apache-2.0

package store

import (
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

var (
	// ErrNotFound means that the organization has no such row, or that a row
	// the new one belongs to does not exist.
	ErrNotFound = errors.New("not found")
	// ErrTaken means that another row has the name, the email address or
	// whatever else must be unique.
	ErrTaken = errors.New("the value is taken")
)

// translate turns the errors that a caller can act on into those of this
// package.
func translate(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if e, ok := errors.AsType[*pgconn.PgError](err); ok {
		switch e.Code {
		case "23505": // unique_violation
			return ErrTaken
		case "23503": // foreign_key_violation
			return ErrNotFound
		}
	}
	return fmt.Errorf("query: %w", err)
}

// all converts the rows of a list.
func all[Row, T any](rows []Row, err error, convert func(Row, error) (T, error)) ([]T, error) {
	if err != nil {
		return nil, translate(err)
	}
	items := make([]T, len(rows))
	for i, row := range rows {
		items[i], _ = convert(row, nil)
	}
	return items, nil
}

// deleted returns the error of a query that removes one row.
func deleted(rows int64, err error) error {
	if err != nil {
		return translate(err)
	}
	if rows == 0 {
		return ErrNotFound
	}
	return nil
}
