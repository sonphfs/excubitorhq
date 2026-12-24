#!/usr/bin/env python3
# SPDX-License-Identifier: Apache-2.0
"""Tests of spdx.py."""

import pathlib
import subprocess
import tempfile
import unittest

import spdx

LINE = "SPDX-License-Identifier: Apache-2.0"


class SpdxTest(unittest.TestCase):
    def test_header(self):
        for text in (f"// {LINE}\n", f"#!/bin/sh\n# {LINE}\n", f"-- {LINE}\n", f"/* {LINE} */", f"<!-- {LINE} -->"):
            self.assertTrue(spdx.has_header(text), text)
        for text in ("", "package x\n", "// SPDX-License-Identifier: MIT\n", f"\n\n\n\n\n// {LINE}\n", f'x = "{LINE}"\n'):
            self.assertFalse(spdx.has_header(text), text)

    def test_only_source_files_in_git_count(self):
        with tempfile.TemporaryDirectory() as directory:
            root = pathlib.Path(directory)
            files = {"good.go": f"// {LINE}\n", "bad.go": "package x\n", "sub/Dockerfile": "FROM scratch\n",
                     "notes.md": "text\n", "untracked.go": "package x\n"}
            for name, text in files.items():
                (root / name).parent.mkdir(exist_ok=True)
                (root / name).write_text(text)
            subprocess.run(["git", "init", "-q"], cwd=root, check=True)
            subprocess.run(["git", "add", "good.go", "bad.go", "sub", "notes.md"], cwd=root, check=True)
            self.assertEqual(spdx.missing(root)[1], ["bad.go", "sub/Dockerfile"])


if __name__ == "__main__":
    unittest.main()
