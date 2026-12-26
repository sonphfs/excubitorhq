#!/usr/bin/env python3
# SPDX-License-Identifier: Apache-2.0
"""Tests for trace.py."""

import unittest

import trace

MOSCOW = """
| Release | Must | Should | Could |
| --- | --- | --- | --- |
| M1a Alpha (v0.2.0) | A1, A3 (dedup), F4 (login, linked by `iss`) | N10 (`/metrics`) | |
| M1b Beta (v0.3.0) | A3 (grouping), N4 (ntfy) | B7 | |
| M1c Full paging core (v0.4.0) | A5 | | |
"""
CRITERIA = """
| AC-A1-01 | M1a | An integration | A payload is sent | The response is 202 | EXC-151 | EXC-151 |
| AC-A1-02 | M1a | A process | It is killed | The event is there | EXC-152 | EXC-152 |
| AC-N4-01 | M1b | A topic | A page is sent | It arrives | EXC-331 | EXC-331 |
"""
SOURCE = """package x

// A helper. AC-A1-02.
func helper() {}

// Something else.
// AC-A1-01, with a
// comment of two lines.
func TestOne(t *testing.T) {
	run("Requirement A3 (dedup)")
}
"""


class TraceTest(unittest.TestCase):
    def test_the_documents(self):
        self.assertEqual({"M1a": ["A1", "A3 (dedup)", "F4 (login, linked by `iss`)"], "M1b": ["A3 (grouping)", "N4 (ntfy)"], "M1c": ["A5"]}, trace.must(MOSCOW))
        self.assertEqual(("M1a", "It is killed"), trace.criteria(CRITERIA)["AC-A1-02"])

    def test_names(self):
        for text, want in {
            "AC-N11-01, 02, 04 and 06.": "01 02 04 06",
            "AC-N11-03 and 05: each": "03 05",
            "AC-N11-04 to AC-N11-06 and AC-N11-11": "04 05 06 11",
            "AC-N11-01, AC-N11-04 and\n// AC-N11-08": "01 04 08",
            "AC-N11-01, 2026-12-24": "01",
        }.items():
            self.assertEqual({"AC-N11-" + n for n in want.split()}, trace.names(text), text)
        self.assertEqual({"AC-N11-01", "AC-F1-09"}, trace.names("AC-N11-01 and AC-F1-09"))
        self.assertEqual({"A3 (dedup)", "B4"}, trace.names("Requirement A3 (dedup), then Requirement B4."))

    def test_the_test_that_names_it(self):
        self.assertEqual({"AC-A1-01": {"TestOne"}, "A3 (dedup)": {"TestOne"}, "AC-A1-02": {"x_test.go"}}, trace.tests("x_test.go", SOURCE))

    def test_a_requirement_without_a_test(self):
        rows, missing, wrong = trace.check(trace.must(MOSCOW), trace.criteria(CRITERIA), [("x_test.go", SOURCE)])
        self.assertEqual([("M1a", "F4 (login, linked by `iss`)"), ("M1b", "A3 (grouping)"), ("M1b", "N4 (ntfy)")], missing)
        self.assertEqual([], wrong)
        self.assertIn(("M1a", "A1", "AC-A1-01", "A payload is sent", ["TestOne"]), rows)
        self.assertIn(("M1b", "N4 (ntfy)", "AC-N4-01", "A page is sent", []), rows)

    def test_a_name_that_no_document_has(self):
        _, _, wrong = trace.check(trace.must(MOSCOW), trace.criteria(CRITERIA), [("y_test.go", "// AC-A1-77 and Requirement A3.\n")])
        self.assertEqual(["y_test.go: no document has 'A3'", "y_test.go: no document has 'AC-A1-77'"], wrong)


if __name__ == "__main__":
    unittest.main()
