#!/usr/bin/env python3
# SPDX-License-Identifier: Apache-2.0
"""Tests of licenses.py."""

import pathlib
import tempfile
import unittest

import licenses

APACHE = "                                 Apache License\n                           Version 2.0, January 2004\n"
MPL = "Mozilla Public License Version 2.0\n==================================\n\n1. Definitions\n"
MIT = "Permission is hereby granted, free of charge, to any person obtaining a copy\nof this software"
ISC = "Permission to use, copy, modify, and/or distribute this software for any\npurpose with or without fee is hereby granted"
BSD2 = "Redistribution and use in source and binary forms, with or without\nmodification, are permitted"
BSD3 = BSD2 + "\n   * Neither the name of Google Inc. nor the names of its\ncontributors may be used"
GPL = " Everyone is permitted to copy and distribute verbatim copies\n of this license document, but changing it is not allowed."

TEXTS = (
    (APACHE, {"Apache-2.0"}),
    (MPL, {"MPL-2.0"}),
    (MIT, {"MIT"}),
    (ISC, {"ISC"}),
    (BSD2, {"BSD-2-Clause"}),
    (BSD3, {"BSD-3-Clause"}),
    (BSD3 + "\nAll advertising materials mentioning features", {"BSD-4-Clause"}),
    (GPL, {"GPL"}),
    (MIT + "\n\n" + APACHE, {"MIT", "Apache-2.0"}),
    ('"Commons Clause" License Condition v1.0\n' + MIT, {"Commons-Clause", "MIT"}),
    ("Do what you want.", set()),
)


class LicensesTest(unittest.TestCase):
    def module(self, files, path="example.com/a", packages=(), **options):
        directory = tempfile.TemporaryDirectory()
        self.addCleanup(directory.cleanup)
        root = pathlib.Path(directory.name)
        for name, text in files.items():
            (root / name).parent.mkdir(parents=True, exist_ok=True)
            (root / name).write_text(text, encoding="utf-8")
        module = licenses.Module(path, "v1.0.0", root, **options)
        module.packages.update(root / p for p in packages)
        return module

    def test_texts(self):
        for text, want in TEXTS:
            self.assertEqual(licenses.licenses_in(text), want, text)

    def test_allowed(self):
        for text in (APACHE, MIT, ISC, BSD2, BSD3):
            self.assertEqual(list(self.module({"LICENSE": text}).problems()), [], text)

    def test_not_allowed(self):
        for text in (GPL, MPL, MIT + "\nCommons Clause", BSD2 + "\nAll advertising materials", "Do what you want."):
            self.assertEqual(len(list(self.module({"LICENSE.md": text}).problems())), 1, text)

    def test_the_exception_is_for_river_alone(self):
        for path, count in (
            ("github.com/riverqueue/river", 0),
            ("github.com/riverqueue/river/rivertype", 0),
            ("github.com/riverqueue/riverpro", 1),
            ("example.com/river", 1),
        ):
            self.assertEqual(len(list(self.module({"LICENSE": MPL}, path).problems())), count, path)
        self.assertEqual(len(list(self.module({"LICENSE": GPL}, "github.com/riverqueue/river").problems())), 1)

    def test_missing_and_replaced(self):
        self.assertIn("no license file", next(self.module({"license.go": MIT}).problems()))
        self.assertIn("replaced", next(self.module({"LICENSE": MIT}, replaced=True).problems()))

    def test_a_license_next_to_an_imported_package_counts(self):
        files = {"LICENSE": MIT, "a/b/x.go": "", "a/COPYING": GPL, "other/LICENSE": GPL}
        self.assertEqual(list(self.module(files).problems()), [])
        found = list(self.module(files, packages=["a/b"]).problems())
        self.assertEqual(found, ["example.com/a v1.0.0: the license GPL in a/COPYING is not allowed"])

    def test_report(self):
        text = licenses.report([
            self.module({"LICENSE": APACHE, "NOTICE": "Copyright of A"}),
            self.module({"LICENSE": MPL}, "github.com/riverqueue/River"),
        ])
        self.assertIn("- example.com/a v1.0.0: Apache-2.0\n", text)
        self.assertIn("--- NOTICE\n\nCopyright of A\n", text)
        self.assertIn("- github.com/riverqueue/River v1.0.0\n"
                      "  https://proxy.golang.org/github.com/riverqueue/!river/@v/v1.0.0.zip\n", text)


if __name__ == "__main__":
    unittest.main()
