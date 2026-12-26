#!/usr/bin/env python3
# SPDX-License-Identifier: Apache-2.0
"""Check that each row of the escalation decision table has a test (EXC-266).

The last cell of a row must link to a Go test that exists, and that test must
name the row in its comment or in its body: "E04", or a range as in "E16 to
E22". So neither a renamed test nor a new row without a test goes unnoticed.
No cell may be empty or undefined, and each cell of the matrix of states and
events must name a row that exists.

Usage: decisions.py
"""

import pathlib
import re
import sys

PAGE = "docs/specs/escalation-decision-table.md"
MATRIX = ("## State and event matrix", "## Decision table")
UNDEFINED = re.compile(r"^(|-+|\?+|n/a|tbd|todo|.*\bundefined\b.*)$", re.IGNORECASE)
LINK = re.compile(r"\[`(\w+)`\]\(([^)#]+)\)")
IDS = re.compile(r"\bE(\d\d)\b(?:\s+to\s+E(\d\d)\b)?")


def ids(text):
    """The rows that a text names."""
    found = set()
    for first, last in IDS.findall(re.sub(r"\s*\n\s*//\s*", " ", text)):
        found.update(range(int(first), int(last or first) + 1))
    return found


def rows(text):
    for line in text.splitlines():
        if line.startswith("|") and not line.startswith("| ---"):
            yield [cell.strip() for cell in line.strip().strip("|").split("|")]


def test_source(source, name):
    """A test function with the comment above it, or None."""
    match = re.search(rf"((?:^//[^\n]*\n)*)^func {re.escape(name)}\(.*?^}}$", source, re.MULTILINE | re.DOTALL)
    return match and match[0]


def problems(root):
    page = pathlib.Path(root, PAGE)
    text = page.read_text(encoding="utf-8")
    table = [cells for cells in rows(text) if re.fullmatch(r"E\d\d", cells[0])]
    numbers = [int(cells[0][1:]) for cells in table]
    if not numbers or numbers != list(range(1, len(numbers) + 1)):
        yield f"{PAGE}: the rows are not E01, E02 and so on without a gap: {numbers}"
    for cells in table:
        row = cells[0]
        for cell in cells:
            if UNDEFINED.match(cell):
                yield f"{PAGE}: {row} has the cell {cell!r}"
        links = LINK.findall(cells[-1])
        if not links:
            yield f"{PAGE}: {row} links to no test"
        for name, target in links:
            path = page.parent / target
            source = path.is_file() and test_source(path.read_text(encoding="utf-8"), name)
            if not source:
                yield f"{PAGE}: {row} links to {name}, which is not in {target}"
            elif int(row[1:]) not in ids(source):
                yield f"{PAGE}: {row} links to {name}, but that test does not name {row}"

    matrix = list(rows(text.partition(MATRIX[0])[2].partition(MATRIX[1])[0]))
    if len(matrix) < 2:
        yield f"{PAGE}: no matrix of states and events"
    for cells in matrix[1:]:
        for state, cell in zip(matrix[0][1:], cells[1:]):
            named = ids(cell)
            if not named or not named <= set(numbers):
                yield f"{PAGE}: the matrix does not name a row for {cells[0]!r} in the state {state}: {cell!r}"


if __name__ == "__main__":
    found = list(problems(pathlib.Path(__file__).parents[2]))
    print("\n".join(found) or "Every row of the escalation decision table has its test.")
    sys.exit(bool(found))
