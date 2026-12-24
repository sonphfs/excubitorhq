#!/usr/bin/env python3
# SPDX-License-Identifier: Apache-2.0
"""Check the licenses of the Go dependencies (EXC-068, docs/dependencies.md).

Without an argument: fail if a module that the code or its tests import has a
license outside of the allow list, no license, or a replacement in go.mod.

With --write FILE: also write the licenses of everything inside the released
binaries to FILE.

A license is recognized by phrases of its text. A text that matches no known
license is a problem, so a new kind of license always reaches a person.
"""

import argparse
import json
import os
import pathlib
import re
import subprocess
import sys

ALLOWED = {"Apache-2.0", "MIT", "BSD-2-Clause", "BSD-3-Clause", "ISC"}
# Modules with a license that is accepted for them alone. "/..." covers the
# modules below.
ALLOWED_FOR = {
    "github.com/riverqueue/river/...": "MPL-2.0",  # ADR-0004, ADR-0029
}

# The platforms of .goreleaser.yaml. Some imports exist on one of them only.
PLATFORMS = ("linux/amd64", "linux/arm64", "darwin/arm64", "windows/amd64")
BINARY = "./cmd/excubitor"

LICENSE_FILE = re.compile(r"^(?:licen[cs]e|copying|unlicense)(?:[.-].*)?$", re.IGNORECASE)
NOTICE_FILE = re.compile(r"^notice(?:\..*)?$", re.IGNORECASE)
CODE_FILE = re.compile(r"\.(?:go|py|sh|js)$")

# Each one is looked for in the text in lower case with single spaces.
PHRASES = (
    ("Apache-2.0", r"apache license,? version 2\.0, january 2004"),
    ("MPL-2.0", r"mozilla public license,? version 2\.0 =* ?1\. definitions"),
    ("ISC", r"permission to use, copy, modify, and(?:/or)? distribute this software for any purpose with or without fee"),
    ("GPL", r"everyone is permitted to copy and distribute verbatim copies of this license document"),
    ("Commons-Clause", r"commons clause"),
    ("BUSL", r"business source license"),
    ("SSPL", r"server side public license"),
    ("Elastic", r"elastic license"),
    ("JSON", r"shall be used for good, not evil"),
    ("CC", r"creative commons"),
    ("Unlicense", r"released into the public domain"),
)
MIT = re.compile(r"permission is hereby granted, free of charge, to any person obtaining a copy")
BSD = re.compile(r"redistribution and use in source and binary forms, with or without modification")
BSD_NAMES = re.compile(r"neither the names? of|names? of (?:its|the) (?:contributors|copyright holders?) may not be used")
BSD_ADVERTISING = re.compile(r"all advertising materials")

HEADER = """Licenses of the software inside the Excubitor binaries
======================================================

Excubitor itself is licensed under Apache-2.0; see LICENSE and NOTICE.
tools/check/licenses.py wrote this file from the modules that the binaries
of this release contain.
"""
RULE = "=" * 78


def licenses_in(text):
    """Return the set of licenses whose text is in the file."""
    flat = " ".join(text.lower().split())
    found = {name for name, phrase in PHRASES if re.search(phrase, flat)}
    if MIT.search(flat):
        found.add("MIT")
    if BSD.search(flat):
        if BSD_ADVERTISING.search(flat):
            found.add("BSD-4-Clause")
        else:
            found.add("BSD-3-Clause" if BSD_NAMES.search(flat) else "BSD-2-Clause")
    return found


def accepted(module, license_id):
    if license_id in ALLOWED:
        return True
    for pattern, allowed in ALLOWED_FOR.items():
        base = pattern.removesuffix("/...")
        if license_id == allowed and (module == base or (pattern != base and module.startswith(base + "/"))):
            return True
    return False


class Module:
    def __init__(self, path, version, root, replaced=False):
        self.path, self.version, self.root, self.replaced = path, version, pathlib.Path(root), replaced
        self.packages = set()  # directories that the code imports

    def files(self, pattern):
        """Return the files that apply to the imported packages: those in the
        directory of a package or in one above it, up to the module."""
        found = set()
        for package in self.packages | {self.root}:
            for directory in (package, *package.parents):
                found.update(f for f in directory.iterdir()
                             if f.is_file() and pattern.match(f.name) and not CODE_FILE.search(f.name))
                if directory == self.root:
                    break
        return sorted(found)

    def licenses(self):
        return {f: licenses_in(f.read_text(encoding="utf-8", errors="replace")) for f in self.files(LICENSE_FILE)}

    def problems(self):
        name = f"{self.path} {self.version}"
        if self.replaced:
            yield f"{name} is replaced in go.mod; use the published module"
        licenses = self.licenses()
        if not licenses:
            yield f"{name} has no license file"
        for file, ids in licenses.items():
            place = file.relative_to(self.root)
            if not ids:
                yield f"{name}: the license in {place} is not a known one"
            for license_id in sorted(ids):
                if not accepted(self.path, license_id):
                    yield f"{name}: the license {license_id} in {place} is not allowed"


def imported(*arguments):
    """Return the modules behind the packages on every platform, by path."""
    modules = {}
    for platform in PLATFORMS:
        system, machine = platform.split("/")
        environment = {**os.environ, "GOOS": system, "GOARCH": machine, "CGO_ENABLED": "0"}
        output = subprocess.run(["go", "list", "-deps", "-json=Dir,Module", *arguments],
                                check=True, stdout=subprocess.PIPE, env=environment, encoding="utf-8").stdout
        decoder, position = json.JSONDecoder(), 0
        while position < len(output.rstrip()):
            package, position = decoder.raw_decode(output, position)
            position += len(output[position:]) - len(output[position:].lstrip())
            module = package.get("Module")
            if module is None or module.get("Main"):
                continue  # the standard library and the project itself
            entry = modules.setdefault(module["Path"], Module(
                module["Path"], module.get("Version", ""), module["Dir"], "Replace" in module))
            entry.packages.add(pathlib.Path(package["Dir"]))
    return modules


def standard_library():
    version, root = subprocess.run(["go", "env", "GOVERSION", "GOROOT"], check=True, stdout=subprocess.PIPE,
                                   encoding="utf-8").stdout.split("\n")[:2]
    return Module("Go standard library", version, root)


def source(module):
    """Return where the source of a copyleft module can be had (MPL-2.0, 3.2)."""
    escaped = re.sub(r"[A-Z]", lambda m: "!" + m[0].lower(), module.path)
    return f"https://proxy.golang.org/{escaped}/@v/{module.version}.zip"


def report(modules):
    """Return the text of THIRD_PARTY_LICENSES."""
    lines, copyleft, texts = [], [], []
    for module in modules:
        ids = sorted(set().union(*module.licenses().values()))
        lines.append(f"- {module.path} {module.version}: {', '.join(ids)}")
        if "MPL-2.0" in ids:
            copyleft.append(f"- {module.path} {module.version}\n  {source(module)}")
        texts.append(f"{RULE}\n{module.path} {module.version}\n{RULE}\n")
        for file in [*module.files(LICENSE_FILE), *module.files(NOTICE_FILE)]:
            text = file.read_text(encoding="utf-8", errors="replace").strip("\n")
            texts.append(f"--- {file.relative_to(module.root)}\n\n{text}\n")
    parts = [HEADER, "Contents\n--------\n\n" + "\n".join(lines) + "\n"]
    if copyleft:
        parts.append("Under the Mozilla Public License 2.0\n------------------------------------\n\n"
                     "These modules are used without changes. Their source code is available at:\n\n"
                     + "\n".join(copyleft) + "\n")
    return "\n".join(parts + texts)


def main():
    parser = argparse.ArgumentParser(description=__doc__.split("\n")[0])
    parser.add_argument("--write", metavar="FILE", help="write the licenses of the released binaries to FILE")
    arguments = parser.parse_args()

    modules = imported("-test", "./...")
    found = [problem for path in sorted(modules) for problem in modules[path].problems()]
    print(*found, sep="\n", end="\n" if found else "")
    print(f"{len(modules)} modules checked for their license, {len(found)} problems.")
    if found or not modules:
        return 1
    if arguments.write:
        shipped = imported(BINARY)
        text = report([standard_library(), *(shipped[path] for path in sorted(shipped))])
        pathlib.Path(arguments.write).write_text(text, encoding="utf-8")
        print(f"{len(shipped)} modules of the binaries written to {arguments.write}.")
    return 0


if __name__ == "__main__":
    sys.exit(main())
