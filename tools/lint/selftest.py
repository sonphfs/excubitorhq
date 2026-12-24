#!/usr/bin/env python3
# SPDX-License-Identifier: Apache-2.0
"""Check that the lint rules catch what they are meant to catch.

Runs golangci-lint with the configuration of the repository on the samples in
testdata/module. A sample marks each expected finding with a comment:

    // want LINTER        a finding of LINTER on this line
    // want-file LINTER   a finding of LINTER anywhere in this file

The check fails on a missing finding and on a finding that no comment expects.

Usage: selftest.py [golangci-lint binary]
"""

import json
import os
import pathlib
import re
import subprocess
import sys

HERE = pathlib.Path(__file__).resolve().parent
SAMPLES = HERE / "testdata" / "module"
CONFIG = HERE.parent.parent / ".golangci.yml"
WANT = re.compile(r"// (want|want-file) (\w+)\s*$")


def expected():
    lines, files = set(), set()
    for path in sorted(SAMPLES.glob("internal/**/*.go")):
        name = path.relative_to(SAMPLES).as_posix()
        for number, line in enumerate(path.read_text().splitlines(), start=1):
            match = WANT.search(line)
            if match and match[1] == "want":
                lines.add((name, number, match[2]))
            elif match:
                files.add((name, match[2]))
    return lines, files


def reported(binary):
    result = subprocess.run(
        [binary, "run", "--config", str(CONFIG), "--path-mode=abs",
         "--output.json.path=stdout", "--show-stats=false", "./..."],
        cwd=SAMPLES, capture_output=True, text=True, check=False,
    )
    # 0: no findings, 1: findings. Anything else is a broken run.
    if result.returncode not in (0, 1):
        sys.exit(f"golangci-lint failed ({result.returncode}):\n{result.stderr}")
    found = set()
    for issue in json.loads(result.stdout)["Issues"] or []:
        position = issue["Pos"]
        name = os.path.relpath(position["Filename"], SAMPLES)
        found.add((name, position["Line"], issue["FromLinter"]))
    return found


def main():
    lines, files = expected()
    found = reported(sys.argv[1] if len(sys.argv) > 1 else "golangci-lint")
    missing = [f"{name}:{line}: {linter}" for name, line, linter in lines - found]
    missing += [f"{name}: {linter}" for name, linter in files
                if not any(f[0] == name and f[2] == linter for f in found)]
    surprising = [f"{name}:{line}: {linter}" for name, line, linter in found - lines
                  if (name, linter) not in files]
    for text in sorted(missing):
        print(f"NOT CAUGHT  {text}")
    for text in sorted(surprising):
        print(f"UNEXPECTED  {text}")
    if missing or surprising or not lines:
        sys.exit(1)
    print(f"All {len(lines) + len(files)} expected findings are reported, and no others.")


if __name__ == "__main__":
    main()
