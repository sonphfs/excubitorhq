# Maintained-repository plan and the OpenSSF criticality score

This page explains how the project measures whether it is a maintained repository, and what it would take to reach an OpenSSF criticality score of 0.4.

**A score of 0.4 is a target. It has not been reached and may never be.** The first measurement, of December 2026, is 0.127; measurements are in [docs/metrics](metrics/README.md). Every score on this page is either a published score of another project or a number computed by [tools/criticality/criticality.py](../tools/criticality/criticality.py) from stated assumptions.

Dates, milestones and the short version of the targets are in [ROADMAP.md](../ROADMAP.md#project-health-targets). Task codes such as EXC-070 refer to the [backlog](backlog.md).

## Summary

- The criticality score is a number from 0 to 1 computed from 10 activity signals of a repository. It measures activity and reach, not code quality.
- No official score is published any more. The public infrastructure stopped in May 2026, so the project must run the tool itself and publish the result.
- The tool that exists today appears to score about 0.09 lower than the formula on paper. The project targets 0.4 on the lower measure, called `go_tool` on this page.
- One engineer working alone cannot reach 0.4. The ceiling is 0.32 on `go_tool`, even after 10 years.
- With base staffing (1 engineer) the plan sets no date for 0.4.
- The conditional target is `go_tool` at or above 0.4 by the end of Q1 2029. It needs 2 full-time engineers, 2 maintainers, alpha on its target date, and community growth that the project does not control.
- The earliest realistic month in the research is month 12 after the first commit, and only with about 20 to 30 contributors from 4 organizations. The plan's own target is later because outside contributions are not expected before alpha.

## What the score is

The OpenSSF Criticality Score ranks open-source repositories by how much activity and dependence they show. It uses an algorithm by Rob Pike, implemented in the tool as `weighted_arithmetic_mean`.

### Formula

```
score = ( sum over i of  a_i * ln(1 + min(S_i, T_i)) / ln(1 + T_i) )  /  ( sum over i of a_i )
```

`S_i` is the value of signal `i`, `T_i` is its threshold and `a_i` is its weight. A signal above its threshold counts as the threshold. For a signal marked `smaller_is_better` (only `updated_since`), `S_i` is replaced by `T_i - S_i` before the logarithm. The total weight is 10.5.

### Signals, weights and thresholds

The default configuration of the Go v2 tool is `config/scorer/original_pike.yml`, which has the same content as `internal/scorer/default_config.yml`.

| Signal (v2 field name) | Weight | Threshold | Definition in the collector source | Window |
| --- | ---: | ---: | --- | --- |
| `legacy.created_since` | 1 | 120 | Months (30 days, rounded down) since the first commit, or since the repository was created if that is earlier | Whole history |
| `legacy.updated_since` | 1, inverted | 120 | Months since the latest commit on the default branch | Now |
| `legacy.contributor_count` | 2 | 5000 | Contributors with a commit, including anonymous ones | Whole history |
| `legacy.org_count` | 1 | 10 | Distinct values of the Company field on the GitHub profiles of the top 15 contributors, bots excluded. Values are lowercased and stripped of "inc.", "llc", "@" and spaces | Whole history |
| `legacy.commit_frequency` | 1 | 1000 | Commits on the default branch in 365 days, divided by 52 | 365 days |
| `legacy.recent_release_count` | 0.5 | 26 | GitHub Releases created in 365 days. If that is 0, it is estimated from the number of tags | 365 days |
| `legacy.updated_issues_count` | 0.5 | 5000 | Issues with an update. The GitHub issue API includes pull requests | 90 days |
| `legacy.closed_issues_count` | 0.5 | 5000 | As above, closed only | 90 days |
| `legacy.issue_comment_frequency` | 1 | 15 | Issue comments divided by `updated_issues_count` | 90 days |
| `legacy.github_mention_count` | 2 | 500000 | Total results of a GitHub commit search for the string `"owner/name"` | All of GitHub |

Stars are not in the formula.

An alternative configuration, `config/scorer/pike_depsdev.yml`, adds `depsdev.dependent_count` (weight 4, threshold 200000) and lowers the mention weight to 1. It is not the default and needs BigQuery data that has been removed, so the project does not use it.

### Three ways to compute it

The same signals give three different numbers. This page reports the first two.

| Name | What it is | Used for |
| --- | --- | --- |
| `go_full` | The Go v2 formula with all 10 signals | The value on paper. Reported next to the target |
| `go_tool` | The Go v2 formula with the 3 issue signals at 0 | **The project's measure.** It matches the scores published on 2025-07-25 |
| `py_legacy` | The old Python tool (tag `v1.0.8`): `updated_since` has weight -1 and the total weight is 8.5 | Comparison only. The tool's README still shows this variant |

The difference between `go_full` and `go_tool` comes from how the collector counts issues. It requests one item per page and reads the number of the last page. The GitHub issue list API now uses cursor pagination and no longer returns a last-page link (observed on 2026-12-23), so the count is 0 for any repository with 2 or more issues. In the data published on 2025-07-25, 585,597 of 585,601 repositories have `updated_issues_count` at 0 or 1.

The consequence is that the 3 issue signals (weight 2 of 10.5) add nothing but stay in the denominator. The highest score the tool can give is then 0.81. This was first inferred from the source code, the API headers and the published data, and confirmed on 2026-12-24 by running the binary (EXC-146): see [measured scores](metrics/README.md#the-tool-reports-0-for-the-issue-signals).

The formula itself is verified: the script reproduces the published score of 7 out of 7 checked repositories to 5 decimal places. The README example of 0.99107 for Kubernetes is the old Python result; the Go formula gives 0.89753 for the same signals.

### State of the scoring project itself

- The README describes the project as Beta, maintained by the OpenSSF Vulnerability Disclosures working group.
- The public infrastructure stopped in May 2026. The last successful run was in July 2025. The Google Cloud Storage and BigQuery data has been gone since August 2026 ([issue 833](https://github.com/ossf/criticality_score/issues/833)).
- The last published data set is `data/20250725_all.csv.gz` with 585,601 repositories. The enumeration tool only lists repositories above a minimum number of stars; its README gives 20 as the lowest practical value.
- In that data set, 57,254 repositories (9.8%) score 0.4 or more. The median is 0.248.
- Of the 8,960 repositories aged 12 months or less, 130 (1.5%) reach 0.4. Their medians are 40 contributors, 5 organizations, 15.3 commits a week, 20 releases, 92 mentions and 1,778 stars.

## Current state

The repository was created on 2026-12-24. It holds design documents only.

| Item | State on 2026-12-24 |
| --- | --- |
| Code | None |
| Releases and tags | None |
| Public home (`<org>/<repo>`) | `sonphfs/excubitorhq` for now. The final name is not decided |
| Maintainers | (to be added) |
| Criticality score | Not measured |
| Scorecard result | 6.3 out of 10, measured by the workflow on 2026-12-24 at commit `b258edd` with Scorecard v5.7.0 |
| Best Practices badge | Not registered (EXC-071) |

For orientation, the script gives a brand-new repository with one contributor and a commit today a score of 0.112, or 0.140 when the contributor's Company field is filled in. Almost all of that is the 0.095 that any repository gets for a commit today. This is a computed value for a hypothetical repository, not a measurement of this one.

The quarterly targets below assume a first commit on 2027-01-04. The repository's actual first commit is earlier, on 2026-12-24. The `created_since` signal counts whole 30-day months, so the difference is at most one month, and it is small next to the other assumptions.

## Scenarios from the research

All signal values in this section are assumptions chosen by the research, not forecasts. The scores are computed by the script. Bold marks 0.4 or more.

### Three activity levels

"Low" is one engineer with a very small community. "Medium" is one engineer with steady outside contributions. "High" is 2 to 3 maintainers with a strong community. The commits-a-week column is what the tool would measure (commits in 365 days divided by 52), so at month 6 it is half the real pace.

| Month | Level | Contributors | Orgs | Commits/week | Releases | Issues updated / closed (90 days) | Comments/issue | Mentions | `go_full` | `go_tool` |
| ---: | --- | ---: | ---: | ---: | ---: | --- | ---: | ---: | ---: | ---: |
| 6 | Low | 3 | 1 | 3 | 3 | 20 / 15 | 1.0 | 1 | 0.298 | 0.242 |
| 12 | Low | 5 | 1 | 5 | 6 | 30 / 22 | 1.0 | 3 | 0.347 | 0.287 |
| 24 | Low | 8 | 2 | 4 | 6 | 40 / 30 | 1.0 | 8 | 0.398 | 0.334 |
| 36 | Low | 12 | 2 | 3 | 6 | 50 / 38 | 1.0 | 15 | **0.422** | 0.355 |
| 6 | Medium | 10 | 2 | 6 | 7 | 80 / 60 | 2.0 | 5 | 0.399 | 0.314 |
| 12 | Medium | 25 | 4 | 12 | 14 | 150 / 120 | 2.0 | 20 | **0.494** | **0.402** |
| 24 | Medium | 50 | 5 | 10 | 14 | 250 / 200 | 2.5 | 80 | **0.558** | **0.454** |
| 36 | Medium | 80 | 6 | 10 | 14 | 350 / 280 | 2.5 | 200 | **0.599** | **0.492** |
| 6 | High | 25 | 4 | 12.5 | 13 | 250 / 200 | 3.0 | 20 | **0.497** | 0.389 |
| 12 | High | 60 | 6 | 25 | 26 | 500 / 420 | 3.0 | 100 | **0.591** | **0.475** |
| 24 | High | 130 | 8 | 20 | 26 | 900 / 750 | 3.0 | 500 | **0.658** | **0.535** |
| 36 | High | 220 | 9 | 20 | 26 | 1200 / 1000 | 3.0 | 1500 | **0.701** | **0.575** |

First month that reaches 0.4, with linear interpolation between the points above:

| Level | `go_full` | `go_tool` |
| --- | --- | --- |
| Low | Month 26 | Not reached within 60 months |
| Medium | Month 7 | Month 12 |
| High | Month 4 | Month 7 |

### The ceiling for one engineer alone

One contributor, one organization, no mentions, 15 commits a week and 26 releases a year:

| Repository age | `go_full` | `go_tool` |
| ---: | ---: | ---: |
| 12 months | 0.368 | 0.275 |
| 36 months | 0.389 | 0.296 |
| 120 months | 0.412 | 0.319 |

A single engineer does not reach 0.4 on `go_tool` at any age. The three signals that decide the result are contributors, organizations and mentions.

### Minimum combinations that reach 0.4

Each row assumes 150 issues updated and 120 closed in 90 days, with 2 comments an issue.

| Point in time | Contributors | Orgs | Commits/week (over 365 days) | Releases in 365 days | Mentions | `go_tool` | `go_full` |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Month 6 | 30 | 5 | 6 | 13 | 60 | 0.406 | 0.499 |
| Month 9 | 22 | 4 | 9 | 20 | 35 | 0.403 | 0.495 |
| Month 12, minimum | 20 | 4 | 12 | 26 | 25 | 0.408 | 0.501 |
| Month 12, with a margin | 30 | 4 | 12 | 26 | 40 | 0.424 | 0.516 |
| Month 18 | 18 | 3 | 10 | 26 | 25 | 0.403 | 0.495 |
| Month 24 | 15 | 3 | 10 | 26 | 20 | 0.401 | 0.494 |

The project's release schedule allows at most 24 releases in the first year. With 24 releases the month-12 minimum gives 0.407 instead of 0.408.

## Quarterly targets

The plan sets a target only for the 2-engineer scenario, and only under conditions. For base staffing it sets none.

### Prerequisites

| Condition | Level needed | Due | With 1 engineer |
| --- | --- | --- | --- |
| Full-time engineers | At least 2, from 2027-04-05 | 2027-04-05 | Not met. The plan sets no date for 0.4 |
| Maintainers with review rights | At least 2 | Before beta | None yet. They must be recruited from contributors or partners (EXC-442) |
| Organizations among the top 15 contributors | At least 4, with the Company field filled in | Fourth quarter after alpha | Outside the project's control |
| Something that runs, so outsiders can contribute | Alpha with presets and the notifier skeleton | As early as possible | 2028-08-15 (target date) |
| Mentions from other repositories | As in the table below | Each quarter | Outside the project's control |
| Distribution paths that contain `<org>/<repo>` | Image `ghcr.io/<org>/<repo>`, Go module, OCI chart | Before the first code commit | Depends on the open naming decision |
| No inflated signals | Written in [GOVERNANCE.md](../GOVERNANCE.md) | M0 | Achievable |

No second or third engineer has been hired. 2027-04-05 is an assumed start date.

### How to read the tables

- Months are counted the way the tool rounds them, from an assumed first commit on 2027-01-04.
- Before alpha no outside contributor is counted, except at most one person who fixes documentation or the Opsgenie export tool.
- After alpha, targets are tied to **the number of quarters after alpha**, not to calendar dates. If alpha slips, the whole table slips with it.
- The release column is the number of scheduled release trains minus one sixth, on the assumption that some trains have no change to ship. It is not a quota.
- Commits a week is an assumed activity level (8 with 1 engineer, 12 with 2). It is not a quota either.

### Table A: conditional target (2 engineers)

Conditions: 2 full-time engineers from 2027-04-05; at least 2 maintainers; alpha on its target date of 2028-02-01; contributors, organizations and mentions growing exactly as shown. The last three are outside the project's control.

| End of quarter | Quarters after alpha | Month | Contributors | Orgs | Commits/week | Releases in 365 days | Issues updated / closed (90 days) | Comments/issue | Mentions | `go_full` | `go_tool` |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | --- | ---: | ---: | ---: | ---: |
| Q1 2027 | 0 | 2 | 1 | 1 | 1.9 | 2 | 20 / 12 | 1 | 0 | 0.246 | 0.191 |
| Q2 2027 | 0 | 5 | 2 | 1 | 4.8 | 7 | 30 / 20 | 1 | 1 | 0.307 | 0.247 |
| Q3 2027 | 0 | 8 | 3 | 1 | 7.9 | 13 | 40 / 28 | 1 | 1 | 0.339 | 0.276 |
| Q4 2027 | 0 | 11 | 3 | 1 | 10.9 | 18 | 50 / 36 | 1 | 1 | 0.356 | 0.290 |
| Q1 2028 | 0 | 15 | 3 | 1 | 12 | 21 | 50 / 36 | 1 | 1 | 0.365 | 0.299 |
| Q2 2028 | 1 | 18 | 8 | 2 | 12 | 21 | 80 / 60 | 2 | 3 | 0.432 | 0.347 |
| Q3 2028 | 2 | 21 | 14 | 3 | 12 | 21 | 120 / 95 | 2 | 8 | 0.474 | 0.384 |
| Q4 2028 | 3 | 24 | 20 | 3 | 12 | 21 | 150 / 120 | 2 | 15 | 0.495 | **0.403** |
| Q1 2029 | 4 | 27 | 25 | 4 | 12 | 21 | 150 / 120 | 2 | 25 | 0.518 | **0.426** |
| Q2 2029 | 5 | 30 | 30 | 4 | 12 | 21 | 200 / 160 | 2.5 | 35 | 0.537 | **0.436** |
| Q3 2029 | 6 | 33 | 35 | 4 | 12 | 21 | 200 / 160 | 2.5 | 45 | 0.546 | **0.445** |
| Q4 2029 | 7 | 36 | 40 | 5 | 12 | 21 | 250 / 200 | 2.5 | 60 | 0.564 | **0.461** |
| Q1 2030 | 8 | 39 | 45 | 5 | 12 | 21 | 250 / 200 | 2.5 | 80 | 0.573 | **0.469** |

The published target is **`go_tool` at or above 0.4 by the end of Q1 2029**, the fourth quarter after alpha, with a target score of 0.426. Q4 2028 reaches 0.403, which is too close to the threshold to use. With 3 engineers (alpha on 2027-11-23) and the same signal table, the matching quarter is Q4 2028.

### Table B: tracking only (1 engineer, moderate community)

Alpha on 2028-08-15. This table is more optimistic than the research's low level. It is not a published target.

| End of quarter | Quarters after alpha | Month | Contributors | Orgs | Commits/week | Releases in 365 days | Issues updated / closed (90 days) | Comments/issue | Mentions | `go_full` | `go_tool` |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | --- | ---: | ---: | ---: | ---: |
| Q1 2027 | 0 | 2 | 1 | 1 | 1.9 | 2 | 20 / 12 | 1 | 0 | 0.246 | 0.191 |
| Q2 2027 | 0 | 5 | 1 | 1 | 3.9 | 7 | 30 / 20 | 1 | 1 | 0.296 | 0.236 |
| Q3 2027 | 0 | 8 | 2 | 1 | 5.9 | 13 | 40 / 28 | 1 | 1 | 0.329 | 0.266 |
| Q4 2027 | 0 | 11 | 2 | 1 | 7.9 | 18 | 50 / 36 | 1 | 1 | 0.345 | 0.279 |
| Q1 2028 | 0 | 15 | 2 | 1 | 8 | 21 | 50 / 36 | 1 | 1 | 0.353 | 0.287 |
| Q2 2028 | 0 | 18 | 2 | 1 | 8 | 21 | 50 / 36 | 1 | 1 | 0.357 | 0.291 |
| Q3 2028 | 0 | 21 | 2 | 1 | 8 | 21 | 50 / 36 | 1 | 1 | 0.360 | 0.294 |
| Q4 2028 | 1 | 24 | 3 | 1 | 8 | 21 | 30 / 22 | 1 | 2 | 0.369 | 0.309 |
| Q1 2029 | 2 | 27 | 4 | 1 | 8 | 21 | 40 / 30 | 1.5 | 3 | 0.391 | 0.320 |
| Q2 2029 | 3 | 30 | 5 | 2 | 8 | 21 | 40 / 30 | 1.5 | 4 | 0.417 | 0.345 |
| Q3 2029 | 4 | 33 | 6 | 2 | 8 | 21 | 60 / 45 | 1.5 | 6 | 0.431 | 0.356 |
| Q4 2029 | 5 | 36 | 8 | 2 | 8 | 21 | 60 / 45 | 1.5 | 8 | 0.442 | 0.367 |
| Q1 2030 | 6 | 39 | 9 | 2 | 8 | 21 | 80 / 60 | 2 | 10 | 0.459 | 0.373 |
| Q2 2030 | 7 | 42 | 10 | 2 | 8 | 21 | 80 / 60 | 2 | 12 | 0.465 | 0.379 |
| Q3 2030 | 8 | 45 | 12 | 3 | 8 | 21 | 80 / 60 | 2 | 15 | 0.484 | 0.399 |
| Q4 2030 | 9 | 48 | 14 | 3 | 8 | 22 | 100 / 80 | 2 | 18 | 0.495 | **0.406** |
| Q1 2031 | 10 | 51 | 16 | 3 | 8 | 21 | 100 / 80 | 2 | 22 | 0.501 | **0.413** |
| Q2 2031 | 11 | 54 | 18 | 3 | 8 | 21 | 120 / 100 | 2 | 26 | 0.509 | **0.419** |
| Q3 2031 | 12 | 57 | 20 | 3 | 8 | 21 | 120 / 100 | 2 | 30 | 0.514 | **0.424** |

In this table `go_tool` passes 0.4 only in Q4 2030, and only with 14 contributors from 3 organizations. The research does not support that expectation for one engineer.

### Base staffing: no date

For one engineer the plan uses the "Low" rows of [Three activity levels](#three-activity-levels): 0.287 at month 12, 0.334 at month 24 and 0.355 at month 36. The score does not reach 0.4. If no community forms, it stays below 0.32.

### What can move these numbers

- **Pre-release flag.** Preview, alpha and beta releases carry the GitHub pre-release flag, because that is the honest label. It is not verified whether the collector counts such releases (EXC-112). If it does not, the release signal is 0 until v0.4.0 and the conditional target moves to about Q1 2030. The flag stays either way.
- **Issue signals.** EXC-146 confirmed that the tool does not count issues, so the measure and the table stand. If a later version of the tool counts them, both are revised.
- **The threshold itself.** It is not verified which program sets 0.4, or whether it accepts a self-run score. This is an open question for the project owner.

## What the project controls

Three signals are fully in the project's hands, one only needs time, and three are partly controllable. The remaining three carry 5 of the 10.5 weight points and are not in the project's control.

| Signal | Weight | Score gained at example levels (already divided by 10.5) | Control | What the project does |
| --- | ---: | --- | --- | --- |
| `updated_since` | 1 | +0.095 for a commit today | Full | Works steadily. No special measure |
| `commit_frequency` | 1 | 3 a week +0.019; 10 a week +0.033; 20 a week +0.042 | Full | Small pull requests because they are easier to review, squash-merged. No target for the number of commits or pull requests |
| `recent_release_count` | 0.5 | 6 releases +0.028; 12 +0.037; 26 +0.048 (the cap) | Full | A release train every two weeks. No release when nothing changed |
| `created_since` | 1 | 6 months +0.039; 12 months +0.051; 24 months +0.064 | Waiting only | The clock runs from the first commit |
| `updated_issues_count`, `closed_issues_count` | 0.5 each | Each: 150 issues +0.028; 500 issues +0.035 | Partial | First response within 2 working days; close what is resolved. Counted in `go_full` only |
| `issue_comment_frequency` | 1 | 2 comments an issue +0.038; 4 comments +0.055 | Partial | As above |
| `contributor_count` | 2 | 5 people +0.040; 20 people +0.068; 50 people +0.088 | Not direct | Open `good first issue` items from alpha (EXC-282); guides for writing presets and notifiers; design partners |
| `org_count` | 1 | 1 organization +0.028; 3 +0.055; 5 +0.071 | None | Ask contributors to fill in the Company field ([CONTRIBUTING.md](../CONTRIBUTING.md), EXC-019); English documents; invite partner teams to contribute under their organization's name |
| `github_mention_count` | 2 | 5 mentions +0.026; 20 +0.044; 100 +0.067 | None | Installation guide with version-pinned images and a Renovate example (EXC-256); `ADOPTERS.md` (EXC-446) |

Two points about sensitivity:

- Stopping commits is barely penalised by `updated_since`: 12 silent months cost 0.002. The real loss comes later, when `commit_frequency` and `recent_release_count` fall to 0 after 365 days. That takes the month-12 profile with a margin from 0.424 to 0.339.
- The repository name and distribution paths affect mentions. A user who deploys `ghcr.io/<org>/<repo>`, imports the Go module or installs the chart gets Renovate or Dependabot commits that contain the string `<org>/<repo>`. It is not verified whether the commit search also counts commits inside the repository itself.

**The project does not inflate signals.** No empty releases, no pull requests split to raise counts, and no quota for commits or pull requests.

## How the project measures

Scores are measured by the project, published with the raw signals, and never stated without a date and a method.

| What | How often | Where | Task |
| --- | --- | --- | --- |
| `criticality_score` and Scorecard, with raw signals | Monthly | `docs/metrics/` | EXC-145, EXC-951 |
| `criticality.py` on the same signals, for `go_full` and `go_tool` | Monthly | `docs/metrics/` | EXC-145 |
| One run of the real binary to check the issue-signal inference | Once, done on 2026-12-24 | `docs/metrics/` | EXC-146 |
| Check whether pre-releases are counted | Once | `docs/versioning.md` | EXC-112 |
| Scorecard | Weekly and on every push to `main` | Security tab; public result once the repository is public | EXC-070 |
| Report comparing targets with measurements | Quarterly, in the first week of the next quarter. First report: first week of April 2027 | `docs/metrics/` | EXC-953 |

If the tool and the script disagree, the difference is recorded and investigated.

### Running the official tool

The commands below are from the tool's README. `-depsdev-disable` skips the deps.dev signal, which needs Google Cloud access.

```shell
go install github.com/ossf/criticality_score/v2/cmd/criticality_score@latest

export GITHUB_TOKEN=...   # a GitHub token is required

criticality_score -depsdev-disable https://github.com/<org>/<repo>
```

The tool prints each `legacy.*` signal and a `default_score` line. `-format` selects `text`, `json` or `csv`. `@latest` is fine on a workstation. The monthly workflow (EXC-145) must install a fixed version instead, because the Scorecard Pinned-Dependencies check counts `go install ...@latest` in CI as unpinned.

### Running the project's script

```shell
python3 tools/criticality/criticality.py
```

The script needs only the Python standard library and makes no network calls. It prints the validation against published scores and every scenario table on this page. See [tools/criticality/README.md](../tools/criticality/README.md).

### Scorecard workflow

[.github/workflows/scorecard.yml](../.github/workflows/scorecard.yml) runs Scorecard weekly and on every push to `main`. It first ran on 2026-12-24. Every action in it is pinned to a full commit SHA; the tags were resolved on 2026-12-24:

| Action | Version | Commit SHA |
| --- | --- | --- |
| `actions/checkout` | v7.0.1 | `3d3c42e5aac5ba805825da76410c181273ba90b1` |
| `ossf/scorecard-action` | v2.6.0 | `23f22cd43608bae7a1f1fa2603d7314dee9538a5` |
| `actions/upload-artifact` | v7.0.2 | `cf430e030ddbb5b0abf93d22962f4752f3646cd9` |
| `github/codeql-action/upload-sarif` | v4.39.7 | `536ab0cf61cdc964bbc218ac93b5274e7c297b2c` |

[.github/dependabot.yml](../.github/dependabot.yml) keeps these pins up to date. It covers only GitHub Actions for now; Go modules, Docker and npm are added when those files exist (EXC-072).

### CodeQL workflow

[.github/workflows/codeql.yml](../.github/workflows/codeql.yml) runs CodeQL on every pull request, on every push to `main` and weekly. It covers Python and the GitHub Actions workflows, the only code in the repository today; Go and JavaScript are added when that code exists. Its actions are pinned like those of the Scorecard workflow. The dependency review part of EXC-066 is not done yet.

## OpenSSF Scorecard checklist

Scorecard checks a repository's security practices and gives each check a score from 0 to 10. Results are published per check, as measured, not as expected. Nothing below is done until its task is closed.

| Check (risk) | What the check wants | What the project does | Task | Milestone |
| --- | --- | --- | --- | --- |
| Maintained (High) | At least 1 commit a week over the last 90 days. A repository younger than 90 days cannot pass | Keep at least 1 commit a week. **Expect 0 for the first 90 days** | No task; working practice | From M0 |
| Branch-Protection (High) | Tier 1 (3 points): block force push and branch deletion. Tier 2 (6): at least 1 reviewer, pull requests required. Tier 3 (8): at least 1 required status check. Tier 4 (9): 2 reviewers and code owners. Tier 5 (10): dismiss stale approvals, rules apply to admins | Ruleset on `main`: pull requests and status checks required, force push and deletion blocked, **0 approvals** while there is one maintainer. Raised to 1 approval when a second maintainer joins | EXC-062, then EXC-449 | M0, then M1b |
| Code-Review (High) | Looks at about the last 30 commits for an approval or a merger different from the author | Every change goes through a pull request. **Expect a low score** until a second reviewer exists | EXC-442, EXC-449 | M1b |
| Pinned-Dependencies (Medium) | Dependencies in Dockerfiles, shell scripts and workflows pinned by hash. Go modules with a full version count as pinned | Every `uses:` pinned to a commit SHA; tool versions pinned; base image pinned by digest | EXC-060, EXC-063, EXC-250 | M0, M1a |
| Token-Permissions (High) | Read-only `permissions` at workflow level; write permissions declared per job | `permissions` read-only at the top of every workflow | EXC-063 | M0 |
| Dangerous-Workflow (Critical) | No checkout of untrusted code under `pull_request_target`, no script injection from pull request data | `pull_request_target` is not used for build or test | EXC-063 | M0 |
| SAST (Medium) | CodeQL or a similar tool on recent merged pull requests | CodeQL on every pull request | EXC-066 | M0 |
| Vulnerabilities (High) | No unfixed vulnerabilities in OSV | `govulncheck` and osv-scanner on pull requests and daily | EXC-067 | M0 |
| CI-Tests (Low) | Tests pass before a pull request is merged | Required lint, test and build checks on every pull request | EXC-063 | M0 |
| Dependency-Update-Tool (High) | Dependabot or Renovate is configured | Dependabot | EXC-072 | M0 |
| Security-Policy (Medium) | `SECURITY.md` with a reporting URL, a description and words about disclosure and timing | [SECURITY.md](../SECURITY.md) with GitHub Private Vulnerability Reporting as the only channel | EXC-018 | M0 |
| License (Low) | A license file in the repository root, preferably with an SPDX identifier | [LICENSE](../LICENSE) (Apache-2.0) and the `LICENSES/` directory | EXC-016 | M0 |
| Binary-Artifacts (High) | No generated executables in the repository | No binaries or built JavaScript bundles are committed | No task; working practice | From M0 |
| Signed-Releases (High) | Looks at the last 5 releases: a signature file earns 8 points, a `*.intoto.jsonl` file earns 10. It does not verify the signature | cosign keyless signatures and build provenance attached to every release as `*.sigstore.json` and `*.intoto.jsonl` | EXC-081 | M0 |
| SBOM | Listed among the current checks. Scoring criteria not read in detail | SPDX SBOM produced with each release | EXC-080 | M0 |
| Packaging (Medium) | A workflow that publishes a package | Multi-architecture image published to `ghcr.io/<org>/<repo>` | EXC-251 | M1a |
| Fuzzing (Medium) | OSS-Fuzz, ClusterFuzzLite or native fuzz functions (Go fuzzing is supported) | Go fuzz targets for the webhook parsers, with a nightly job. ClusterFuzzLite on pull requests later | EXC-392, EXC-981 | M1b, later |
| CII-Best-Practices (Low) | Gold 10 points, silver 7, passing 5, in progress 2 | Register early for 2 points; reach passing for 5 | EXC-071, EXC-779 | M0, M3 |
| Contributors (Low) | Contributors from at least 3 companies, each with 5 commits, in the last 30 commits | **Not controllable.** Same data source as `org_count` | None | None |
| Webhooks | Listed among the current checks. Scoring criteria not read in detail | Not planned yet | None | None |

Three results are expected to be low and will be reported as they are:

- **Maintained** is 0 for the first 90 days.
- **Code-Review** is low with one maintainer and 0 required approvals.
- **Branch-Protection** scored 3 on 2026-12-24 with a ruleset that requires pull requests and 0 approvals. That is tier 1; tier 2 needs at least 1 reviewer.

### Build provenance

The project claims **SLSA Build L2**, not L3. Releases are built on GitHub Actions and signed with cosign keyless and `actions/attest-build-provenance` (EXC-081). The OpenSSF research first proposed `slsa-github-generator` and Build L3. The plan dropped that: the technology research reports the generator's repository as archived, and the project does not claim a level it cannot show. A guide for verifying release artifacts is task EXC-082.

## OpenSSF Best Practices badge

The passing level requires every MUST criterion to be met. The project registers in M0 (EXC-071), opens one issue for each missing MUST criterion, and completes the passing level in M3 (EXC-779). Passing is also a condition for v1.0.0.

| Group | Main MUST criteria | What the project does | Task |
| --- | --- | --- | --- |
| Basics | The project page says what the software does and how to obtain it, give feedback and contribute; the contribution process has a URL; a FLOSS license in the standard place; basic documentation and documentation of the external interface; HTTPS; a searchable discussion channel; the project is maintained | README, `CONTRIBUTING.md`, `LICENSE`, installation guide, API reference from OpenAPI, GitHub Issues and Discussions | EXC-030, EXC-019, EXC-016, EXC-256, EXC-115, EXC-020, EXC-021 |
| Change control | A public repository with history; interim versions between releases; unique version identifiers; readable release notes for each release, not a raw `git log`; fixed CVEs named | Semantic versioning, git tags, `CHANGELOG.md` | EXC-074, EXC-075 |
| Reporting | A bug-report process with a URL; a response to most bug reports of the last 2 to 12 months; a public archive; a public vulnerability-report process; a response to vulnerability reports within 14 days | Issue forms, `SECURITY.md`, a 14-day response commitment | EXC-020, EXC-018 |
| Quality | An automated build; a public automated test suite and how to run it; a policy to add tests for new features and evidence that it is followed; warnings or a linter enabled and addressed | `Makefile`, `go test` in CI, the test rule in `CONTRIBUTING.md`, golangci-lint | EXC-060, EXC-063, EXC-019, EXC-064 |
| Security | At least one main developer who knows secure design and common errors; only public cryptographic algorithms, none broken; passwords stored as salted iterated hashes; secure random numbers; delivery that resists man-in-the-middle attacks; no public vulnerability of medium or higher severity left open for more than 60 days; no leaked credentials | Argon2id for passwords, releases over HTTPS with signatures, secret scanning | EXC-225, EXC-081, EXC-067 |
| Analysis | At least one static analysis tool applied before each major release; medium and higher findings fixed in a timely way | CodeQL and gosec in CI | EXC-066, EXC-064 |

## Comparison with similar projects

Similar projects score between 0.37 and 0.59 on the official data, and the ones near 0.5 got there with years of history and thousands of mentions.

Official published scores (data of 2025-07-25, Go formula, issue signals at 0):

| Repository | Age (months) | Contributors | Orgs | Commits/week | Releases | Mentions | Stars | Published score |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| target/goalert | 75 | 73 | 5 | 3.65 | 1 | 1,584 | 2,469 | 0.48681 |
| OneUptime/oneuptime | 72 | 124 | 6 | 58.69 | 227 | 341 | 5,887 | 0.55439 |
| keephq/keep | 30 | 133 | 4 | 29.29 | 266 | 13 | 10,572 | 0.46983 |
| grafana/oncall | 38 | 141 | 4 | 11.63 | 81 | 4,264 | 3,786 | 0.54664 |
| Netflix/dispatch | 66 | 84 | 3 | 18.25 | 2 | 1,780 | 5,936 | 0.49844 |
| prometheus/alertmanager | 146 | 383 | 7 | 5.25 | 3 | 9,949 | 7,119 | 0.58505 |
| linkedin/oncall | 100 | 46 | 1 | 0.08 | 5 | 16 | 1,206 | 0.36810 |

Estimates by the script from public GitHub data collected on 2026-12-23. **These are not official scores.** Issue counts come from the Search API, which is not how the tool counts, so they apply to the `go_full` column only.

| Repository | Age (months) | Contributors | Orgs | Commits in 365 days | Releases in 365 days | Issues updated / closed (90 days) | Mentions | Stars | `go_tool` | `go_full` |
| --- | ---: | ---: | ---: | ---: | ---: | --- | ---: | ---: | ---: | ---: |
| target/goalert | 92 | 84 | 7 | 75 | 1 | 112 / 55 | 1,988 | 2,916 | 0.500 | 0.560 |
| OneUptime/oneuptime | 90 | 176 | 5 | 48,600 | More than 100 | 13,272 / 12,559 | 2,404 | 7,914 | 0.627 | 0.746 |
| keephq/keep | 47 | 216 | 7 | 168 | 13 | 278 / 124 | 84 | 12,655 | 0.498 | 0.587 |

What this means for a new project:

- GoAlert is near 0.5 with 1 release and 75 commits in a year, because of its age, 84 contributors and almost 2,000 mentions. A new project has none of the three and has to make up for them with commit and release pace, which is not enough on its own.
- Keep has 12,655 stars but only 84 mentions, and scores about the same as GoAlert. Stars do not count.
- The commit pace of GoAlert and Keep fell sharply after July 2025: from 3.65 to 1.44 and from 29.29 to 3.23 commits a week.

## Open questions and limits

- Which program sets the 0.4 threshold, how it measures, whether it has a deadline and whether it accepts a self-run score: not verified. This is an open decision for the project owner.
- Whether pre-releases count toward the release signal is not verified (EXC-112).
- The low, medium and high profiles are assumptions. Base staffing matches the low profile if no community forms.
- The 2026-12-23 figures for the three compared projects use the repository creation date and the Search API for some signals. They can differ slightly from what the collector would return.
- The SBOM and Webhooks checks of Scorecard were not read in detail.
- The SLSA level descriptions were read from version 1.1 of the specification, which is marked Retired. Version 1.2 is current and its changes have not been reviewed.

## Sources

Criticality Score:

- README: https://github.com/ossf/criticality_score/blob/main/README.md
- Default configuration: https://github.com/ossf/criticality_score/blob/main/config/scorer/original_pike.yml and https://github.com/ossf/criticality_score/blob/main/internal/scorer/default_config.yml
- deps.dev configuration: https://github.com/ossf/criticality_score/blob/main/config/scorer/pike_depsdev.yml
- Algorithm: https://github.com/ossf/criticality_score/blob/main/internal/scorer/algorithm/wam/wam.go, https://github.com/ossf/criticality_score/blob/main/internal/scorer/algorithm/input.go and https://github.com/ossf/criticality_score/blob/main/internal/scorer/algorithm/distribution.go
- Collector: https://github.com/ossf/criticality_score/blob/main/internal/collector/github/source.go, https://github.com/ossf/criticality_score/blob/main/internal/collector/github/queries.go and https://github.com/ossf/criticality_score/blob/main/internal/collector/github/repo.go
- Constants and counting: https://github.com/ossf/criticality_score/tree/main/internal/collector/github/legacy
- Mentions: https://github.com/ossf/criticality_score/blob/main/internal/collector/githubmentions/source.go
- Old Python tool: https://github.com/ossf/criticality_score/blob/v1.0.8/criticality_score/run.py and https://github.com/ossf/criticality_score/blob/v1.0.7/criticality_score/constants.py
- Published data: https://github.com/ossf/criticality_score/blob/main/data/20250725_all.csv.gz
- Infrastructure shutdown: https://github.com/ossf/criticality_score/issues/833
- Star threshold for enumeration: https://github.com/ossf/criticality_score/blob/main/cmd/enumerate_github/README.md

Scorecard, Best Practices and SLSA:

- Scorecard checks: https://github.com/ossf/scorecard/blob/main/docs/checks.md
- Scorecard action and its example workflow: https://github.com/ossf/scorecard-action and https://github.com/ossf/scorecard/blob/main/.github/workflows/scorecard-analysis.yml
- Best Practices criteria: https://github.com/coreinfrastructure/best-practices-badge/blob/main/docs/criteria.md and https://www.bestpractices.dev/criteria/0
- SLSA: https://slsa.dev/spec/v1.1/levels and https://slsa.dev/spec/v1.2/

GitHub figures for the compared projects were collected through the GitHub REST, GraphQL and Search APIs on 2026-12-23.
