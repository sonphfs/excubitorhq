#!/usr/bin/env python3
# SPDX-License-Identifier: Apache-2.0
"""Check that no SQL reads the clock of the database (EXC-116, ADR-0012).

Business time is passed to every statement as an argument, so that a test can
choose it. This covers every SQL file of the product and the text inside Go
strings. The package clock holds the one statement that may read the time.
"""

import pathlib
import re
import subprocess
import sys

FORBIDDEN = re.compile(
    r"\b(?:now|clock_timestamp|statement_timestamp|transaction_timestamp|timeofday)\s*\("
    r"|\b(?:current_timestamp|current_date|current_time|localtimestamp|localtime)\b",
    re.IGNORECASE,
)
CHECKED = re.compile(r"^(migrations|internal|cmd)/.*\.(sql|go)$")
EXEMPT = re.compile(r"^internal/clock/|_test\.go$")
SQL_COMMENT = re.compile(r"--[^\n]*|/\*.*?\*/", re.DOTALL)
# A Go comment, rune, string or raw string, whichever starts first.
GO_TOKEN = re.compile(r"//[^\n]*|/\*.*?\*/|'(?:\\.|[^'\\\n])+'|\"(?:\\.|[^\"\\\n])*\"|`[^`]*`", re.DOTALL)


def blank(text):
    return re.sub(r"[^\n]", " ", text)


def sql_of(name, text):
    """The SQL in a file, at its original place, with the rest blanked out."""
    if name.endswith(".go"):
        parts, end = [], 0
        for token in GO_TOKEN.finditer(text):
            parts.append(blank(text[end:token.start()]))
            parts.append(token[0] if token[0][0] in "\"`" else blank(token[0]))
            end = token.end()
        text = "".join(parts) + blank(text[end:])
    return SQL_COMMENT.sub(lambda m: blank(m[0]), text)


def problems(name, text):
    sql = sql_of(name, text)
    for match in FORBIDDEN.finditer(sql):
        line = sql.count("\n", 0, match.start()) + 1
        yield f"{name}:{line}: {match[0].rstrip('( ')} reads the clock of the database; pass the time as an argument"


def main():
    names = subprocess.run(["git", "ls-files", "-z"], check=True, capture_output=True).stdout.decode().split("\0")
    files = [n for n in names if CHECKED.search(n) and not EXEMPT.search(n) and pathlib.Path(n).is_file()]
    found = [p for n in files for p in problems(n, pathlib.Path(n).read_text(encoding="utf-8"))]
    print(*found, sep="\n", end="\n" if found else "")
    print(f"{len(files)} files checked for SQL that reads the clock, {len(found)} found.")
    return 1 if found or not files else 0


if __name__ == "__main__":
    sys.exit(main())
