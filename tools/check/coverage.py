#!/usr/bin/env python3
# SPDX-License-Identifier: Apache-2.0
"""Quality gate 3 of docs/testing.md: the coverage of the core packages (EXC-396).

Each one needs at least 90% of its statements covered, and no less than the
commit it is compared with. That commit is tested here, in a worktree of its
own. A package counts only what its own tests cover.

Usage: coverage.py PROFILE COMMIT
"""

import collections
import fractions
import pathlib
import subprocess
import sys
import tempfile

from quarantine import CORE

LEAST = fractions.Fraction(90, 100)
MODULE = "github.com/sonphfs/excubitorhq/"


def coverage(profile):
    """The covered share of the statements of each package in a Go profile."""
    covered, total = collections.Counter(), collections.Counter()
    for line in profile.splitlines():
        if line.startswith("mode:"):
            continue
        place, statements, count = line.rsplit(" ", 2)
        package = place.rsplit("/", 1)[0].removeprefix(MODULE)
        total[package] += int(statements)
        covered[package] += int(statements) if int(count) else 0
    return {package: fractions.Fraction(covered[package], total[package]) for package in total if total[package]}


def percent(share):
    return "none" if share is None else f"{float(share) * 100:.2f}%"


def check(now, before):
    """A table of the core packages, and the mistakes, as lines of text."""
    table, wrong = [f"{'core package':<24}{'before':>10}{'now':>10}"], []
    for package in CORE:
        share, old = now.get(package), before.get(package)
        table.append(f"{package:<24}{percent(old):>10}{percent(share):>10}")
        if share is None:
            wrong.append(f"{package}: not in the profile; a core package that moves has to move in tools/check/quarantine.py too")
        elif share < LEAST:
            wrong.append(f"{package}: {percent(share)} of the statements are covered, and {percent(LEAST)} are needed")
        elif old is not None and share < old:
            wrong.append(f"{package}: the coverage falls from {percent(old)} to {percent(share)}; add the missing tests")
    return table, wrong


def measure(root, commit):
    """The coverage at another commit."""
    with tempfile.TemporaryDirectory() as folder:
        tree, profile = pathlib.Path(folder, "tree"), pathlib.Path(folder, "coverage.out")
        subprocess.run(["git", "worktree", "add", "--quiet", "--detach", tree, commit], cwd=root, check=True)
        try:
            packages = [f"./{package}" for package in CORE if (tree / package).is_dir()]
            subprocess.run(["go", "test", f"-coverprofile={profile}", *packages], cwd=tree, check=True, stdout=sys.stderr)
            return coverage(profile.read_text(encoding="utf-8"))
        finally:
            subprocess.run(["git", "worktree", "remove", "--force", tree], cwd=root, check=True)


def main():
    if len(sys.argv) != 3:
        sys.exit(__doc__)
    now = coverage(pathlib.Path(sys.argv[1]).read_text(encoding="utf-8"))
    table, wrong = check(now, measure(pathlib.Path(__file__).parents[2], sys.argv[2]))
    print("\n".join(table))
    print("\n".join(wrong), file=sys.stderr, end="\n" if wrong else "")
    return bool(wrong)


if __name__ == "__main__":
    sys.exit(main())
