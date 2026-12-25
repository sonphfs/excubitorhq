// SPDX-License-Identifier: Apache-2.0

package store_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/sonphfs/excubitorhq/internal/platform/token"
	"github.com/sonphfs/excubitorhq/internal/store"
)

func TestTheTokenOfTheEnvironment(t *testing.T) {
	t.Parallel()
	s, pool := setup(t)
	check := func(raw string, want error) {
		t.Helper()
		got, err := s.IntegrationOfToken(t.Context(), raw, start)
		if !errors.Is(err, want) || err == nil && got != store.Default {
			t.Errorf("got %v, %v; want the error %v", got, err, want)
		}
	}
	old, current := token.New(token.Integration), token.New(token.Integration)
	check(old, store.ErrNotFound)
	for range 2 { // every start of a server sets it
		if err := s.SetDefaultToken(t.Context(), old, start); err != nil {
			t.Fatal(err)
		}
		check(old, nil)
	}
	if err := s.SetDefaultToken(t.Context(), current, start); err != nil {
		t.Fatal(err)
	}
	check(current, nil)
	check(old, store.ErrNotFound)
	check(strings.ToLower(current), store.ErrNotFound)

	// No column holds a token that works.
	var row string
	if err := pool.QueryRow(t.Context(), "SELECT t::text FROM integration_token t").Scan(&row); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(row, strings.TrimPrefix(current, token.Integration)) {
		t.Errorf("the database holds the token: %s", row)
	}

	if _, err := pool.Exec(t.Context(), "UPDATE integration_token SET expires_at = $1", start.Add(time.Microsecond)); err != nil {
		t.Fatal(err)
	}
	check(current, nil)
	if _, err := pool.Exec(t.Context(), "UPDATE integration_token SET expires_at = $1", start); err != nil {
		t.Fatal(err)
	}
	check(current, store.ErrNotFound)
	if _, err := pool.Exec(t.Context(), "UPDATE integration_token SET expires_at = NULL"); err != nil {
		t.Fatal(err)
	}
	check(current, nil)
	if _, err := pool.Exec(t.Context(), "UPDATE integration SET disabled_at = $1", start); err != nil {
		t.Fatal(err)
	}
	check(current, store.ErrNotFound)
}
