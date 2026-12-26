// SPDX-License-Identifier: Apache-2.0

package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/sonphfs/excubitorhq/internal/platform/secret"
	"github.com/sonphfs/excubitorhq/internal/store/gen"
)

// keyCheck is the name of a secret without a use of its own. It exists so
// that a wrong master key is noticed at start, and not when the server needs
// a secret to page somebody.
const keyCheck = "key_check"

// ErrMasterKey means that the process does not have a master key that the
// database needs. No retry helps.
var ErrMasterKey = errors.New("the database needs another master key")

// SetSecret encrypts a value and stores it under a name, in place of the one
// before.
func (s *Store) SetSecret(ctx context.Context, keys secret.Keys, organizationID, name string, value []byte, now time.Time) error {
	sealed := keys.Seal(secret.Place{OrganizationID: organizationID, Name: name}, value)
	err := s.queries.SetSecret(ctx, gen.SetSecretParams{
		OrganizationID: organizationID, Name: name, KeyID: sealed.KeyID, DataKey: sealed.DataKey, Ciphertext: sealed.Ciphertext, CreatedAt: now,
	})
	if err != nil {
		return translate(err)
	}
	return nil
}

// Secret returns the value stored under a name, or ErrNotFound.
func (s *Store) Secret(ctx context.Context, keys secret.Keys, organizationID, name string) ([]byte, error) {
	row, err := s.queries.GetSecret(ctx, gen.GetSecretParams{OrganizationID: organizationID, Name: name})
	if err != nil {
		return nil, translate(err)
	}
	return keys.Open(secret.Place{OrganizationID: organizationID, Name: name}, secret.Sealed{KeyID: row.KeyID, DataKey: row.DataKey, Ciphertext: row.Ciphertext})
}

// CheckKeys returns ErrMasterKey if keys cannot read every secret of the
// organization. The first call binds a new database to the current key.
func (s *Store) CheckKeys(ctx context.Context, keys secret.Keys, organizationID string, now time.Time) error {
	sealed := keys.Seal(secret.Place{OrganizationID: organizationID, Name: keyCheck}, []byte(keyCheck))
	err := s.inTx(ctx, func(q *gen.Queries) error {
		if err := q.EnsureOrganization(ctx, gen.EnsureOrganizationParams{OrganizationID: organizationID, Name: "Default", CreatedAt: now}); err != nil {
			return err
		}
		return q.AddSecret(ctx, gen.AddSecretParams{
			OrganizationID: organizationID, Name: keyCheck, KeyID: sealed.KeyID, DataKey: sealed.DataKey, Ciphertext: sealed.Ciphertext, CreatedAt: now,
		})
	})
	if err != nil {
		return fmt.Errorf("check the master key: %w", err)
	}
	ids, err := s.queries.ListSecretKeys(ctx, organizationID)
	if err != nil {
		return fmt.Errorf("check the master key: %w", err)
	}
	for _, id := range ids {
		if !keys.Has(id) {
			return fmt.Errorf("%w: the one with the ID %s", ErrMasterKey, id)
		}
	}
	if _, err := s.Secret(ctx, keys, organizationID, keyCheck); err != nil {
		return fmt.Errorf("check the master key: %w", err)
	}
	return nil
}

// RotateSecrets encrypts the data key of every secret of the organization
// under the current master key, all or none, and returns how many were under
// another one.
func (s *Store) RotateSecrets(ctx context.Context, keys secret.Keys, organizationID string, now time.Time) (count int, err error) {
	err = s.InTx(ctx, func(tx *Store) error {
		q := tx.queries
		rows, err := q.LockSecretsOfOtherKeys(ctx, gen.LockSecretsOfOtherKeysParams{OrganizationID: organizationID, KeyID: keys.ID()})
		if err != nil {
			return err
		}
		for _, row := range rows {
			sealed, err := keys.Rewrap(secret.Place{OrganizationID: organizationID, Name: row.Name}, secret.Sealed{KeyID: row.KeyID, DataKey: row.DataKey})
			if errors.Is(err, secret.ErrUnknownKey) {
				return fmt.Errorf("%w: the one with the ID %s", ErrMasterKey, row.KeyID)
			}
			if err != nil {
				return err
			}
			if err := q.SetSecretKey(ctx, gen.SetSecretKeyParams{OrganizationID: organizationID, Name: row.Name, KeyID: sealed.KeyID, DataKey: sealed.DataKey}); err != nil {
				return err
			}
		}
		if count = len(rows); count == 0 {
			return nil
		}
		return tx.auditCommand(ctx, organizationID, "keys rotate", "secrets", now)
	})
	if err != nil {
		return 0, fmt.Errorf("rotate the secrets: %w", err)
	}
	return count, nil
}
