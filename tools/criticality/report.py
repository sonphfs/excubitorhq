#!/usr/bin/env python3
# SPDX-License-Identifier: Apache-2.0
"""Turn the raw output of the monthly measurement into a result file.

Used by .github/workflows/metrics.yml (backlog task EXC-145):

  report.py <directory with the raw output>

The directory holds criticality.json and scorecard.json, as the two tools
wrote them, and issues.json with the counts of updated issues, closed issues
and comments of the last 90 days. The result is docs/metrics/<month>.json and
a new docs/metrics/scores.csv. Numbers are recorded as measured.
"""

import csv
import io
import json
import pathlib
import sys

import criticality

METRICS = pathlib.Path(__file__).resolve().parent.parent.parent / "docs" / "metrics"
COLUMNS = ("criticality_score", "go_tool", "go_full", "scorecard")


def result(tool, issues, scorecard):
    """Return the content of the result file of one month."""
    signals = {name: tool["legacy"][name] for name, *_ in criticality.PARAMS}
    full = dict(signals, updated_issues_count=issues["updated"], closed_issues_count=issues["closed"],
                issue_comment_frequency=issues["comments"] / issues["updated"] if issues["updated"] else 0)
    return {
        "measured_at": scorecard["date"],
        "repository": tool["repo"]["url"],
        "commit": scorecard["repo"]["commit"],
        "scores": {
            "criticality_score": float(tool["default_score"]),
            "go_tool": round(criticality.score_go_tool(signals), 5),
            "go_full": round(criticality.score_go(full), 5),
            "scorecard": scorecard["score"],
        },
        "signals_of_criticality_score": signals,
        "issues_counted_with_the_api": issues,
        "scorecard_version": scorecard["scorecard"]["version"],
        "scorecard_checks": {check["name"]: {"score": check["score"], "reason": check["reason"]}
                             for check in sorted(scorecard["checks"], key=lambda check: check["name"])},
    }


def table(results):
    """Return scores.csv for a dictionary from months to results."""
    out = io.StringIO()
    writer = csv.writer(out, lineterminator="\n")
    writer.writerow(("month", *COLUMNS))
    for month in sorted(results):
        writer.writerow((month, *(results[month]["scores"][column] for column in COLUMNS)))
    return out.getvalue()


def main(raw, metrics=METRICS):
    def read(path):
        return json.loads(path.read_text(encoding="utf-8"))

    raw = pathlib.Path(raw)
    new = result(*(read(raw / name) for name in ("criticality.json", "issues.json", "scorecard.json")))
    metrics.mkdir(parents=True, exist_ok=True)
    path = metrics / f"{new['measured_at'][:7]}.json"
    path.write_text(json.dumps(new, indent=2) + "\n", encoding="utf-8")
    results = {file.stem: read(file) for file in metrics.glob("????-??.json")}
    (metrics / "scores.csv").write_text(table(results), encoding="utf-8")
    print(path.read_text(encoding="utf-8"))


if __name__ == "__main__":
    if len(sys.argv) != 2:
        sys.exit(__doc__)
    main(sys.argv[1])
