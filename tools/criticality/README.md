# Criticality score calculator

`criticality.py` computes the OpenSSF Criticality Score from signal values you give it, using the same formula as the official tool. It exists because no official score is published any more, and because the official tool appears to score lower than its own formula.

The script makes no network calls and collects no signals. [report.py](report.py) uses its formula every month on the measured signals of this repository; the results are in [docs/metrics](../../docs/metrics/README.md). For the plan, the targets and what the numbers mean, see [docs/openssf.md](../../docs/openssf.md).

## Run it

```shell
python3 tools/criticality/criticality.py
```

It needs Python 3 and only the standard library. The output is about 140 lines of plain text.

## What it prints

| Section | Content |
| --- | --- |
| 0 | Validation: the script's score against the published score of 7 repositories (data of 2025-07-25). All 7 match to 5 decimal places |
| 1a | A brand-new repository, and the contribution of each signal |
| 1b | Low, medium and high activity profiles at 6, 12, 24 and 36 months |
| 1c | The ceiling for one engineer alone; the minimum number of contributors for 0.4; the first month each profile reaches 0.4; proposed minimum combinations; sensitivity to stopping; the marginal value of each signal |
| 3 | Estimates for three similar projects from public GitHub data collected on 2026-12-23 |

There is no section 2; the numbering follows the research report the script was written for.

Each row ends with three scores:

| Column | Meaning |
| --- | --- |
| `go_full` | The Go v2 formula with all 10 signals |
| `go_tool` | The Go v2 formula with the 3 issue signals set to 0. This matches the published data and is the measure the project targets |
| `py_legacy` | The old Python tool (tag `v1.0.8`), where `updated_since` has weight -1 and the total weight is 8.5 |

A run of the current tool on 2026-12-24 confirmed that it returns 0 for the issue signals ([measured scores](../../docs/metrics/README.md)).

## Formula

```
score = sum( w_i * ln(1 + min(x_i, T_i)) / ln(1 + T_i) ) / sum( w_i )
```

For `updated_since`, `x_i` is replaced by `T_i - x_i` first. Weights and thresholds are in the `PARAMS` list at the top of the script and come from `config/scorer/original_pike.yml` of the official tool. The total weight is 10.5.

## Score your own signals

Import the functions and pass the 10 signal values in the order of `S()`:

```python
from criticality import S, score_go, score_go_tool

# created_since, updated_since, contributors, orgs, commits per week,
# releases in 365 days, issues updated in 90 days, issues closed in 90 days,
# comments per issue, mentions
signals = S(12, 0, 20, 4, 12.0, 26, 150, 120, 2.0, 25)

print(round(score_go(signals), 3))       # 0.501
print(round(score_go_tool(signals), 3))  # 0.408
```

Run this from the `tools/criticality` directory so that the import resolves.

To get real signal values for a repository, run the official tool and copy its `legacy.*` lines. The commands are in [docs/openssf.md](../../docs/openssf.md#running-the-official-tool).

## Limits

- The scenario values are assumptions, not forecasts.
- The figures for other projects in section 3 are estimates, not official scores.
- The script is a reference calculation. When it disagrees with the official tool, the difference is recorded and investigated; neither is assumed to be right.

## Sources

- Official tool: https://github.com/ossf/criticality_score
- Default configuration: https://github.com/ossf/criticality_score/blob/main/config/scorer/original_pike.yml
- Algorithm: https://github.com/ossf/criticality_score/blob/main/internal/scorer/algorithm/wam/wam.go
- Published data: https://github.com/ossf/criticality_score/blob/main/data/20250725_all.csv.gz
- Infrastructure shutdown: https://github.com/ossf/criticality_score/issues/833
