#!/usr/bin/env python3
# SPDX-License-Identifier: Apache-2.0
"""Write the quality note of a release: the results of gates 1 to 6 and of the
smoke test with real providers, with links to the evidence (EXC-395).

  gates.py v0.3.0-rc.1 > quality-note.md

It reads what GitHub Actions says about the commit, and fills in
docs/quality-note.md. Needs git and gh. Exit code 1 means that a gate has not
passed; the note is written all the same. The rules are in docs/testing.md.
"""

import dataclasses
import json
import pathlib
import subprocess
import sys

TEMPLATE = pathlib.Path(__file__).resolve().parents[2] / "docs" / "quality-note.md"
PASSED, FAILED, NOT_RUN = "passed", "failed", "not run"
NIGHTS = 7


@dataclasses.dataclass(frozen=True)
class Gate:
    number: str
    name: str
    checks: tuple = ()  # the names of the checks that prove it on the commit
    nightly: str = ""  # a workflow that has to be green for the last 7 nights
    missing: str = ""  # why nothing can prove it yet; remove it when something can


GATES = (
    Gate("1", "All tests on PostgreSQL 16 and 19, nothing quarantined in a core package",
         ("Test (PostgreSQL 16)", "Test (PostgreSQL 19)", "Lint")),
    Gate("2", "Fuzzing: the saved inputs, and no crash in 7 nights", ("Test",), nightly="fuzz.yml"),
    Gate("3", "Coverage of the core packages", ("Test",)),
    Gate("4", "Two servers: 100 rounds, nothing lost, nothing twice", ("Two processes, 100 rounds",)),
    Gate("5", "Fixtures of other products import, and 30 days of schedules match", missing="no job compares 30 days yet (EXC-345)"),
    Gate("6", "Upgrade from the previous release", missing="there is no upgrade test yet (EXC-411)"),
    Gate("Smoke", "Real Telegram and Slack, in the last 7 days", missing="there are no accounts for it yet (EXC-397)"),
)


def of_check(name, runs):
    """The result of a check, its evidence, and its earlier failures."""
    # The newest one counts. A check can run several times on a commit.
    mine = sorted((r for r in runs if r["name"] == name), key=lambda r: r["id"], reverse=True)
    failures = [link("failed before", r) for r in mine[1:] if r["conclusion"] in ("failure", "timed_out")]
    if not mine:
        return NOT_RUN, f"{name}: no run on this commit", failures
    newest = mine[0]
    if newest["status"] != "completed":
        return NOT_RUN, link(f"{name}: not finished", newest), failures
    result = {"success": PASSED, "failure": FAILED, "timed_out": FAILED}.get(newest["conclusion"], NOT_RUN)
    return result, link(name if result != NOT_RUN else f"{name}: {newest['conclusion']}", newest), failures


def of_nights(workflow, nights):
    """The result of the last nightly runs of a workflow, newest first."""
    nights = [n for n in nights if n["status"] == "completed"][:NIGHTS]
    bad = [n for n in nights if n["conclusion"] in ("failure", "timed_out")]
    if bad:
        return FAILED, ", ".join(link(f"{workflow} on {n['created_at'][:10]}", n) for n in bad)
    good = [n for n in nights if n["conclusion"] == "success"]
    evidence = f"{workflow}: {len(good)} of {NIGHTS} nights are green"
    return (PASSED if len(good) == NIGHTS else NOT_RUN), link(evidence, good[0]) if good else evidence


def link(text, run):
    return f"[{text}]({run['html_url']})"


def of_gate(gate, runs, nights):
    """The result of a gate, its evidence, and its earlier failures."""
    if gate.missing:
        return NOT_RUN, gate.missing, []
    results, evidence, failures = [], [], []
    for name in gate.checks:
        result, why, before = of_check(name, runs)
        results.append(result)
        evidence.append(why)
        failures += before
    if gate.nightly:
        result, why = of_nights(gate.nightly, nights.get(gate.nightly, []))
        results.append(result)
        evidence.append(why)
    worst = next(r for r in (FAILED, NOT_RUN, PASSED) if r in results)
    return worst, "<br>".join(evidence), failures


def report(runs, nights):
    """The table of the gates, and whether all have passed."""
    lines = ["| Gate | What | Result | Evidence |", "| --- | --- | --- | --- |"]
    passed = True
    for gate in GATES:
        result, evidence, failures = of_gate(gate, runs, nights)
        passed = passed and result == PASSED
        lines.append(f"| {gate.number} | {gate.name} | **{result}** | {'<br>'.join([evidence, *failures])} |")
    return "\n".join(lines), passed


def run(*command):
    return subprocess.run(command, check=True, capture_output=True, text=True).stdout


def pages(path, key):
    return [entry for page in json.loads(run("gh", "api", "--paginate", "--slurp", path)) for entry in page[key]]


def nights_of(workflow):
    try:
        path = f"repos/{{owner}}/{{repo}}/actions/workflows/{workflow}/runs?event=schedule&branch=main&per_page={2 * NIGHTS}"
        return json.loads(run("gh", "api", path))["workflow_runs"]
    except subprocess.CalledProcessError as error:
        if "HTTP 404" in error.stderr:  # there is no such workflow yet
            return []
        raise


def main():
    if len(sys.argv) != 2:
        sys.exit(__doc__)
    release = sys.argv[1]
    commit = run("git", "rev-parse", "--verify", f"{release}^{{commit}}").strip()
    runs = pages(f"repos/{{owner}}/{{repo}}/commits/{commit}/check-runs?filter=all&per_page=100", "check_runs")
    nights = {gate.nightly: nights_of(gate.nightly) for gate in GATES if gate.nightly}
    table, passed = report(runs, nights)
    fields = {"RELEASE": release, "COMMIT": commit, "DATE": run("date", "-u", "+%Y-%m-%d").strip(), "GATES": table}
    note = TEMPLATE.read_text(encoding="utf-8")
    for name, value in fields.items():
        note = note.replace("{" + name + "}", value)
    print(note, end="")
    if not passed:
        sys.exit(f"{release}: at least one gate has not passed")


if __name__ == "__main__":
    try:
        main()
    except subprocess.CalledProcessError as error:
        sys.exit(f"{' '.join(error.cmd[:3])}: {error.stderr.strip()}")
