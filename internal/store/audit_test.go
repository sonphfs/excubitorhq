// SPDX-License-Identifier: Apache-2.0

package store_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/sonphfs/excubitorhq/internal/platform/db/dbtest"
	"github.com/sonphfs/excubitorhq/internal/store"
)

// AC-N25-02. The tests connect as the owner of the table, as the server
// does, and as a superuser: nobody may do more.
func TestTheAuditLogCannotBeChanged(t *testing.T) {
	t.Parallel()
	ctx, org := t.Context(), store.Default.OrganizationID
	pool := dbtest.Pool(t)
	s := store.New(pool)
	ann, err := s.CreateAdmin(ctx, org, store.User{Email: "ann@example.com", Name: "Ann", TimeZone: "UTC"}, "$argon2id$one", start)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.ResetPassword(ctx, org, ann.ID, "$argon2id$two", start); err != nil {
		t.Fatal(err)
	}
	before := dbtest.Dump(t, pool)
	for _, sql := range []string{
		"UPDATE audit_log SET actor = actor", "UPDATE audit_log SET action = 'x' WHERE false", "DELETE FROM audit_log",
		"TRUNCATE audit_log", "TRUNCATE organization CASCADE",
	} {
		_, err := pool.Exec(ctx, sql)
		if refused, ok := errors.AsType[*pgconn.PgError](err); !ok || refused.Code != "42501" {
			t.Errorf("%s: %v, want insufficient_privilege", sql, err)
		}
	}
	if dbtest.Dump(t, pool) != before {
		t.Error("the database has changed")
	}

	// The records of the commands outlive the user.
	if err := s.DeleteUser(ctx, org, ann.ID); err != nil {
		t.Fatal(err)
	}
	rows, err := pool.Query(ctx, "SELECT concat_ws(' ', actor, action, resource) FROM audit_log")
	if err != nil {
		t.Fatal(err)
	}
	got, err := pgx.CollectRows(rows, pgx.RowTo[string])
	slices.Sort(got)
	if want := []string{"command admin create users/" + ann.ID, "command admin reset-password users/" + ann.ID}; err != nil || !slices.Equal(got, want) {
		t.Errorf("%q, %v; want %q", got, err, want)
	}
}

func TestATransactionInTheContext(t *testing.T) {
	t.Parallel()
	ctx, org := t.Context(), store.Default.OrganizationID
	s := store.New(dbtest.Pool(t))
	if err := s.EnsureDefault(ctx, "generic", start); err != nil {
		t.Fatal(err)
	}
	names := func(ctx context.Context) (names []string) {
		t.Helper()
		teams, err := s.Teams(ctx, org, "", 10)
		if err != nil {
			t.Fatal(err)
		}
		for _, team := range teams {
			names = append(names, team.Name)
		}
		return names
	}
	undo := errors.New("undo")
	for _, result := range []error{undo, nil} {
		err := s.Transaction(ctx, func(inside context.Context) error {
			team, err := s.CreateTeam(inside, org, "Core", start) // one statement
			if err != nil {
				return err
			}
			_, err = s.UpdateTeam(inside, org, team.ID, start, func(v *store.Team) { v.Name = "Payments" }) // a transaction of its own
			if err != nil {
				return err
			}
			if got := names(inside); !slices.Equal(got, []string{"Payments"}) {
				t.Errorf("inside: %q", got)
			}
			if got := names(ctx); len(got) > 0 {
				t.Errorf("another request sees %q before the end", got)
			}
			return result
		})
		if !errors.Is(err, result) {
			t.Errorf("%v, want %v", err, result)
		}
		if got := names(ctx); (len(got) == 1) != (result == nil) {
			t.Errorf("after the result %v: %q", result, got)
		}
	}
}
