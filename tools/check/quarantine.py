#!/usr/bin/env python3
# SPDX-License-Identifier: Apache-2.0
"""List the quarantined tests, and stop the ones that may not be (EXC-380).

docs/testing.md allows a flaky test to be skipped for at most 14 days, with a
link to its issue, and never in a core package. A quarantine is written as

    t.Skip("quarantined until 2027-01-15: https://github.com/owner/name/issues/123")

Usage: quarantine.py
"""

import datetime
import pathlib
import re
import subprocess
import sys

# The core packages of docs/testing.md, without their subpackages.
CORE = ("internal/schedule", "internal/escalation", "internal/app/ingest", "internal/notify")
DAYS = 14
# A skip with an environment as its reason ("X is not set") is not a quarantine.
SUSPECT = re.compile(r"\.Skipf?\(.*(quarantine|flaky|issues/)", re.IGNORECASE)
RIGHT = re.compile(r'\bt\.Skip\("quarantined until (\d{4}-\d\d-\d\d): (https://github\.com/[\w.-]+/[\w.-]+/issues/\d+)"\)')


def check(path, text, today):
    """The quarantines and the mistakes of one test file, as lines of text."""
    listed, wrong = [], []
    for number, line in enumerate(text.splitlines(), 1):
        if not SUSPECT.search(line):
            continue
        where = f"{path}:{number}"
        match = RIGHT.search(line)
        try:
            until = datetime.date.fromisoformat(match[1]) if match else None
        except ValueError:
            until = None
        if not until:
            wrong.append(f'{where}: write t.Skip("quarantined until YYYY-MM-DD: <address of the issue>")')
            continue
        listed.append(f"{where}: quarantined until {until}, {match[2]}")
        if str(pathlib.PurePosixPath(path).parent) in CORE:
            wrong.append(f"{where}: a test of a core package is never quarantined")
        if until < today:
            wrong.append(f"{where}: the quarantine ended on {until}; fix or delete the test")
        if until > today + datetime.timedelta(days=DAYS):
            wrong.append(f"{where}: a quarantine lasts at most {DAYS} days")
    return listed, wrong


def main():
    root = pathlib.Path(__file__).parents[2]
    names = subprocess.run(["git", "ls-files", "-z", "--", "*_test.go"], cwd=root, check=True, capture_output=True, text=True).stdout
    today = datetime.datetime.now(datetime.timezone.utc).date()
    listed, wrong = [], []
    for name in filter(None, names.split("\0")):
        if (root / name).is_file():
            found = check(name, (root / name).read_text(encoding="utf-8"), today)
            listed += found[0]
            wrong += found[1]
    print("\n".join(["Quarantined tests:", *listed] if listed else ["No test is quarantined."]))
    print("\n".join(wrong), file=sys.stderr, end="\n" if wrong else "")
    return bool(wrong)


if __name__ == "__main__":
    sys.exit(main())
