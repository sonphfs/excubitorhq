#!/usr/bin/env python3
# SPDX-License-Identifier: Apache-2.0
"""Tests for quarantine.py."""

import datetime
import unittest

import quarantine

TODAY = datetime.date(2027, 1, 4)
ISSUE = "https://github.com/sonphfs/excubitorhq/issues/123"


def check(line, path="internal/chat/bot_test.go"):
    listed, wrong = quarantine.check(path, line, TODAY)
    return len(listed), " ".join(wrong)


class QuarantineTest(unittest.TestCase):
    def test_a_right_one_is_listed(self):
        for day in ("2027-01-04", "2027-01-18"):
            self.assertEqual((1, ""), check(f'\tt.Skip("quarantined until {day}: {ISSUE}")'))

    def test_other_skips_are_none(self):
        self.assertEqual((0, ""), check('\tt.Skip("EXCUBITOR_TEST_MEASURE is not set")'))
        self.assertEqual((0, ""), check("\tg := t.Skipped(group, 1)"))

    def test_limits(self):
        self.assertIn("ended on 2027-01-03", check(f't.Skip("quarantined until 2027-01-03: {ISSUE}")')[1])
        self.assertIn("at most 14 days", check(f't.Skip("quarantined until 2027-01-19: {ISSUE}")')[1])

    def test_wrong_forms(self):
        for text in ('"flaky"', f'"see {ISSUE}"', f'"quarantined: {ISSUE}"', '"quarantined until 2027-01-05"', f'"quarantined until 2027-02-30: {ISSUE}"'):
            self.assertEqual(0, check(f"t.Skip({text})")[0])
            self.assertIn("write t.Skip", check(f"t.Skip({text})")[1])

    def test_core_packages(self):
        line = f't.Skip("quarantined until 2027-01-05: {ISSUE}")'
        self.assertIn("core package", check(line, "internal/notify/limit_test.go")[1])
        self.assertEqual("", check(line, "internal/notify/telegram/telegram_test.go")[1])


if __name__ == "__main__":
    unittest.main()
