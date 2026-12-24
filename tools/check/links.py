#!/usr/bin/env python3
# SPDX-License-Identifier: Apache-2.0
"""Check the links between the files of the repository (EXC-076).

Every relative link in a Markdown file must lead to a file in git, and an
anchor must be a heading of that file. Links to other sites are not opened:
their outages would block pull requests that have nothing to do with them.

Usage: links.py [--local]

With --local, files on disk count too. This is for the Vietnamese versions,
which never enter git.
"""

import pathlib
import posixpath
import re
import subprocess
import sys
import urllib.parse

FENCE = re.compile(r"^ {0,3}(`{3,}|~{3,})")
CODE = re.compile(r"(`+)(?!`).+?(?<!`)\1(?!`)")
INLINE = re.compile(r"\]\(\s*(<[^>]*>|(?:[^\s()]|\([^\s()]*\))*)(?:\s+(?:\"[^\"]*\"|'[^']*'))?\s*\)")
REFERENCE = re.compile(r"^ {0,3}\[[^\]]+\]:\s*(<[^>]*>|\S+)")
HTML = re.compile(r"<(?:a|img|source)\b[^>]*?\b(?:href|src|srcset)=\"([^\"]*)\"", re.IGNORECASE)
HTML_ANCHOR = re.compile(r"<[a-z][^>]*?\b(?:id|name)=\"([^\"]+)\"", re.IGNORECASE)
HEADING = re.compile(r"^ {0,3}#{1,6}\s+(.*?)\s*#*\s*$")
EXTERNAL = re.compile(r"^([a-z][a-z0-9+.-]*:|//)", re.IGNORECASE)


def prose(text):
    """Yield (line number, line) outside fenced code blocks and comments."""
    text = re.sub(r"<!--.*?-->", lambda m: "\n" * m[0].count("\n"), text, flags=re.DOTALL)
    fence = None
    for number, line in enumerate(text.splitlines(), start=1):
        match = FENCE.match(line)
        if fence:
            if match and match[1].startswith(fence) and not line.strip(" `~"):
                fence = None
        elif match:
            fence = match[1]
        else:
            yield number, line


def slug(heading):
    """The anchor that GitHub gives to a heading."""
    heading = re.sub(r"!?\[([^\]]*)\]\([^)]*\)", r"\1", heading)
    heading = re.sub(r"<[^>]+>", "", heading)
    return re.sub(r"[^\w\- ]", "", heading.strip().lower()).replace(" ", "-")


def anchors(text):
    found, seen = set(), {}
    for _, line in prose(text):
        found.update(HTML_ANCHOR.findall(line))
        match = HEADING.match(line)
        if match:
            name = slug(match[1])
            count = seen.get(name, 0)
            seen[name] = count + 1
            found.add(f"{name}-{count}" if count else name)
    return found


def links(text):
    for number, line in prose(text):
        line = CODE.sub("", line)
        for pattern in (INLINE, REFERENCE, HTML):
            for target in pattern.findall(line):
                yield number, target.strip("<>")


def problems(root, files):
    """Check the Markdown files among files, which are paths below root."""
    root, files, cache = pathlib.Path(root), set(files), {}
    folders = {parent.as_posix() for name in files for parent in pathlib.PurePosixPath(name).parents}

    def anchors_of(name):
        if name not in cache:
            cache[name] = anchors((root / name).read_text(encoding="utf-8"))
        return cache[name]

    for name in sorted(files):
        if not name.endswith(".md"):
            continue
        for number, target in links((root / name).read_text(encoding="utf-8")):
            if EXTERNAL.match(target):
                continue
            path, _, anchor = urllib.parse.unquote(target).partition("#")
            path = path.partition("?")[0]
            base = "" if path.startswith("/") else posixpath.dirname(name)
            goal = posixpath.normpath(posixpath.join(base, path.lstrip("/"))) if path else name
            if goal not in files and goal not in folders:
                yield f"{name}:{number}: {target} leads to nothing"
            elif anchor and goal.endswith(".md") and anchor not in anchors_of(goal):
                yield f"{name}:{number}: {target}: no such heading"


def main():
    command = ["git", "ls-files", "-z"]
    names = subprocess.run(command, check=True, capture_output=True).stdout
    if "--local" in sys.argv[1:]:
        names += subprocess.run([*command, "--others"], check=True, capture_output=True).stdout
    files = [name for name in names.decode().split("\0") if name and pathlib.Path(name).is_file()]
    found = list(problems(".", files))
    print(*found, sep="\n", end="\n" if found else "")
    checked = sum(name.endswith(".md") for name in files)
    print(f"{checked} Markdown files checked, {len(found)} broken links.")
    return 1 if found or not checked else 0


if __name__ == "__main__":
    sys.exit(main())
