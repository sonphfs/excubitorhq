#!/usr/bin/env python3
# SPDX-License-Identifier: Apache-2.0
"""Tests of decisions.py."""

import pathlib
import tempfile
import unittest

import decisions

PAGE = """# Table

## State and event matrix

| Event | firing | resolved |
| --- | --- | --- |
| Ack | Done (E01) | Refused (E02 to E03) |

## Decision table

| ID | Condition | Test |
| --- | --- | --- |
| E01 | Ack | EXC-1: [`TestAck`](../../a_test.go) |
| E02 | Late | EXC-1: [`TestAck`](../../a_test.go), [`TestLate`](../../a_test.go) |
| E03 | Later | EXC-1: [`TestLate`](../../a_test.go) |
"""
TESTS = """package a

// E01 to
// E02.
func TestAck(t *testing.T) {
	if true {
	}
}

func TestLate(t *testing.T) {
	run("E02 and E03")
}
"""


def check(page=PAGE, tests=TESTS):
    with tempfile.TemporaryDirectory() as directory:
        path = pathlib.Path(directory, decisions.PAGE)
        path.parent.mkdir(parents=True)
        path.write_text(page, encoding="utf-8")
        pathlib.Path(directory, "a_test.go").write_text(tests, encoding="utf-8")
        return list(decisions.problems(directory))


class DecisionsTest(unittest.TestCase):
    def test_a_good_table(self):
        self.assertEqual(check(), [])

    def test_a_bad_table(self):
        for old, new, want in (
            ("| Later | EXC-1: [`TestLate`](../../a_test.go) |", "| Later | EXC-1 |", "E03 links to no test"),
            ("| Later |", "| |", "E03 has the cell ''"),
            ("| Later |", "| Undefined for now |", "E03 has the cell"),
            ("| E03 | Later", "| E04 | Later", "without a gap"),
            ("[`TestLate`](../../a_test.go) |\n| E03", "[`TestLost`](../../a_test.go) |\n| E03", "links to TestLost, which is not in"),
            ("[`TestLate`](../../a_test.go) |\n| E03", "[`TestLate`](../../b_test.go) |\n| E03", "links to TestLate, which is not in"),
            ("Done (E01)", "Done", "'Ack' in the state firing"),
            ("Done (E01)", "Done (E09)", "'Ack' in the state firing"),
        ):
            self.assertIn(old, PAGE)
            self.assertIn(want, "\n".join(check(PAGE.replace(old, new))), new)

    def test_a_test_that_changed(self):
        self.assertIn("E03 links to TestLate, but", check(tests=TESTS.replace("E02 and E03", "E02"))[0])
        self.assertIn("E01 links to TestAck, which", check(tests=TESTS.replace("func TestAck(", "func TestAcks("))[0])


if __name__ == "__main__":
    unittest.main()
