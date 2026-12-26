#!/usr/bin/env python3
# SPDX-License-Identifier: Apache-2.0
"""Tests of orgquery.py."""

import unittest

import orgquery

GOOD = (
    "SELECT * FROM team WHERE organization_id = @organization_id AND id = @id",
    "SELECT * FROM team WHERE organization_id = $1 AND id = $2",
    "SELECT * FROM team t JOIN service AS s ON s.organization_id = t.organization_id WHERE t.organization_id = @organization_id",
    "SELECT 1 FROM a JOIN b ON a.organization_id = b.organization_id JOIN c ON c.organization_id = b.organization_id "
    "WHERE @organization_id = a.organization_id",
    "UPDATE team SET name = $2 WHERE organization_id = $1",
    "DELETE FROM team WHERE organization_id = @organization_id AND id = @id",
    "INSERT INTO team (organization_id, id) VALUES (@organization_id, @id) ON CONFLICT (organization_id, id) DO UPDATE SET id = @id",
    "INSERT INTO organization (id, name) VALUES (@organization_id, @name)",
    "INSERT INTO x (organization_id, id) SELECT @organization_id, t.id FROM team t WHERE t.organization_id = @organization_id",
    "WITH due AS (SELECT p.id FROM n AS p WHERE p.organization_id = $1 FOR UPDATE SKIP LOCKED) "
    "UPDATE n AS m SET x = $2 FROM due WHERE m.organization_id = $1 AND m.id = due.id",
    "SELECT * FROM a WHERE organization_id = @organization_id AND x IS DISTINCT FROM @x AND y = ' from b '",
    "SELECT * FROM a WHERE organization_id = @organization_id AND (x IS NULL OR x > @x) ORDER BY y",
    "SELECT * FROM a WHERE (organization_id = @organization_id) AND (x OR y)",
)
BAD = (
    ("SELECT * FROM team", "Q1"),
    ("SELECT * FROM team WHERE id = @id", "Q1"),
    ("SELECT * FROM team WHERE id = @id AND organization_id = @organization_id", "Q1"),
    ("SELECT * FROM team WHERE id = $1 AND organization_id = $2", "Q1"),
    ("SELECT * FROM team WHERE organization_id = $10 AND id = $1", "Q1"),
    ("SELECT @organization_id, t.* FROM team t", "Q2"),
    ("SELECT * FROM team t JOIN service s ON s.team_id = t.id WHERE t.organization_id = @organization_id", "service AS s"),
    ("SELECT * FROM team t JOIN service s ON s.team_id = t.id WHERE organization_id = @organization_id", "Q2"),
    ("SELECT * FROM team t, service s WHERE t.organization_id = @organization_id", "comma"),
    ("SELECT * FROM team t WHERE t.organization_id = @organization_id AND EXISTS (SELECT 1 FROM service s WHERE s.team_id = t.id)", "service"),
    ("UPDATE team t SET x = s.x FROM service s WHERE t.organization_id = $1 AND s.id = $2", "service"),
    ("INSERT INTO team (id, organization_id) VALUES (@id, @organization_id)", "Q1"),
    ("INSERT INTO team (id, organization_id) VALUES (@organization_id, @id)", "Q2"),
    ("SELECT * FROM team -- WHERE organization_id = @organization_id\nWHERE id = @id", "Q1"),
    ("SELECT * FROM a t WHERE t.organization_id = $1 AND t.x IN (SELECT t.x FROM b t)", "two tables"),
    ("SELECT * FROM team WHERE organization_id = @organization_id OR name = @name", "OR"),
    ("SELECT * FROM team WHERE name = $2 AND x OR organization_id = $1", "OR"),
    ("SELECT * FROM team WHERE (organization_id = @organization_id AND f(x) OR true) AND id = @id", "OR"),
    ("SELECT * FROM a t JOIN b s ON s.organization_id = t.organization_id OR s.x WHERE t.organization_id = $1", "OR"),
    ("WITH d AS (SELECT x FROM b) SELECT * FROM a JOIN d ON d.x = a.x WHERE a.organization_id = @organization_id", "limit b"),
)


class OrgQueryTest(unittest.TestCase):
    def test_good(self):
        for sql in GOOD:
            self.assertEqual(orgquery.problems_of(sql), [], sql)

    def test_bad(self):
        for sql, want in BAD:
            self.assertIn(want, " ".join(orgquery.problems_of(sql)), sql)

    def test_place_and_name(self):
        text = "-- name: Good :one\nSELECT 1 FROM a WHERE organization_id = $1;\n\n-- name: Bad :many\nSELECT 1 FROM a;\n"
        found = list(orgquery.problems("internal/store/queries/a.sql", text))
        self.assertEqual(found, ["internal/store/queries/a.sql:4: Bad has no parameter organization_id (Q1)"])

    def test_sql_in_go(self):
        self.assertEqual(len(list(orgquery.problems("internal/store/a.go", "x\npool.Exec(ctx, `\n\tselect 1`)"))), 1)
        for name in ("internal/store/gen/a.go", "internal/store/a_test.go", "internal/platform/db/db.go"):
            self.assertEqual(list(orgquery.problems(name, "`SELECT 1`")), [], name)


if __name__ == "__main__":
    unittest.main()
