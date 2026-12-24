// SPDX-License-Identifier: Apache-2.0

package store

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/sonphfs/excubitorhq/internal/store/gen"
)

const (
	// idempotencyKeyLifetime is how long a repeat finds the first answer.
	idempotencyKeyLifetime = 24 * time.Hour
	// expiredKeysPerRequest is how many old keys a request with a key
	// removes. It is more than the one it adds, so the table does not grow.
	expiredKeysPerRequest = 10
)

var (
	// ErrKeyInUse means that the first request with the key still runs.
	ErrKeyInUse = errors.New("a request with this idempotency key is still running")
	// ErrKeyReused means that the key belongs to a different request.
	ErrKeyReused = errors.New("the idempotency key was used for a different request")
)

// IdempotentRequest identifies a request that carries an Idempotency-Key.
type IdempotentRequest struct {
	OrganizationID string
	UserID         string
	Key            string
	Hash           [sha256.Size]byte // of everything that makes the request what it is
}

// Once runs do and keeps the answer, unless the same request has succeeded
// before: then it returns the answer of that time, as JSON with the same
// values. Do must work through tx. Its changes and the answer are committed
// together, so a crash leaves either both or nothing. An error of do is
// returned as it is and nothing is kept: a repeat runs again.
func (s *Store) Once(ctx context.Context, r IdempotentRequest, now time.Time, do func(tx *Store) ([]byte, error)) ([]byte, error) {
	var answer []byte
	var failed error
	err := s.within(ctx, func(tx *Store) error {
		free, err := tx.queries.TryLockIdempotencyKey(ctx, gen.TryLockIdempotencyKeyParams{
			OrganizationID: r.OrganizationID, UserID: r.UserID, Key: r.Key,
		})
		if err != nil {
			return err
		}
		if !free {
			failed = ErrKeyInUse
			return failed
		}
		first, err := tx.queries.GetIdempotencyKey(ctx, gen.GetIdempotencyKeyParams{
			OrganizationID: r.OrganizationID, UserID: r.UserID, Key: r.Key, Present: now,
		})
		if err == nil {
			if !bytes.Equal(first.RequestHash, r.Hash[:]) {
				failed = ErrKeyReused
				return failed
			}
			answer = first.ResponseBody
			return nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}

		if answer, failed = do(tx); failed != nil {
			return failed
		}
		err = tx.queries.DeleteExpiredIdempotencyKeys(ctx, gen.DeleteExpiredIdempotencyKeysParams{
			OrganizationID: r.OrganizationID, Present: now, MaxRows: expiredKeysPerRequest,
		})
		if err != nil {
			return err
		}
		return tx.queries.SaveIdempotencyKey(ctx, gen.SaveIdempotencyKeyParams{
			OrganizationID: r.OrganizationID, UserID: r.UserID, Key: r.Key, RequestHash: r.Hash[:],
			ResponseBody: answer, CreatedAt: now, ExpiresAt: now.Add(idempotencyKeyLifetime),
		})
	})
	if failed != nil {
		return nil, failed
	}
	if err != nil {
		return nil, fmt.Errorf("idempotency key: %w", err)
	}
	return answer, nil
}
