#!/usr/bin/env python3
# SPDX-License-Identifier: Apache-2.0
"""Runs the fuzz targets of the repository (docs/testing.md, "Fuzzing").

    fuzz.py list                     the targets, as JSON for a job matrix
    fuzz.py run TARGET TIME REPORT   fuzzes one target, such as 60s or 1h, and
                                     writes a report if it fails
    fuzz.py issue TARGET REPORT      opens an issue with that report, or adds a
                                     comment to the one that is open; needs gh
"""

import json
import os
import pathlib
import re
import resource
import subprocess
import sys

ROOT = pathlib.Path(__file__).resolve().parents[2]
TARGET = re.compile(r"^func (Fuzz[A-Z]\w*)\(\w+ \*testing\.F\)", re.MULTILINE)
CRASH = re.compile(r"Failing input written to (testdata/fuzz/\S+)")
LIMIT = 20_000  # characters of a report; GitHub takes 65,536
MEMORY = 2048  # MiB that one process may use at most, the compiler included


def targets(root=ROOT):
    """Return the package of every target by its name."""
    found = {}
    for file in sorted(root.glob("**/*_test.go")):
        if "testdata" in file.parts:
            continue
        for name in TARGET.findall(file.read_text(encoding="utf-8")):
            if name in found:
                raise SystemExit(f"{name} exists twice: give each target a name of its own")
            found[name] = "./" + file.parent.relative_to(root).as_posix()
    return found


def report(name, package, output, root=ROOT):
    """Describe a failure so that somebody can repeat it."""
    text = [f"The fuzz target `{name}` in `{package}` failed."]
    crash = CRASH.search(output)
    if crash:
        file = root / package / crash[1]
        content = file.read_text(encoding="utf-8")
        text += [
            f"Save this input as `{package[2:]}/{crash[1]}`:",
            fence(content if len(content) <= LIMIT else content[:LIMIT] + "\n(cut; the artifact of the run has all of it)"),
            "Then run:",
            fence(f"go test -run '^{name}$/^{file.name}$' {package}"),
            "The input goes into the repository together with the fix, so that every test run tries it.",
        ]
    text += ["The end of the output:", fence(output[-LIMIT:])]
    return "\n\n".join(text) + "\n"


def fence(text):
    """Quote a text that may have any characters in it."""
    marks = "`" * max([3] + [len(run) + 1 for run in re.findall("`+", text)])
    return f"{marks}text\n{text.strip()}\n{marks}"


def run(name, time, path):
    package = targets()[name]
    # By default Go takes up to a minute to make each interesting input smaller.
    # With payloads of a kilobyte it then does little else.
    process = subprocess.Popen(
        ["go", "test", "-run", f"^{name}$", "-fuzz", f"^{name}$", "-fuzztime", time, "-fuzzminimizetime", "100x", "-timeout", "0", package],
        cwd=ROOT, stdout=subprocess.PIPE, stderr=subprocess.STDOUT, encoding="utf-8", errors="replace")
    output = ""
    for line in process.stdout:
        print(line, end="", flush=True)
        output = (output + line)[-10 * LIMIT:]
    failed = process.wait() != 0
    used = resource.getrusage(resource.RUSAGE_CHILDREN).ru_maxrss // (1 << 20 if sys.platform == "darwin" else 1 << 10)
    last = f"The largest process used {used} MiB of memory; the limit is {MEMORY} MiB.\n"
    print(last, end="")
    if not failed and used <= MEMORY:
        return 0
    output += last
    pathlib.Path(path).write_text(report(name, package, output), encoding="utf-8")
    return 1


def issue(name, path, call=subprocess.run):
    """Keep one open issue for each target."""
    title = f"Fuzzing: {name} fails"
    body = pathlib.Path(path).read_text(encoding="utf-8")
    link = os.environ.get("RUN_URL")
    if link:
        body += f"\nRun: {link}\n"

    def gh(*arguments):
        return call(["gh", *arguments], check=True, stdout=subprocess.PIPE, encoding="utf-8", input=body).stdout

    known = json.loads(gh("issue", "list", "--state", "open", "--search", f'in:title "{title}"', "--json", "number,title"))
    same = [i["number"] for i in known if i["title"] == title]
    if same:
        gh("issue", "comment", str(same[0]), "--body-file", "-")
    else:
        gh("issue", "create", "--title", title, "--body-file", "-")
    return 0


def main(arguments):
    match arguments:
        case ["list"]:
            print(json.dumps(sorted(targets())))
            return 0
        case ["run", name, time, path]:
            return run(name, time, path)
        case ["issue", name, path]:
            return issue(name, path)
    raise SystemExit(__doc__)


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
