// SPDX-License-Identifier: Apache-2.0

package dbtest

import (
	"crypto/rand"
	"fmt"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/sonphfs/excubitorhq/internal/platform/token"
)

const madeUp = "a-secret-of-this-test"

func init() { Secrets = append(Secrets, madeUp) }

func TestFindSecret(t *testing.T) {
	for text, want := range map[string]bool{
		"session " + token.New(""):                          true,
		"POST /v1/ingest/generic/" + token.New("exc_int_"):  true,
		"password " + rand.Text() + ".":                     true,
		"token=" + madeUp + "&x=1":                          true,
		"exc_int_ABCD...":                                   false,
		strings.Repeat("A", 100):                            false,
		"00000000-0000-4000-8000-000000000001":              false,
		"5A5A2B2B " + rand.Text()[:20]:                      false,
		strings.ToLower(rand.Text()) + " is no secret form": false,
	} {
		if got := FindSecret(text); (got != "") != want {
			t.Errorf("%q: found %q", text, got)
		}
	}
}

// AC-A1-07: every test that uses a database searches it for tokens. Without
// this, a check that finds nothing would prove nothing.
func TestEveryPlaceOfASecretIsSearched(t *testing.T) {
	t.Parallel()
	conn, err := pgx.Connect(t.Context(), New(t))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close(t.Context()) }()
	if found, err := findStored(t.Context(), conn); err != nil || len(found) != 0 {
		t.Fatalf("a new database: %q, %v", found, err)
	}
	for _, secret := range []string{madeUp, token.New(token.API)} {
		for kind, value := range map[string]string{
			"text": "$1::text", "jsonb": "jsonb_build_object('a', jsonb_build_array($1::text))", "bytea": "convert_to('{\"a\":\"' || $1::text || '\"}', 'UTF8')", "text[]": "ARRAY['x', $1::text]",
		} {
			if _, err := conn.Exec(t.Context(), fmt.Sprintf("CREATE TABLE planted AS SELECT %s AS value", value), pgx.QueryExecModeSimpleProtocol, secret); err != nil {
				t.Fatal(err)
			}
			found, err := findStored(t.Context(), conn)
			if err != nil || len(found) != 1 || !strings.Contains(found[0], "public.planted") || !strings.Contains(found[0], secret) {
				t.Errorf("%s: %q, %v", kind, found, err)
			}
			if _, err := conn.Exec(t.Context(), "DROP TABLE planted"); err != nil {
				t.Fatal(err)
			}
		}
	}
}
