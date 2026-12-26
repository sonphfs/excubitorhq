#!/usr/bin/env python3
# SPDX-License-Identifier: Apache-2.0
"""Tests for coverage.py."""

import fractions
import unittest

import coverage


def check(now, before):
    """The mistakes when the first core package has these shares in percent."""
    rest = {package: fractions.Fraction(1) for package in coverage.CORE[1:]}
    shares = [rest | ({coverage.CORE[0]: fractions.Fraction(share) / 100} if share else {}) for share in (now, before)]
    return " ".join(coverage.check(*shares)[1])


class CoverageTest(unittest.TestCase):
    def test_profile(self):
        path = coverage.MODULE + "internal/notify"
        profile = f"mode: atomic\n{path}/a.go:1.2,3.4 3 7\n{path}/b.go:1.2,3.4 1 0\n{path}/email/a.go:1.2,3.4 2 0\n"
        self.assertEqual({"internal/notify": fractions.Fraction(3, 4), "internal/notify/email": 0}, coverage.coverage(profile))

    def test_limits(self):
        self.assertEqual("", check("90", "90"))
        self.assertEqual("", check("95.1", "95"))
        self.assertIn("90.00% are needed", check("89.99", "80"))
        self.assertIn("falls from 95.10% to 95.00%", check("95", "95.1"))

    def test_packages_that_come_and_go(self):
        self.assertEqual("", check("90", None))
        self.assertIn("not in the profile", check(None, "90"))


if __name__ == "__main__":
    unittest.main()
