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

func TestTheEngineGetsTheMappingAndStoresTheAlert(t *testing.T) {
	t.Parallel()
	s, pool := setup(t)
	const mapping = `Alert{title: payload.name}`
	if _, err := pool.Exec(t.Context(), "UPDATE integration SET mapping_expression = $1, source_type = 'grafana'", mapping); err != nil {
		t.Fatal(err)
	}
	insert(t, s, `{"name":"x"}`)
	insert(t, s, `{}`)
	var got []store.Event
	count, err := s.ProcessInbox(t.Context(), store.Default.OrganizationID, start, 10, func(e store.Event) store.Decision {
		got = append(got, e)
		if len(got) == 1 {
			return store.Decision{Voice: store.Voice{Channel: "telegram", Recipient: "42"}, Message: "x", Alert: &store.Alert{Title: "x", Severity: "info", Status: "firing", Fingerprint: "f"}}
		}
		return store.Decision{Voice: store.Voice{Channel: "telegram", Recipient: "42"}, Message: "?", MappingError: "no name"}
	})
	if err != nil || count != 2 || got[0].MappingExpression != mapping || got[0].SourceType != "grafana" {
		t.Fatalf("%d events, %v, %+v", count, err, got)
	}
	var rows string
	err = pool.QueryRow(t.Context(), `SELECT string_agg(concat_ws(' ', outcome, normalized->>'title', mapping_error, convert_from(raw_payload, 'UTF8')), '; ' ORDER BY id) FROM alert_event`).Scan(&rows)
	if want := `applied x {"name":"x"}; unmappable no name {}`; err != nil || rows != want {
		t.Errorf("got %q, %v; want %q", rows, err, want)
	}
}

func TestTheSourceTypeOfTheDefaultIntegrationIsASetting(t *testing.T) {
	t.Parallel()
	s, _ := setup(t)
	for i, sourceType := range []string{"generic", "grafana", "grafana"} {
		if err := s.EnsureDefault(t.Context(), sourceType, start.Add(time.Duration(i)*time.Hour)); err != nil {
			t.Fatal(err)
		}
	}
	v, err := s.Source(t.Context(), store.Default.OrganizationID, store.Default.ID)
	if err != nil || v.SourceType != "grafana" || !v.UpdatedAt.Equal(start.Add(time.Hour)) {
		t.Errorf("got %+v, %v", v, err)
	}
}
