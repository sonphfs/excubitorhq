#!/usr/bin/env python3
# SPDX-License-Identifier: Apache-2.0
"""Check that a migration does not break the release before it (EXC-253).

docs/migration-policy.md has the rules and the reasons. In short: what the
binaries of the last release still need may not go, and an index of a table
that exists is built with CONCURRENTLY. Only the part "Up" counts. The check
does not look into the body of a function or a DO block.
"""

import pathlib
import re
import subprocess
import sys

# These files are older than the rules, and no release has them. The number
# never goes up.
LAST_WITHOUT_RULES = 24

FILE = re.compile(r"^migrations/(\d+)_\w+\.sql$")
DOWN = re.compile(r"^-- \+goose Down\b.*", re.MULTILINE | re.DOTALL)
NO_TRANSACTION = re.compile(r"^-- \+goose NO TRANSACTION\s*$", re.MULTILINE)
OLDEST = re.compile(r"^CREATE OR REPLACE FUNCTION schema_oldest_version\(\)[^;]*\bSELECT (\d+)\b", re.MULTILINE)
CONTRACT = re.compile(r"^-- contract: not needed since (v\d+\.\d+\.\d+)$", re.MULTILINE)
# A comment, a string or a dollar-quoted body, whichever starts first.
NO_CODE = re.compile(r"--[^\n]*|/\*.*?\*/|'(?:[^']|'')*'|(\$\w*\$).*?\1", re.DOTALL)

NAME = r'((?:"[^"]+"|\w+)(?:\.(?:"[^"]+"|\w+))?)'
CREATE_TABLE = re.compile(rf"CREATE\s+(?:UNLOGGED\s+)?TABLE\s+(?:IF\s+NOT\s+EXISTS\s+)?{NAME}", re.IGNORECASE)
CREATE_INDEX = re.compile(rf"CREATE\s+(?:UNIQUE\s+)?INDEX\s+(CONCURRENTLY\s+)?(?:IF\s+NOT\s+EXISTS\s+)?(?:(?!ON\s){NAME}\s+)?ON\s+(ONLY\s+)?{NAME}", re.IGNORECASE)
CONCURRENTLY = re.compile(r"(?:CREATE\s+(?:UNIQUE\s+)?|DROP\s+|RE)INDEX\s.*?\bCONCURRENTLY\b", re.IGNORECASE | re.DOTALL)
ALTER_TABLE = re.compile(rf"ALTER\s+TABLE\s+(?:IF\s+EXISTS\s+)?(?:ONLY\s+)?{NAME}\s+(.*)", re.IGNORECASE | re.DOTALL)
DROP = re.compile(r"DROP\s+(TABLE|VIEW|MATERIALIZED\s+VIEW|SCHEMA|TYPE)\b", re.IGNORECASE)
# What an action of ALTER TABLE takes away from a binary that does not know
# about it.
ACTIONS = (
    (re.compile(r"DROP\s+(?!CONSTRAINT\b)", re.IGNORECASE), "drops a column"),
    (re.compile(r"RENAME\s+(?!CONSTRAINT\b)", re.IGNORECASE), "renames a table or a column"),
    (re.compile(r"ALTER\s+(?:COLUMN\s+)?\S+\s+(?:SET\s+DATA\s+)?TYPE\b", re.IGNORECASE), "changes the type of a column"),
    (re.compile(r"ALTER\s+(?:COLUMN\s+)?\S+\s+SET\s+NOT\s+NULL\b", re.IGNORECASE), "makes a column NOT NULL"),
    (re.compile(r"ALTER\s+(?:COLUMN\s+)?\S+\s+DROP\s+DEFAULT\b", re.IGNORECASE), "drops a default"),
    (re.compile(r"ADD\s+(?!CONSTRAINT\b)(?!.*\b(?:DEFAULT|GENERATED)\b).*\bNOT\s+NULL\b", re.IGNORECASE | re.DOTALL),
     "adds a column that is NOT NULL without a default"),
)


def blank(match):
    return re.sub(r"[^\n]", " ", match[0])


def table(name):
    return name.replace('"', "").lower().removeprefix("public.")


def split(text, separator):
    """The parts of text and where they start. Parentheses hold together."""
    start = depth = 0
    for i, c in enumerate(text + separator):
        depth += (c == "(") - (c == ")")
        if c == separator and (depth <= 0 or i == len(text)):
            part = text[start:i]
            if part.strip():
                yield start + len(part) - len(part.lstrip()), part.strip()
            start = i + 1


def problems(name, text, releases):
    """Releases has the number of the last migration of each one."""
    up = DOWN.sub("", text)
    alone = NO_TRANSACTION.search(up) is not None
    contract = CONTRACT.search(up)
    allowed = contract is not None and contract[1] in releases
    if contract and not allowed:
        yield f"{name}: contract: there is no release {contract[1]}"
    if allowed:
        # Older binaries need what is removed. They refuse to start then.
        oldest = OLDEST.search(up)
        if not oldest or int(oldest[1]) != releases[contract[1]]:
            yield f"{name}: contract: schema_oldest_version() has to return {releases[contract[1]]}, the last migration of {contract[1]}"
    sql = NO_CODE.sub(blank, up)
    created = set()

    for start, statement in split(sql, ";"):
        where = f"{name}:{sql.count(chr(10), 0, start) + 1}:"
        if match := CREATE_TABLE.match(statement):
            created.add(table(match[1]))
        concurrent = CONCURRENTLY.match(statement) is not None
        if concurrent and not alone:
            yield f"{where} CONCURRENTLY needs the line '-- +goose NO TRANSACTION'"
        if alone and not concurrent:
            yield f"{where} a file with NO TRANSACTION may only have CONCURRENTLY: if it fails in the middle, the rest is half done"
        if match := CREATE_INDEX.match(statement):
            if not (match[1] or match[3] or table(match[4]) in created):
                yield f"{where} an index of the table {table(match[4])}, which exists, needs CONCURRENTLY"
        found = []
        if match := DROP.match(statement):
            found.append(f"drops a {match[1].lower()}")
        if (match := ALTER_TABLE.match(statement)) and table(match[1]) not in created:
            for _, action in split(match[2], ","):
                found += [what for pattern, what in ACTIONS if pattern.match(action)]
        if not allowed:
            for what in found:
                yield f"{where} {what}, which the last release may still need; see docs/migration-policy.md"


def lowered(texts):
    """Yields the migrations, by name, that let binaries start again which an
    earlier one stopped."""
    highest = 0
    for name, text in texts.items():
        if oldest := OLDEST.search(DOWN.sub("", text)):
            if int(oldest[1]) < highest:
                yield f"{name}: schema_oldest_version() goes back from {highest} to {oldest[1]}; name a later release"
            highest = max(highest, int(oldest[1]))


def main():
    def git(*arguments):
        return subprocess.run(["git", *arguments], check=True, capture_output=True, text=True).stdout.split("\n")

    releases = {}
    for tag in filter(re.compile(r"v\d+\.\d+\.\d+$").match, git("tag", "--list")):
        numbers = [int(m[1]) for m in map(FILE.match, git("ls-tree", "--name-only", tag, "migrations/")) if m]
        releases[tag] = max(numbers, default=0)
    files = [n for n in git("ls-files", "migrations") if FILE.match(n) and pathlib.Path(n).is_file()]
    checked = {n: pathlib.Path(n).read_text(encoding="utf-8") for n in sorted(files) if int(FILE.match(n)[1]) > LAST_WITHOUT_RULES}
    found = [p for n, text in checked.items() for p in problems(n, text, releases)] + list(lowered(checked))
    print(*found, sep="\n", end="\n" if found else "")
    print(f"{len(checked)} of {len(files)} migrations checked against the migration policy, {len(found)} problems.")
    return 1 if found or not files else 0


if __name__ == "__main__":
    sys.exit(main())
