// SPDX-License-Identifier: Apache-2.0

package main

import (
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/sonphfs/excubitorhq/internal/app/config"
	"github.com/sonphfs/excubitorhq/internal/auth"
	"github.com/sonphfs/excubitorhq/internal/platform/db/dbtest"
	"github.com/sonphfs/excubitorhq/internal/store"
)

func TestTheFirstAdmin(t *testing.T) {
	t.Parallel()
	url := dbtest.New(t)
	s := store.New(dbtest.Open(t, url))
	admin := func(want int, args ...string) (stdout, stderr string) {
		t.Helper()
		var out, problems strings.Builder
		getenv := func(name string) string { return map[string]string{config.DatabaseURL: url}[name] }
		if code := run(t.Context(), append([]string{"admin"}, args...), getenv, &out, &problems); code != want {
			t.Fatalf("%q: exit code %d, want %d: %s", args, code, want, problems.String())
		}
		return out.String(), problems.String()
	}
	stored := func() (id, hash string) {
		t.Helper()
		id, hash, err := s.Password(t.Context(), store.Default.OrganizationID, "ann@example.com")
		if err != nil {
			t.Fatal(err)
		}
		return id, hash
	}
	fits := func(output, hash string) bool {
		t.Helper()
		found := regexp.MustCompile(`^Password of ann@example\.com: (\S{26})\nIt is not shown again\.\n$`).FindStringSubmatch(output)
		if found == nil {
			t.Fatalf("output %q", output)
		}
		ok, err := auth.CheckPassword(t.Context(), found[1], hash)
		if err != nil {
			t.Fatal(err)
		}
		return ok
	}

	if id, hash := stored(); id != "" || hash != "" {
		t.Fatal("a new installation has an account")
	}
	first, _ := admin(exitOK, "create", "-email", "Ann@Example.com", "-name", "Ann")
	id, hash := stored()
	if !fits(first, hash) {
		t.Error("the printed password does not work")
	}
	if user, err := s.User(t.Context(), store.Default.OrganizationID, id); err != nil || user.Role != "admin" || user.TimeZone != "UTC" {
		t.Errorf("%+v, %v", user, err)
	}
	if _, problem := admin(exitFailure, "create", "-email", "ann@example.com", "-name", "Eve"); !strings.Contains(problem, "exists already") {
		t.Error(problem)
	}
	if _, again := stored(); again != hash {
		t.Error("a second create has changed the password")
	}

	now := time.Date(2027, 1, 4, 9, 0, 0, 0, time.UTC)
	session, err := s.CreateSession(t.Context(), store.Default.OrganizationID, id, hash, now, now.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	second, _ := admin(exitOK, "reset-password", "-email", "ann@example.com")
	if _, hash := stored(); !fits(second, hash) || fits(first, hash) {
		t.Error("the new password must work, and the old one must not")
	}
	if _, err := s.UserOfSession(t.Context(), session, now); err == nil {
		t.Error("a session has survived the new password")
	}
	if _, problem := admin(exitFailure, "reset-password", "-email", "eve@example.com"); !strings.Contains(problem, "does not exist") {
		t.Error(problem)
	}

	for _, args := range [][]string{
		{},
		{"delete"},
		{"create"},
		{"create", "-email", "ann"},
		{"create", "-email", "a@example.com"},
		{"reset-password"},
		{"create", "-email", "a@example.com", "-name", "A", "-time-zone", "Mars"},
		{"create", "-email", "a@example.com", "-name", "A", "x"},
	} {
		if out, _ := admin(exitUsage, args...); out != "" {
			t.Errorf("%q printed %q", args, out)
		}
	}
}
