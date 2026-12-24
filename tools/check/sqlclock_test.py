#!/usr/bin/env python3
# SPDX-License-Identifier: Apache-2.0
"""Tests of sqlclock.py."""

import unittest

import sqlclock


class SqlClockTest(unittest.TestCase):
    def test_found(self):
        for name, text in (
            ("a.sql", "SELECT now();"),
            ("a.sql", "x timestamptz DEFAULT CURRENT_TIMESTAMP"),
            ("a.sql", "-- fine\nWHERE t < Clock_Timestamp ()"),
            ("a.sql", "SELECT localtime, 1"),
            ("a.go", "db.Exec(`UPDATE x\nSET t = now()`)"),
            ("a.go", 'db.Exec("SELECT current_date")'),
            ("a.go", "r := '\"'; db.Exec(\"SELECT now()\")"),
        ):
            self.assertEqual(len(list(sqlclock.problems(name, text))), 1, text)

    def test_line_number(self):
        found = list(sqlclock.problems("a.go", "// now()\n/* x\n*/ s := `SELECT\n now()`"))
        self.assertEqual(len(found), 1)
        self.assertTrue(found[0].startswith("a.go:4: now "), found)

    def test_not_found(self):
        for name, text in (
            ("a.sql", "-- now() is not allowed\nSELECT known(), t_now, $1::timestamptz /* CURRENT_DATE */"),
            ("a.go", "t := clock.Now() // now()\n/* current_date */ x := \"`\" + `known()`"),
            ("a.go", "now(); s := \"it's\""),
        ):
            self.assertEqual(list(sqlclock.problems(name, text)), [], text)


if __name__ == "__main__":
    unittest.main()
