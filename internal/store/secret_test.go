// SPDX-License-Identifier: Apache-2.0

package store_test

import (
	"errors"
	"fmt"
	"testing"

	"github.com/sonphfs/excubitorhq/internal/platform/db/dbtest"
	"github.com/sonphfs/excubitorhq/internal/platform/secret"
	"github.com/sonphfs/excubitorhq/internal/store"
)

// What the tests below encrypt.
func init() { dbtest.Secrets = append(dbtest.Secrets, "token 0", "value of ") }

func masterKeys(t *testing.T, current, others string) secret.Keys {
	t.Helper()
	keys, err := secret.ParseKeys(current, others)
	if err != nil {
		t.Fatal(err)
	}
	return keys
}

// AC-N16-03.
func TestRotateSecrets(t *testing.T) {
	t.Parallel()
	ctx, org := t.Context(), store.Default.OrganizationID
	pool := dbtest.Pool(t)
	s := store.New(pool)
	first, second := secret.NewKey(), secret.NewKey()
	old, both, alone := masterKeys(t, first, ""), masterKeys(t, second, first), masterKeys(t, second, "")

	if err := s.CheckKeys(ctx, old, org, start); err != nil {
		t.Fatal(err)
	}
	const count = 25
	for i := range count {
		if err := s.SetSecret(ctx, old, org, fmt.Sprintf("bot %d", i), fmt.Appendf(nil, "token %d", i), start); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.RotateSecrets(ctx, alone, org, start); !errors.Is(err, store.ErrMasterKey) {
		t.Errorf("without the old key: %v", err)
	}
	if err := s.CheckKeys(ctx, alone, org, start); !errors.Is(err, store.ErrMasterKey) {
		t.Errorf("CheckKeys before the rotation: %v", err)
	}
	// One is written by a server that has the new key already.
	if err := s.SetSecret(ctx, both, org, "bot 0", []byte("token 0"), start); err != nil {
		t.Fatal(err)
	}
	for i, want := range []int{count, 0} { // with the check of the key, without bot 0
		if moved, err := s.RotateSecrets(ctx, both, org, start); err != nil || moved != want {
			t.Errorf("run %d moved %d secrets, %v; want %d", i+1, moved, err, want)
		}
	}

	var left int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM secret WHERE key_id <> $1", alone.ID()).Scan(&left); err != nil || left != 0 {
		t.Errorf("%d rows refer to the old key, %v", left, err)
	}
	for i := range count {
		value, err := s.Secret(ctx, alone, org, fmt.Sprintf("bot %d", i))
		if err != nil || string(value) != fmt.Sprintf("token %d", i) {
			t.Errorf("secret %d = %q, %v", i, value, err)
		}
	}
	if err := s.CheckKeys(ctx, alone, org, start); err != nil {
		t.Errorf("CheckKeys after the rotation: %v", err)
	}
}

func TestASecretIsBoundToItsRow(t *testing.T) {
	t.Parallel()
	ctx, org := t.Context(), store.Default.OrganizationID
	pool := dbtest.Pool(t)
	s, keys := store.New(pool), masterKeys(t, secret.NewKey(), "")
	if err := s.CheckKeys(ctx, keys, org, start); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"a", "b"} {
		if err := s.SetSecret(ctx, keys, org, name, []byte("value of "+name), start); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.Secret(ctx, keys, org, "c"); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("a secret that does not exist: %v", err)
	}
	if _, err := pool.Exec(ctx, "UPDATE secret AS b SET data_key = a.data_key, ciphertext = a.ciphertext FROM secret AS a WHERE a.name = 'a' AND b.name = 'b'"); err != nil {
		t.Fatal(err)
	}
	if value, err := s.Secret(ctx, keys, org, "b"); err == nil {
		t.Errorf("a copied row was read as %q", value)
	}
}
