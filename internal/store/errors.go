// SPDX-License-Identifier: Apache-2.0

package store

import (
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

var (
	// ErrNotFound means that the organization has no such row.
	ErrNotFound = errors.New("not found")
	// ErrNoReference means that a row which the new one names does not exist
	// in the organization.
	ErrNoReference = errors.New("a row that this one refers to does not exist")
	// ErrNoUser is an ErrNoReference whose missing row is a user.
	ErrNoUser = fmt.Errorf("%w: user", ErrNoReference)
	// ErrNoPolicy is an ErrNoReference whose missing row is an escalation
	// policy.
	ErrNoPolicy = fmt.Errorf("%w: escalation policy", ErrNoReference)
	// ErrInUse means that another row still refers to the one to delete.
	ErrInUse = errors.New("the row is in use")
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
			if strings.HasSuffix(e.ConstraintName, "_user_id_fkey") {
				return ErrNoUser
			}
			if strings.HasSuffix(e.ConstraintName, "_escalation_policy_id_fkey") {
				return ErrNoPolicy
			}
			return ErrNoReference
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
		var err error
		if items[i], err = convert(row, nil); err != nil {
			return nil, err
		}
	}
	return items, nil
}

// deleted returns the error of a query that removes one row.
func deleted(rows int64, err error) error {
	if err != nil {
		if err = translate(err); errors.Is(err, ErrNoReference) {
			return ErrInUse
		}
		return err
	}
	if rows == 0 {
		return ErrNotFound
	}
	return nil
}
