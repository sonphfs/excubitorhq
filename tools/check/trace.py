#!/usr/bin/env python3
# SPDX-License-Identifier: Apache-2.0
"""Connect requirements and acceptance criteria to tests (EXC-394).

A test names the criterion that it checks in its comment or its body, as in
"AC-A1-04", "AC-N11-01, 02 and 06" or "AC-A1-04 to AC-A1-06". Some
requirements have no criteria. A test of one of them names it as the MoSCoW
table does: "Requirement A3 (grouping)".

The table goes to the standard output, and to the summary of a run on GitHub.
A Must requirement of the current milestone or of an earlier one without any
test is a warning, and does not fail: the feature may not exist yet. A name
that no document has is an error.

Usage: trace.py [--quiet]
"""

import collections
import os
import pathlib
import re
import subprocess
import sys

CURRENT = "M1b"
MILESTONES = ("M1a", "M1b", "M1c", "M2", "M3")  # M0 had no product to test
MOSCOW = "docs/implementation-analysis.md"
CRITERIA = "docs/specs"  # every page of it that has such a table
TESTS = re.compile(r"(_test\.go|_test\.py|^tools/.*\.sh|^test/.*\.sh|^tools/lint/testdata/.*\.go)$")

ROW = re.compile(r"^\| (AC-([A-Z]\d+)-\d\d) \| (M\d[a-z]?) \| (.*)$", re.MULTILINE)
NAMED = re.compile(r"AC-([A-Z]\d+)-(\d\d)((?:(?:,| and|, and| to) (?:AC-\1-)?\d\d\b(?!-))*)")
MORE = re.compile(r"(,| and|, and| to) (?:AC-[A-Z]\d+-)?(\d\d)")
REQUIREMENT = re.compile(r"Requirement ([A-Z]\d+(?: \([^)]*\))?)")
FUNCTION = re.compile(r"((?:^//[^\n]*\n)*)^func (?:\([^)\n]*\) )?(\w+)\((?:[^\n]*\}$|.*?^\}$)", re.MULTILINE | re.DOTALL)


def must(text):
    """The Must requirements of each milestone, as the MoSCoW table has them."""
    found = {}
    for line in text.splitlines():
        cells = [cell.strip() for cell in line.strip().strip("|").split("|")]
        milestone = cells[0].split(" ")[0]
        if line.startswith("| M") and len(cells) == 4 and milestone in MILESTONES:
            found[milestone] = re.findall(r"[A-Z]\d+(?: \([^)]*\))?", cells[1])
    return found


def criteria(text):
    """The milestone and the title, which is the When cell, of each criterion."""
    return {m[1]: (m[3], m[4].split(" | ")[1]) for m in ROW.finditer(text)}


def names(text):
    """The criteria and the requirements that a text names."""
    found = set()
    text = re.sub(r"\s*\n\s*//\s*", " ", text)
    for first in NAMED.finditer(text):
        last = int(first[2])
        found.add(f"AC-{first[1]}-{last:02}")
        for word, number in MORE.findall(first[3]):
            start = last if word == " to" else int(number)
            last = int(number)
            found.update(f"AC-{first[1]}-{n:02}" for n in range(start, last + 1))
    return found | set(REQUIREMENT.findall(text))


def tests(path, source):
    """What each test of a file names. A helper or a comment counts for the file."""
    found = collections.defaultdict(set)
    rest = source
    if path.endswith(".go"):
        for function in FUNCTION.finditer(source):
            if function[2].startswith(("Test", "Fuzz")):
                for name in names(function[0]):
                    found[name].add(function[2])
                rest = rest.replace(function[0], "")
    for name in names(rest):
        found[name].add(path)
    return found


def table(musts, known, found):
    """The rows of the matrix, and the requirements without any test."""
    rows, missing = [], []
    for milestone in MILESTONES[:MILESTONES.index(CURRENT) + 1]:
        for requirement in musts[milestone]:
            codes = re.findall(r"\b[A-Z]\d+\b", requirement)  # two in "F6 (writes, N25)"
            own = [c for c, (release, _) in known.items() if c.split("-")[1] in codes and release == milestone]
            for name in own + [requirement]:
                if name in found or name != requirement or not own:
                    rows.append((milestone, requirement, name, known.get(name, ("", ""))[1], sorted(found.get(name, ()))))
            if not any(name in found for name in own + [requirement]):
                missing.append((milestone, requirement))
    return rows, missing


def check(musts, known, sources):
    found = collections.defaultdict(set)
    wrong = []
    for path, source in sources:
        for name, where in tests(path, source).items():
            if name in known or any(name in requirements for requirements in musts.values()):
                found[name] |= where
            else:
                wrong.append(f"{path}: no document has {name!r}")
    return *table(musts, known, found), sorted(wrong)


def main():
    root = pathlib.Path(__file__).resolve().parents[2]
    read = lambda name: pathlib.Path(root, name).read_text(encoding="utf-8")
    files = subprocess.run(["git", "ls-files"], cwd=root, check=True, capture_output=True, text=True).stdout.splitlines()
    own = "tools/check/trace_test.py"  # its samples are none
    sources = [(name, read(name)) for name in files if TESTS.search(name) and name != own and pathlib.Path(root, name).exists()]
    known = {}
    for page in sorted(pathlib.Path(root, CRITERIA).glob("*.md")):
        known.update(criteria(page.read_text(encoding="utf-8")))
    rows, missing, wrong = check(must(read(MOSCOW)), known, sources)

    lines = ["| Milestone | Must requirement | Criterion | When | Tests |", "| --- | --- | --- | --- | --- |"]
    for milestone, requirement, name, title, where in rows:
        lines.append(f"| {milestone} | {requirement} | {name if name != requirement else ''} | {title} | {', '.join(where) or '**none**'} |")
    if "--quiet" not in sys.argv[1:]:
        print("\n".join(lines))
    if summary := os.environ.get("GITHUB_STEP_SUMMARY"):
        with open(summary, "a", encoding="utf-8") as file:
            file.write("## Requirements and their tests\n\n" + "\n".join(lines) + "\n")
    if missing:
        text = "no test names these Must requirements: " + "; ".join(f"{requirement} of {milestone}" for milestone, requirement in missing)
        # GitHub shows few warnings of a step, so this is one.
        print(f"::warning title=Requirements without a test::{text}" if os.environ.get("GITHUB_ACTIONS") else f"warning: {text}")
    criteria_rows = [row for row in rows if row[2] in known]
    print(f"trace: {sum(1 for row in criteria_rows if row[4])} of {len(criteria_rows)} criteria up to {CURRENT} have a test, "
          f"{len(missing)} Must requirements have none", file=sys.stderr)
    if wrong:
        sys.exit("\n".join(wrong))


if __name__ == "__main__":
    main()
