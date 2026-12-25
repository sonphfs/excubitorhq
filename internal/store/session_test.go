// SPDX-License-Identifier: Apache-2.0

package store_test

import (
	"errors"
	"testing"
	"time"

	"github.com/sonphfs/excubitorhq/internal/platform/db/dbtest"
	"github.com/sonphfs/excubitorhq/internal/store"
)

func TestSessions(t *testing.T) {
	t.Parallel()
	pool := dbtest.Pool(t)
	s, ctx := store.New(pool), t.Context()
	const one, two = "$argon2id$one", "$argon2id$two"
	begin := time.Date(2027, 1, 4, 9, 0, 0, 0, time.UTC)
	ann, err := s.CreateAdmin(ctx, org, store.User{Email: "ann@example.com", Name: "Ann", TimeZone: "UTC"}, one, begin)
	if err != nil {
		t.Fatal(err)
	}
	start := func(hash string, at time.Time) string {
		t.Helper()
		raw, err := s.CreateSession(ctx, org, ann.ID, hash, at, at.Add(time.Hour))
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	works := func(raw string, at time.Time) bool {
		t.Helper()
		who, err := s.UserOfSession(ctx, raw, at)
		if err != nil && !errors.Is(err, store.ErrNotFound) {
			t.Fatal(err)
		}
		if err == nil && who != (store.Identity{OrganizationID: org, UserID: ann.ID, Role: "admin"}) {
			t.Errorf("identity %+v", who)
		}
		return err == nil
	}

	a, b := start(one, begin), start(one, begin)
	if a == b || !works(a, begin.Add(time.Hour-1)) || works(a, begin.Add(time.Hour)) || works("", begin) || works("x", begin) {
		t.Error("a session must work for an hour, and nothing else must")
	}
	var raw int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM user_session WHERE user_session::text LIKE '%' || $1 || '%' OR session_hash = $1::text::bytea", a).Scan(&raw); err != nil || raw != 0 {
		t.Errorf("%d rows hold the value of the cookie, %v", raw, err)
	}
	if err := s.EndSession(ctx, org, a); err != nil || works(a, begin) || !works(b, begin) {
		t.Errorf("the end of one session: %v", err)
	}

	// A sign-in that was checked against the password before this one.
	if err := s.SetPassword(ctx, org, ann.ID, two, begin); err != nil || works(b, begin) {
		t.Errorf("a new password must end the sessions: %v", err)
	}
	if _, err := s.CreateSession(ctx, org, ann.ID, one, begin, begin.Add(time.Hour)); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("a session for the old password: %v", err)
	}

	c := start(two, begin)
	start(two, begin.Add(2*time.Hour)) // removes the expired one
	var left int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM user_session").Scan(&left); err != nil || left != 1 || works(c, begin) {
		t.Errorf("%d sessions left, %v", left, err)
	}
	if err := s.DeleteUser(ctx, org, ann.ID); err != nil {
		t.Errorf("delete a user with a session: %v", err)
	}
}
