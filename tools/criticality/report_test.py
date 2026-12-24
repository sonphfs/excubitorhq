#!/usr/bin/env python3
# SPDX-License-Identifier: Apache-2.0
"""Tests of report.py."""

import contextlib
import io
import json
import pathlib
import tempfile
import unittest

import report

# What the tools said about this repository on 2026-12-24.
TOOL = {
    "default_score": "0.12656",
    "legacy": {"closed_issues_count": 0, "commit_frequency": 2.15, "contributor_count": 1, "created_since": 0,
               "github_mention_count": 0, "issue_comment_frequency": 0, "org_count": 0, "recent_release_count": 0,
               "updated_issues_count": 0, "updated_since": 0},
    "repo": {"url": "https://github.com/sonphfs/excubitorhq"},
}
ISSUES = {"updated": 114, "closed": 113, "comments": 3}
SCORECARD = {
    "date": "2026-12-24T17:15:04Z", "score": 6.9, "repo": {"commit": "fcfc19d"}, "scorecard": {"version": "v5.7.0"},
    "checks": [{"name": "SAST", "score": 10, "reason": "b"}, {"name": "Branch-Protection", "score": 3, "reason": "a"}],
}


class ReportTest(unittest.TestCase):
    def test_the_script_agrees_with_the_official_tool(self):
        scores = report.result(TOOL, ISSUES, SCORECARD)["scores"]
        self.assertEqual(scores["criticality_score"], 0.12656)
        self.assertEqual(scores["go_tool"], 0.12656)

    def test_only_go_full_counts_issues(self):
        new = report.result(TOOL, ISSUES, SCORECARD)
        self.assertGreater(new["scores"]["go_full"], new["scores"]["go_tool"])
        self.assertEqual(new["signals_of_criticality_score"]["closed_issues_count"], 0)
        none = {"updated": 0, "closed": 0, "comments": 0}
        self.assertEqual(report.result(TOOL, none, SCORECARD)["scores"]["go_full"], new["scores"]["go_tool"])

    def test_a_new_month_joins_the_table(self):
        with tempfile.TemporaryDirectory() as directory:
            raw, metrics = pathlib.Path(directory, "raw"), pathlib.Path(directory, "metrics")
            raw.mkdir()
            for date in ("2027-01-01T04:20:00Z", "2026-12-24T17:15:04Z"):
                for name, content in (("criticality", TOOL), ("issues", ISSUES), ("scorecard", dict(SCORECARD, date=date))):
                    (raw / f"{name}.json").write_text(json.dumps(content))
                with contextlib.redirect_stdout(io.StringIO()):
                    report.main(raw, metrics)
            lines = (metrics / "scores.csv").read_text().splitlines()
            self.assertEqual(lines[0], "month,criticality_score,go_tool,go_full,scorecard")
            self.assertEqual([line[:7] for line in lines[1:]], ["2026-12", "2027-01"])
            checks = json.loads((metrics / "2026-12.json").read_text())["scorecard_checks"]
            self.assertEqual(checks["Branch-Protection"], {"score": 3, "reason": "a"})


if __name__ == "__main__":
    unittest.main()
