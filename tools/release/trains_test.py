#!/usr/bin/env python3
# SPDX-License-Identifier: Apache-2.0
"""Tests of trains.py."""

import datetime
import unittest

import trains

D = datetime.date


class TrainsTest(unittest.TestCase):
    def test_every_second_tuesday(self):
        days = list(trains.trains(2027, {}))
        self.assertEqual(days[0], (D(2027, 2, 2), D(2027, 2, 2)))
        self.assertEqual(len(days), 24)
        self.assertEqual({day.weekday() for _, day in days}, {1})
        self.assertIn(D(2027, 3, 16), [day for _, day in days])
        self.assertEqual(next(trains.trains(2028, {}))[0], D(2028, 1, 4))

    def test_a_train_on_a_holiday_moves_and_the_next_does_not(self):
        holidays = trains.read_holidays("# note\n\n2027-02-16 Some Day\n2027-02-17 Some Day\n")
        self.assertEqual([day for _, day in trains.trains(2027, holidays)][:3], [D(2027, 2, 2), D(2027, 2, 18), D(2027, 3, 2)])
        self.assertIn("| 2 | 2027-02-18, Thu | 2027-02-16, Some Day |", trains.table(2027, holidays))

    def test_a_train_does_not_move_to_a_weekend(self):
        holidays = {D(2027, 2, 16) + datetime.timedelta(days=i): "x" for i in range(4)}
        self.assertEqual(list(trains.trains(2027, holidays))[1][1], D(2027, 2, 22))

    def test_a_year_without_holidays_is_refused(self):
        with self.assertRaises(ValueError):
            trains.table(2028, {D(2027, 1, 1): "New Year"})

    def test_replace(self):
        page = "a\n" + trains.BEGIN + "old\n" + trains.END + "b\n"
        new = trains.replace(page, "new\n")
        self.assertEqual(new, "a\n" + trains.BEGIN + "\nnew\n\n" + trains.END + "b\n")
        self.assertEqual(trains.replace(new, "new\n"), new)
        with self.assertRaises(ValueError):
            trains.replace("a\n", "new\n")


if __name__ == "__main__":
    unittest.main()
