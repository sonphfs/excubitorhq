// SPDX-License-Identifier: Apache-2.0

package db_test

import (
	"testing"

	"github.com/sonphfs/excubitorhq/internal/platform/db"
	"github.com/sonphfs/excubitorhq/internal/platform/db/dbtest"
)

// Row 8 of the table in ADR-0033.
func TestADatabaseThatTakesNoWritesCannotBeUsed(t *testing.T) {
	t.Parallel()
	url := dbtest.Empty(t)
	health := &db.Health{URL: url, Options: options}
	for range 2 { // it leaves no table behind
		if err := health.Check(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := dbtest.Open(t, url).Exec(t.Context(), "DO $$ BEGIN EXECUTE format('ALTER DATABASE %I SET default_transaction_read_only = on', current_database()); END $$"); err != nil {
		t.Fatal(err)
	}
	health.Close() // a new connection has the new setting
	defer health.Close()
	if err := health.Check(t.Context()); err == nil {
		t.Error("no error from a database that only reads")
	}
}
