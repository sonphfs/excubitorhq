// SPDX-License-Identifier: Apache-2.0

package db_test

import (
	"context"
	"errors"
	"io/fs"
	"strings"
	"sync/atomic"
	"testing"
	"testing/fstest"

	"github.com/sonphfs/excubitorhq/internal/platform/db"
	"github.com/sonphfs/excubitorhq/internal/platform/db/dbtest"
	"github.com/sonphfs/excubitorhq/internal/platform/queue"
	"github.com/sonphfs/excubitorhq/migrations"
)

// with returns the migrations and more files.
func with(t *testing.T, more map[string]string) fs.FS {
	t.Helper()
	files := fstest.MapFS{}
	names, err := fs.Glob(migrations.FS, "*.sql")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range names {
		content, err := fs.ReadFile(migrations.FS, name)
		if err != nil {
			t.Fatal(err)
		}
		files[name] = &fstest.MapFile{Data: content}
	}
	for name, content := range more {
		files[name] = &fstest.MapFile{Data: []byte("-- +goose Up\n" + content)}
	}
	return files
}

// AC-N12-02.
func TestCheckSchema(t *testing.T) {
	t.Parallel()
	ctx, url := t.Context(), dbtest.Empty(t)
	pool := dbtest.Open(t, url)
	today := with(t, nil)
	wider := with(t, map[string]string{"90001_add.sql": "CREATE TABLE added (id int);"})
	narrower := with(t, map[string]string{
		"90001_add.sql": "CREATE TABLE added (id int);",
		"90002_drop.sql": "DROP TABLE added;\n" +
			"CREATE OR REPLACE FUNCTION schema_oldest_version() RETURNS bigint LANGUAGE sql IMMUTABLE AS 'SELECT 90002::bigint';",
	})
	check := func(name string, program fs.FS, want error, texts ...string) {
		t.Helper()
		err := db.CheckSchema(ctx, pool, program)
		if !errors.Is(err, want) || want == nil && err != nil {
			t.Errorf("%s: %v, want %v", name, err, want)
		}
		for _, text := range texts {
			if err != nil && !strings.Contains(err.Error(), text) {
				t.Errorf("%s: %q lacks %q", name, err, text)
			}
		}
	}
	migrate := func(files fs.FS) {
		t.Helper()
		if _, err := db.Migrate(ctx, url, files); err != nil {
			t.Fatal(err)
		}
	}

	check("no schema", wider, db.ErrSchemaOld, "the version 0,", "needs 90001")
	migrate(today)
	check("no tables of River", today, db.ErrSchemaOld, "River")
	if _, err := queue.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	check("the same version", today, nil)
	check("a newer program", wider, db.ErrSchemaOld, "needs 90001")
	migrate(wider)
	check("an older program after a wider schema", today, nil)
	migrate(narrower)
	check("an older program after a narrower schema", wider, db.ErrSchemaNew, "the version 90002,", "is for 90001")
	check("the newest program", narrower, nil)
}

func TestAFailedMigrationKeepsTheOnesBeforeIt(t *testing.T) {
	t.Parallel()
	applied, err := db.Migrate(t.Context(), dbtest.Empty(t), fstest.MapFS{
		"00001_good.sql": {Data: []byte("-- +goose Up\nCREATE TABLE good (id int);")},
		"00002_bad.sql":  {Data: []byte("-- +goose Up\nCREATE TABLE bad (id no_such_type);")},
	})
	if err == nil || len(applied) != 1 || applied[0] != "00001_good.sql" {
		t.Errorf("applied %v, %v", applied, err)
	}
}

func TestAloneToMigrateWaitsForItsTurn(t *testing.T) {
	t.Parallel()
	ctx, url := t.Context(), dbtest.Empty(t)
	var running atomic.Int32
	inside, told, results := make(chan struct{}), make(chan struct{}), make(chan error, 2)
	run := func(waiting func(), do func() error) {
		results <- db.AloneToMigrate(ctx, url, waiting, func() error {
			if running.Add(1) != 1 {
				t.Error("two are in it")
			}
			defer running.Add(-1)
			return do()
		})
	}
	failed := errors.New("failed")
	go run(func() { t.Error("the first one waited") }, func() error { close(inside); <-told; return failed })
	<-inside
	stopped, stop := context.WithCancel(ctx)
	if err := db.AloneToMigrate(stopped, url, stop, func() error { t.Error("a third one got in"); return nil }); !errors.Is(err, context.Canceled) {
		t.Errorf("a wait that is stopped: %v", err)
	}
	go run(func() { close(told) }, func() error { return nil }) // ends the first one
	if first, second := <-results, <-results; !errors.Is(first, failed) || second != nil {
		t.Errorf("results %v and %v", first, second)
	}
}

func TestConnected(t *testing.T) {
	t.Parallel()
	pool := dbtest.Pool(t) // its name is "test"
	for name, want := range map[string]bool{"test": true, "engine": false} {
		if got, err := db.Connected(t.Context(), pool, []string{"other", name}); err != nil || got != want {
			t.Errorf("%s: %v, %v", name, got, err)
		}
	}
}
