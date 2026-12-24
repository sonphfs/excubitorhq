#!/usr/bin/env python3
# SPDX-License-Identifier: Apache-2.0
"""Check that every source file in git names its license (EXC-069).

A file passes when one of its first lines is exactly the SPDX line of the
project, behind the comment sign of its language. Generated Go files are
exempt: their sources carry the line.
"""

import pathlib
import re
import subprocess
import sys

SOURCE = re.compile(
    r"\.(go|sql|py|sh|ya?ml|toml|css|js|jsx|ts|tsx|html)$|(^|/)(Makefile|Dockerfile)$|^\.githooks/"
)
HEADER = re.compile(r"^(//|#|--|/\*|<!--) SPDX-License-Identifier: Apache-2\.0( \*/| -->)?$")
GENERATED = re.compile(r"^// Code generated .* DO NOT EDIT\.$")
HEADER_LINES = 5  # a "#!" line or a build tag may come first


def tracked(root):
    output = subprocess.run(["git", "ls-files", "-z"], cwd=root, check=True, capture_output=True).stdout
    return [name for name in output.decode().split("\0") if name]


def has_header(text):
    return any(HEADER.match(line) or GENERATED.match(line) for line in text.splitlines()[:HEADER_LINES])


def missing(root):
    root = pathlib.Path(root)
    files = [name for name in tracked(root) if SOURCE.search(name) and (root / name).is_file()]
    return files, [name for name in files if not has_header((root / name).read_text(encoding="utf-8"))]


def main():
    files, bad = missing(".")
    for name in bad:
        print(f'{name}: add the comment "SPDX-License-Identifier: Apache-2.0" at the top')
    print(f"{len(files)} source files checked, {len(bad)} without a license line.")
    return 1 if bad or not files else 0


if __name__ == "__main__":
    sys.exit(main())
