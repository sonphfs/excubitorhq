#!/usr/bin/env python3
# SPDX-License-Identifier: Apache-2.0
"""Tests of links.py."""

import pathlib
import tempfile
import unittest

import links


def check(files):
    with tempfile.TemporaryDirectory() as directory:
        for name, text in files.items():
            path = pathlib.Path(directory, name)
            path.parent.mkdir(parents=True, exist_ok=True)
            path.write_text(text, encoding="utf-8")
        return list(links.problems(directory, files))


GUIDE = "# The guide\n\n## Set it up\n\n## Set it up\n\n## `make test`, and why?\n\n<a id=\"old\"></a>\n"


class LinksTest(unittest.TestCase):
    def test_good_links(self):
        good = [
            "[a](docs/guide.md)", "[a](docs/guide.md#set-it-up)", "[a](docs/guide.md#set-it-up-1)",
            "[a](docs/guide.md#make-test-and-why)", "[a](docs/guide.md#old)", "[a](docs/)", "[a](docs)",
            "[a](/docs/guide.md)", "[a](docs/guide.md \"title\")", "[a](<docs/guide.md>)", "[a](docs/a%20b.md)",
            "[top](#start)", "![x](docs/../docs/guide.md)", "[a](https://example.com/nothing)",
            "[a](mailto:x@example.com)", "`[a](nothing.md)`", "```\n[a](nothing.md)\n```", "<!-- [a](nothing.md) -->",
            "[a](docs/x_(y).md)",
        ]
        files = {"README.md": "# Start\n" + "\n".join(good), "docs/guide.md": GUIDE, "docs/a b.md": "", "docs/x_(y).md": ""}
        self.assertEqual(check(files), [])

    def test_broken_links(self):
        for text in (
            "[a](nothing.md)", "[a](docs/guide.md#nothing)", "[a](docs/guide.md#set-it-up-2)", "[a](#nothing)",
            "![x](nothing.png)", "[a]: nothing.md", "<img src=\"nothing.svg\">", "[a](../outside.md)",
            "`code` [a](nothing.md) `code`", "[![x](docs/guide.md)](nothing.md)", "```\ncode\n```\n[a](nothing.md)",
        ):
            found = check({"README.md": "# Start\n" + text, "docs/guide.md": GUIDE})
            self.assertEqual(len(found), 1, f"{text}: {found}")
            self.assertIn("nothing" if "guide.md#set" not in text and "outside" not in text else "README.md", found[0])


if __name__ == "__main__":
    unittest.main()
