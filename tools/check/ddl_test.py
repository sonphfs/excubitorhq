#!/usr/bin/env python3
# SPDX-License-Identifier: Apache-2.0
"""Tests of ddl.py."""

import pathlib
import unittest

import ddl


OLDEST = "CREATE OR REPLACE FUNCTION schema_oldest_version() RETURNS bigint LANGUAGE sql IMMUTABLE AS 'SELECT %d::bigint';\n"


def problems(up, down=""):
    return list(ddl.problems("a.sql", f"-- +goose Up\n{up}\n-- +goose Down\n{down}", {"v0.3.0": 31}))


class DdlTest(unittest.TestCase):
    def test_removal(self):
        for up in (
            "ALTER TABLE users DROP COLUMN name;",
            "alter table only public.users\n  add column a text,\n  drop name;",
            "ALTER TABLE users DROP COLUMN IF EXISTS name CASCADE;",
            "DROP TABLE users;",
            "ALTER TABLE users RENAME COLUMN name TO title;",
            "ALTER TABLE users RENAME TO people;",
            "ALTER TABLE users ALTER COLUMN name TYPE varchar(10);",
            "ALTER TABLE users ALTER name SET DATA TYPE text;",
            "ALTER TABLE users ALTER COLUMN name SET NOT NULL;",
            "ALTER TABLE users ALTER COLUMN name DROP DEFAULT;",
            "ALTER TABLE users ADD COLUMN a text NOT NULL;",
            "ALTER TABLE users ADD a numeric(3, 1) NOT NULL, ADD b text DEFAULT 'x';",
        ):
            self.assertEqual(len(problems(up)), 1, up)
            self.assertEqual(problems("-- contract: not needed since v0.3.0\n" + OLDEST % 31 + up), [], up)
            # In the same release: there is no tag yet.
            self.assertEqual(len(problems("-- contract: not needed since v0.4.0\n" + up)), 2, up)

    def test_older_binaries_refuse_to_start(self):
        up = "-- contract: not needed since v0.3.0\nDROP TABLE users;\n"
        self.assertEqual(len(problems(up)), 1)
        # 40 would also stop the binaries of v0.3.0, which can go on.
        self.assertEqual(len(problems(up + OLDEST % 40)), 1)

        texts = {name: "-- +goose Up\n" + OLDEST % number for name, number in (("a", 31), ("b", 31), ("c", 20))}
        self.assertEqual(len(list(ddl.lowered(texts))), 1)

    def test_index(self):
        for up in (
            "CREATE INDEX a ON users (name);",
            "create unique index if not exists a\n on public.users using gin (name);",
            "CREATE INDEX ON users (name);",
            "CREATE TABLE b (id int);\nCREATE INDEX a ON users (name);",
            "CREATE INDEX CONCURRENTLY a ON users (name);",  # in a transaction
            "-- +goose NO TRANSACTION\nCREATE INDEX a ON users (name);",
        ):
            self.assertGreaterEqual(len(problems(up)), 1, up)

    def test_only_concurrently_without_a_transaction(self):
        self.assertEqual(len(problems("-- +goose NO TRANSACTION\nCREATE INDEX CONCURRENTLY a ON users (name);\nALTER TABLE users ADD b text;")), 1)

    def test_allowed(self):
        for up in (
            "CREATE TABLE b (id int NOT NULL);\nCREATE INDEX a ON b (id);\nALTER TABLE b ALTER COLUMN id SET NOT NULL;",
            "ALTER TABLE users ADD COLUMN a text, ADD COLUMN b int NOT NULL DEFAULT 0;",
            "ALTER TABLE users DROP CONSTRAINT c, ADD CONSTRAINT c CHECK (name IS NOT NULL);",
            "ALTER TABLE users ALTER COLUMN name DROP NOT NULL, RENAME CONSTRAINT c TO d;",
            "ALTER TABLE users ADD COLUMN a text; -- DROP COLUMN name",
            "INSERT INTO x VALUES ('; DROP TABLE users;');",
            "CREATE FUNCTION f() RETURNS void AS $body$ DROP TABLE users; $body$ LANGUAGE sql;",
            "CREATE INDEX a ON ONLY alert_event (id);",
            "-- +goose NO TRANSACTION\nDROP INDEX CONCURRENTLY IF EXISTS a;\nCREATE UNIQUE INDEX CONCURRENTLY a ON users (name);",
        ):
            self.assertEqual(problems(up), [], up)
        self.assertEqual(problems("SELECT 1;", down="ALTER TABLE users DROP COLUMN name;"), [])

    def test_line_number(self):
        found = problems("ALTER TABLE users\n  ADD a text;\n\nDROP TABLE users;")
        self.assertTrue(found[0].startswith("a.sql:5: drops a table"), found)

    def test_the_exemption_is_not_too_large(self):
        """The newest file without rules breaks one."""
        folder = pathlib.Path(__file__).resolve().parents[2] / "migrations"
        [file] = folder.glob(f"{ddl.LAST_WITHOUT_RULES:05}_*.sql")
        self.assertTrue(list(ddl.problems(file.name, file.read_text(encoding="utf-8"), {})))


if __name__ == "__main__":
    unittest.main()
