// SPDX-License-Identifier: Apache-2.0

package db_test

import (
	"context"
	"log/slog"
	"testing"
	"time"

	"github.com/sonphfs/excubitorhq/internal/clock"
	"github.com/sonphfs/excubitorhq/internal/platform/db"
	"github.com/sonphfs/excubitorhq/internal/platform/db/dbtest"
)

func TestHintsComeBackAfterALostConnection(t *testing.T) {
	t.Parallel()
	url := dbtest.Empty(t)
	admin, pool := dbtest.Open(t, url), dbtest.Open(t, url)
	fake := clock.NewFake(time.Date(2027, 1, 4, 9, 0, 0, 0, time.UTC))
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	hints := db.Hints(ctx, pool, fake, slog.New(slog.DiscardHandler), "a channel")
	wait := func(why string) {
		t.Helper()
		limit, cancel := context.WithTimeout(ctx, 20*time.Second)
		defer cancel()
		select {
		case <-hints:
		case <-limit.Done():
			t.Fatal("no hint " + why)
		}
	}
	notify := func() {
		t.Helper()
		if _, err := admin.Exec(ctx, "SELECT pg_notify('another channel', ''), pg_notify('a channel', '')"); err != nil {
			t.Fatal(err)
		}
	}

	wait("after the start")
	notify()
	wait("after NOTIFY")

	if _, err := admin.Exec(ctx, "SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE query LIKE 'LISTEN%' AND datname = current_database()"); err != nil {
		t.Fatal(err)
	}
	fake.BlockUntil(1) // it waits before it connects again
	notify()           // nobody hears this one
	fake.Advance(5 * time.Second)
	wait("after the new connection")
	notify()
	wait("after NOTIFY on the new connection")
}
