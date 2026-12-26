#!/usr/bin/env python3
# SPDX-License-Identifier: Apache-2.0
"""Tests of gates.py."""

import unittest

import gates


def check(name, conclusion, number=1, status="completed"):
    return {"id": number, "name": name, "status": status, "conclusion": conclusion, "html_url": f"https://ci/{number}"}


def night(conclusion, day=1):
    return {"status": "completed", "conclusion": conclusion, "created_at": f"2027-01-{day:02}T00:41:00Z", "html_url": f"https://ci/night/{day}"}


class GatesTest(unittest.TestCase):
    def test_the_newest_run_of_a_check_counts_and_an_earlier_failure_stays_visible(self):
        runs = [check("Test", "failure", 1), check("Test", "success", 2), check("Lint", "failure", 3)]
        self.assertEqual(gates.of_check("Test", runs), ("passed", "[Test](https://ci/2)", ["[failed before](https://ci/1)"]))

    def test_only_a_success_passes(self):
        for conclusion, want in (("failure", "failed"), ("timed_out", "failed"), ("cancelled", "not run"), ("skipped", "not run")):
            self.assertEqual(gates.of_check("Test", [check("Test", conclusion)])[0], want, conclusion)
        self.assertEqual(gates.of_check("Test", [check("Test", None, status="in_progress")])[0], "not run")
        self.assertEqual(gates.of_check("Test", []), ("not run", "Test: no run on this commit", []))

    def test_seven_nights_have_to_be_green(self):
        week = [night("success", day) for day in range(9, 2, -1)]
        self.assertEqual(gates.of_nights("fuzz.yml", week)[0], "passed")
        self.assertEqual(gates.of_nights("fuzz.yml", week[:6])[0], "not run")
        self.assertEqual(gates.of_nights("fuzz.yml", [])[0], "not run")
        self.assertEqual(gates.of_nights("fuzz.yml", [*week[:6], night("failure", 3)])[0], "failed")
        self.assertEqual(gates.of_nights("fuzz.yml", [*week, night("failure", 2)])[0], "passed")  # longer ago

    def test_a_gate_is_as_good_as_its_worst_part(self):
        gate = gates.Gate("9", "Example", ("A", "B"))
        self.assertEqual(gates.of_gate(gate, [check("A", "success"), check("B", "success")], {})[0], "passed")
        self.assertEqual(gates.of_gate(gate, [check("A", "success")], {})[0], "not run")
        self.assertEqual(gates.of_gate(gate, [check("A", "failure")], {})[0], "failed")

    def test_the_report_passes_only_with_every_gate(self):
        runs = [check(name, "success") for gate in gates.GATES for name in gate.checks]
        nights = {gate.nightly: [night("success")] * 7 for gate in gates.GATES}
        table, passed = gates.report(runs, nights)
        self.assertEqual(passed, not any(gate.missing for gate in gates.GATES))
        self.assertEqual(len(table.splitlines()), 2 + len(gates.GATES))
        self.assertFalse(gates.report([], nights)[1])


if __name__ == "__main__":
    unittest.main()
