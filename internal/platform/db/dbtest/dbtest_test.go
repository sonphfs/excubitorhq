// SPDX-License-Identifier: Apache-2.0

package dbtest

import (
	"fmt"
	"testing"
)

// The acceptance test of EXC-117: many tests, each with its own database.
func TestHundredDatabasesInParallel(t *testing.T) {
	template(t)
	for i := range 100 {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			t.Parallel()
			pool := Pool(t)
			if _, err := pool.Exec(t.Context(),
				`INSERT INTO organization (id, name, created_at, updated_at)
				 VALUES (gen_random_uuid(), 'only mine', $1::timestamptz, $1)`, "2027-01-04T09:00:00Z"); err != nil {
				t.Fatal(err)
			}
			var count int
			if err := pool.QueryRow(t.Context(), "SELECT count(*) FROM organization").Scan(&count); err != nil {
				t.Fatal(err)
			}
			if count != 1 {
				t.Errorf("%d organizations, want 1: the databases are not separate", count)
			}
		})
	}
}
