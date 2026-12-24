// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/sonphfs/excubitorhq/internal/app/config"
	"github.com/sonphfs/excubitorhq/internal/platform/db/dbtest"
)

func TestMigratePreparesAnEmptyDatabase(t *testing.T) {
	url := dbtest.Empty(t)
	getenv := func(name string) string {
		if name == config.DatabaseURL {
			return url
		}
		return ""
	}
	for i, wantApplied := range []bool{true, false} {
		var stdout, stderr bytes.Buffer
		if code := run(t.Context(), []string{"migrate"}, getenv, &stdout, &stderr); code != exitOK {
			t.Fatalf("exit code %d: %s", code, stderr.String())
		}
		if got := strings.Contains(stdout.String(), "Applied 00001_inbox.sql"); got != wantApplied {
			t.Errorf("run %d: applied = %v, want %v:\n%s", i+1, got, wantApplied, stdout.String())
		}
	}

	var partitions int
	if err := dbtest.Open(t, url).QueryRow(t.Context(),
		"SELECT count(*) FROM pg_inherits WHERE inhparent = 'alert_event'::regclass").Scan(&partitions); err != nil {
		t.Fatal(err)
	}
	if partitions != 8 {
		t.Errorf("%d partitions, want today and 7 days", partitions)
	}
}
