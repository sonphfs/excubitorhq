#!/usr/bin/env python3
# SPDX-License-Identifier: Apache-2.0
"""Print the release train calendar of 2027 (backlog task EXC-075).

A train leaves every second Tuesday from 2027-02-02. One that falls on a
holiday moves to the next working day, and the train after it keeps its date.
The holidays are in holidays.txt.

  trains.py           print the table
  trains.py --write   put the table into docs/versioning.md
  trains.py --check   fail if the table in docs/versioning.md is out of date
"""

import datetime
import pathlib
import sys

FIRST = datetime.date(2027, 2, 2)
STEP = datetime.timedelta(days=14)
DAY = datetime.timedelta(days=1)

HERE = pathlib.Path(__file__).resolve().parent
PAGE = HERE.parent.parent / "docs" / "versioning.md"
BEGIN, END = "<!-- trains:begin -->\n", "<!-- trains:end -->\n"


def read_holidays(text):
    holidays = {}
    for line in text.splitlines():
        if line.strip() and not line.startswith("#"):
            date, name = line.split(maxsplit=1)
            holidays[datetime.date.fromisoformat(date)] = name
    return holidays


def trains(year, holidays):
    """Yield the planned and the actual day of every train planned in a year."""
    planned = FIRST
    while planned.year <= year:
        if planned.year == year:
            actual = planned
            while actual in holidays or actual.weekday() >= 5:
                actual += DAY
            yield planned, actual
        planned += STEP


def table(year, holidays):
    if not any(day.year == year for day in holidays):
        raise ValueError(f"holidays.txt has no holiday in {year}")
    lines = ["| Train | Day | Moved from |", "| ---: | --- | --- |"]
    for number, (planned, actual) in enumerate(trains(year, holidays), 1):
        moved = f"{planned:%Y-%m-%d}, {holidays[planned]}" if actual != planned else ""
        lines.append(f"| {number} | {actual:%Y-%m-%d, %a} | {moved} |".replace("|  |", "| |"))
    return "\n".join(lines) + "\n"


def replace(page, new):
    """Return the page with the new table between the two marks."""
    if page.count(BEGIN) != 1 or page.count(END) != 1:
        raise ValueError("the marks around the table are missing")
    before, rest = page.split(BEGIN)
    return before + BEGIN + "\n" + new + "\n" + END + rest.split(END)[1]


def main(arguments):
    new = table(2027, read_holidays((HERE / "holidays.txt").read_text(encoding="utf-8")))
    if not arguments:
        print(new, end="")
        return 0
    page = PAGE.read_text(encoding="utf-8")
    if arguments == ["--write"]:
        PAGE.write_text(replace(page, new), encoding="utf-8")
        return 0
    if arguments == ["--check"]:
        if replace(page, new) != page:
            print("docs/versioning.md: the train calendar is out of date; run python3 tools/release/trains.py --write")
            return 1
        print("The train calendar in docs/versioning.md is current.")
        return 0
    print(__doc__)
    return 2


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
