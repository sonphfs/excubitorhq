# Measured scores

This directory holds the OpenSSF scores of this repository, measured once a month by [metrics.yml](../../.github/workflows/metrics.yml) (backlog tasks EXC-145 and EXC-951). They are measurements, not targets; the targets and what the scores mean are in [docs/openssf.md](../openssf.md).

| File | Content |
| --- | --- |
| [scores.csv](scores.csv) | One line for each month |
| `<month>.json`, such as [2026-12.json](2026-12.json) | The scores, the raw signals, every Scorecard check with its reason, and the measured commit |

## Columns of scores.csv

| Column | Meaning |
| --- | --- |
| `criticality_score` | What the official tool reports (v2.0.4, without the deps.dev signal) |
| `go_tool` | The project's own calculation from the same signals. A difference from the column before it must be investigated |
| `go_full` | The same formula with the issues counted through the GitHub API |
| `scorecard` | The total of Scorecard, from 0 to 10. A single check with -1 could not be measured |

## The tool reports 0 for the issue signals

Confirmed on 2026-12-24 (EXC-146). The official tool returned 0 for `updated_issues_count`, `closed_issues_count` and `issue_comment_frequency`. At the same time the GitHub API listed 114 issues and pull requests updated in the last 90 days, 113 of them closed. The tool reads the count from the link to the last page, which this API no longer sends. So `go_tool` stays the measure of the project.

## Each month

1. The workflow runs on the first day of the month and pushes the branch `metrics/<month>`. It can also be started by hand.
2. Open the pull request with the link in the summary of the run. The workflow does not open it, because the required checks do not start for a pull request that a workflow opens.
3. If `criticality_score` and `go_tool` differ, find out why before merging.

A month that is measured again replaces its file. The numbers are never edited by hand.
