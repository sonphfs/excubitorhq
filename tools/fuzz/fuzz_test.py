# SPDX-License-Identifier: Apache-2.0
import json
import pathlib
import tempfile
import types
import unittest

import fuzz


class Fuzz(unittest.TestCase):
    def setUp(self):
        directory = tempfile.TemporaryDirectory()
        self.addCleanup(directory.cleanup)
        self.root = pathlib.Path(directory.name)

    def write(self, path, text):
        file = self.root / path
        file.parent.mkdir(parents=True, exist_ok=True)
        file.write_text(text, encoding="utf-8")
        return file

    def test_targets(self):
        self.write("a/b/x_test.go", "func FuzzB(f *testing.F) {}\nfunc TestX(t *testing.T) {}\nfunc FuzzA(f *testing.F) { x(f) }\n")
        self.write("a/x.go", "func FuzzNoTest(f *testing.F) {}\n")
        self.write("a/testdata/x_test.go", "func FuzzSample(f *testing.F) {}\n")
        self.assertEqual(fuzz.targets(self.root), {"FuzzA": "./a/b", "FuzzB": "./a/b"})
        self.write("c/x_test.go", "func FuzzA(f *testing.F) {}\n")
        with self.assertRaises(SystemExit):
            fuzz.targets(self.root)

    def test_the_repository_has_targets(self):
        found = fuzz.targets()
        for name in ("FuzzGeneric", "FuzzAlertmanager", "FuzzGrafana", "FuzzExpression", "FuzzWork", "FuzzCondition"):
            self.assertEqual(found.get(name), "./internal/expr")

    def test_report(self):
        self.write("a/testdata/fuzz/FuzzA/0123", 'go test fuzz v1\n[]byte("``` @somebody")\n')
        output = "--- FAIL: FuzzA\n    Failing input written to testdata/fuzz/FuzzA/0123\n    To re-run: x\n"
        got = fuzz.report("FuzzA", "./a", output, self.root)
        self.assertIn("Save this input as `a/testdata/fuzz/FuzzA/0123`", got)
        self.assertIn("````text\ngo test fuzz v1\n[]byte(\"``` @somebody\")\n````", got)
        self.assertIn("go test -run '^FuzzA$/^0123$' ./a", got)
        self.assertIn("```text\nout of memory\n```", fuzz.report("FuzzA", "./a", "out of memory", self.root))

    def test_one_issue_for_each_target(self):
        path = self.write("report.md", "It failed.")
        for known, want in (
            ([], ["issue", "create", "--title", "Fuzzing: FuzzA fails", "--body-file", "-"]),
            ([{"number": 7, "title": "Fuzzing: FuzzA fails"}], ["issue", "comment", "7", "--body-file", "-"]),
            ([{"number": 8, "title": "Fuzzing: FuzzA fails sometimes"}], ["issue", "create", "--title", "Fuzzing: FuzzA fails", "--body-file", "-"]),
        ):
            calls = []

            def call(command, **options):
                calls.append((command[1:], options["input"]))
                return types.SimpleNamespace(stdout=json.dumps(known))

            fuzz.issue("FuzzA", path, call)
            self.assertEqual(calls[-1][0], want)
            self.assertTrue(calls[-1][1].startswith("It failed."))


if __name__ == "__main__":
    unittest.main()
