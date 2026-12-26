// SPDX-License-Identifier: Apache-2.0

package dbtest

import (
	"bytes"
	"context"
	"encoding/hex"
	"fmt"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

// Secrets lists values that the tests of a package use as secrets and that
// nothing may store or log. Set it before any test runs. Values that the
// server makes up do not belong here: FindSecret knows them by their form.
var Secrets []string

// generated finds what rand.Text makes: tokens, sessions, passwords and link
// codes. The hashes and identifiers of the database look different.
var generated = regexp.MustCompile(`[A-Z2-7]{26,}`)

// binary finds a bytea in the text that COPY writes.
var binary = regexp.MustCompile(`\\\\x((?:[0-9a-f]{2})+)`)

// FindSecret returns a secret in a text with a little of what is around it,
// or "" if there is none.
func FindSecret(text string) string {
	around := func(start, end int) string { return text[max(0, start-30):min(len(text), end+30)] }
	for _, secret := range Secrets {
		if at := strings.Index(text, secret); at >= 0 {
			return around(at, at+len(secret))
		}
	}
	for _, at := range generated.FindAllStringIndex(text, -1) {
		different := map[rune]bool{}
		for _, r := range text[at[0]:at[1]] {
			different[r] = true
		}
		if len(different) >= 8 { // and not AAAA..., which tests write
			return around(at[0], at[1])
		}
	}
	return ""
}

// findStored reads every table of a database, as a dump does, and returns
// the tables that hold a secret.
func findStored(ctx context.Context, conn *pgx.Conn) (found []string, err error) {
	rows, err := conn.Query(ctx, `SELECT format('%I.%I', n.nspname, c.relname) FROM pg_class AS c JOIN pg_namespace AS n ON n.oid = c.relnamespace
		WHERE c.relkind IN ('r', 'm') AND n.nspname NOT IN ('pg_catalog', 'information_schema') ORDER BY 1`)
	if err != nil {
		return nil, err
	}
	tables, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, err
	}
	for _, table := range tables {
		var content bytes.Buffer
		if _, err := conn.PgConn().CopyTo(ctx, &content, "COPY "+table+" TO STDOUT"); err != nil {
			return nil, fmt.Errorf("read %s: %w", table, err)
		}
		text := binary.ReplaceAllStringFunc(content.String(), func(value string) string {
			raw, _ := hex.DecodeString(value[len(`\\x`):]) // the pattern allows nothing else
			return string(raw)
		})
		if secret := FindSecret(text); secret != "" {
			found = append(found, fmt.Sprintf("%s holds a secret: %q", table, secret))
		}
	}
	return found, nil
}

// checkStored fails the test if its database holds a secret (AC-N16-04).
// It runs for every database before it is dropped, so the whole suite is searched.
func checkStored(t testing.TB, databaseURL string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	conn, err := pgx.Connect(ctx, databaseURL)
	if err != nil {
		t.Errorf("look for secrets: %v", err)
		return
	}
	defer func() { _ = conn.Close(ctx) }()
	found, err := findStored(ctx, conn)
	if err != nil {
		t.Errorf("look for secrets: %v", err)
	}
	for _, problem := range found {
		t.Error(problem)
	}
}
