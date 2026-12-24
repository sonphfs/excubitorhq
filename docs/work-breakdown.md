# Work breakdown: M0 Foundation

This page breaks every task of milestone M0 in the [backlog](backlog.md) into subtasks of half a day or less. The first three sections are the minimal chains that lead to the first releases: the public repository and signed release chain (M0a), the Opsgenie raw capture tool (v0.1.0) and the conversion step (v0.1.1). The sections after them hold the rest of M0, grouped by epic.

> **Status: design phase.** No task has started. Work is planned to start on 2027-01-04. Some files that these tasks finalize already exist as drafts in the repository (for example `LICENSE`, `SECURITY.md` and `.github/dependabot.yml`); a task is done only when its "Done when" criteria in the backlog are met.

## How to read this page

- The backlog stays the source of truth for task IDs, estimates, dependencies and acceptance criteria. This page adds subtasks and changes none of those.
- A subtask ID is the task ID plus a number: `EXC-060.2` is the second subtask of EXC-060.
- Subtask estimates are in person-days and add up exactly to the task estimate. No subtask is larger than half a day.
- In the three chain sections, tasks are listed in a workable order: every task comes after the tasks it depends on. The epic sections follow the order of the backlog; use the "Depends on" line to order the work.
- M1a is broken down in [work-breakdown-m1a.md](work-breakdown-m1a.md). Later milestones are not broken down yet.

## Summary

| Section | Tasks | Subtasks | Person-days |
| --- | ---: | ---: | ---: |
| M0a: public repository and signed release chain | 20 | 52 | 19 |
| Added for v0.1.0: Opsgenie raw capture tool | 6 | 18 | 6 |
| Added for v0.1.1: conversion to neutral JSON | 8 | 27 | 11.5 |
| E0.1 Decisions, governance, continuity | 7 | 16 | 5 |
| E0.2 Public repository, license, community files | 6 | 18 | 7.5 |
| E0.3 Minimal English documentation and launch announcement | 5 | 14 | 5.5 |
| E0.4 Requirement baseline and backlog | 6 | 18 | 8.5 |
| E0.5 Design partners and migration fixtures | 6 | 18 | 7.5 |
| E0.6 CI and baseline supply-chain security | 8 | 20 | 7 |
| E0.8 Architecture | 14 | 46 | 23 |
| E0.9 Code skeleton and vertical slice | 11 | 41 | 20 |
| E0.10 Test infrastructure | 5 | 12 | 6 |
| E0.11 Opsgenie tool | 1 | 2 | 0.5 |
| E0.12 Baseline score measurement | 3 | 6 | 2.5 |
| **Total** | **106** | **308** | **129.5** |

## M0a: public repository and signed release chain

### EXC-001 Decision page for the project owner (Q1–Q14)

Role: PM. Estimate: 0.5 person-days. Depends on: None.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-001.1 | List the fourteen open decisions with the options and a deadline for each | 0.25 |
| EXC-001.2 | Get Q1 (staffing) and Q2 (name, `<org>/<repo>`) decided by 2027-01-05 and record the outcome as a decision ADR | 0.25 |

### EXC-002 Name collision check and name reservation

Role: PM. Estimate: 0.5 person-days. Depends on: EXC-001.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-002.1 | Look up the name as a GitHub organization, domain, Go package and image name, and run a preliminary trademark search; commit the result table | 0.25 |
| EXC-002.2 | Reserve the GitHub organization name | 0.25 |

### EXC-010 Personal identifier sweep before going public

Role: PM. Estimate: 0.5 person-days. Depends on: EXC-001.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-010.1 | Search the files to be pushed and the local git history for names, handles, email addresses and profile links; write the list | 0.25 |
| EXC-010.2 | Apply the owner's decision on each item (Q14) and rerun the search until nothing is found outside the approved places | 0.25 |

### EXC-015 Create the organization, the public repository and the first commit

Role: DevOps. Estimate: 0.5 person-days. Depends on: EXC-002, EXC-010.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-015.1 | Create the organization and the public repository at `<org>/<repo>` | 0.25 |
| EXC-015.2 | Push a first commit that holds only `LICENSE`, `NOTICE` and the status README; the local history is not pushed as it is | 0.25 |

### EXC-016 License file set and DCO

Role: PM. Estimate: 0.5 person-days. Depends on: EXC-015.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-016.1 | Add `DCO` (verbatim DCO 1.1), `LICENSES/Apache-2.0.txt` and `LICENSES/CC-BY-4.0.txt`; confirm that GitHub shows SPDX `Apache-2.0` | 0.25 |
| EXC-016.2 | State the license split, `git commit -s` and "no CLA" in the README | 0.25 |

### EXC-018 `SECURITY.md` and Private Vulnerability Reporting

Role: Sec. Estimate: 1 person-days. Depends on: EXC-015.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-018.1 | Finalize `SECURITY.md`: one reporting channel, no email line, response time in days (at most 14) | 0.5 |
| EXC-018.2 | Enable Private Vulnerability Reporting | 0.25 |
| EXC-018.3 | Send a test report and confirm that it arrives | 0.25 |

### EXC-061 Harden the GitHub organization

Role: Sec. Estimate: 0.5 person-days. Depends on: EXC-015.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-061.1 | Require two-factor authentication for the organization | 0.25 |
| EXC-061.2 | Set the default member permission to read-only | 0.25 |

### EXC-062 Ruleset and repository security settings

Role: DevOps. Estimate: 1 person-days. Depends on: EXC-015.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-062.1 | Ruleset for `main`: no direct push, squash only, PR and status checks required, no force push, no branch deletion | 0.5 |
| EXC-062.2 | Ruleset for `v*` tags | 0.25 |
| EXC-062.3 | Turn on secret scanning, push protection and Dependabot alerts; confirm that pushing a fake secret is blocked | 0.25 |

### EXC-007 Continuity plan and second owner

Role: PM. Estimate: 1.5 person-days. Depends on: EXC-002, EXC-015.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-007.1 | Write the asset inventory (organization, domain, registry, signing identity) and move anything held under a personal name | 0.5 |
| EXC-007.2 | Add the second organization owner, with two-factor authentication | 0.5 |
| EXC-007.3 | Write and merge the handover runbook, including the fallback rule for an open Q8 | 0.5 |

### EXC-060 Build skeleton: `go.mod`, Makefile, pinned tools

Role: DevOps. Estimate: 2 person-days. Depends on: EXC-015.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-060.1 | `go.mod` with `go 1.26` and toolchain 1.27, and a main package that prints its version | 0.5 |
| EXC-060.2 | Makefile targets `lint`, `test` and `build` | 0.5 |
| EXC-060.3 | Pin the versions of the lint and build tools | 0.5 |
| EXC-060.4 | Run `make lint test build` on a clean machine and fix what fails | 0.5 |

### EXC-063 Core CI workflow

Role: DevOps. Estimate: 2 person-days. Depends on: EXC-060.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-063.1 | Lint job and actionlint | 0.5 |
| EXC-063.2 | Test job: `go test -race -shuffle=on` with a per-package coverage report | 0.5 |
| EXC-063.3 | Build job | 0.25 |
| EXC-063.4 | Harden the workflow: read-only `permissions`, every action pinned to a SHA, no `pull_request_target` | 0.5 |
| EXC-063.5 | Make the three checks required and confirm that a run takes under 10 minutes | 0.25 |

### EXC-066 CodeQL and dependency review

Role: DevOps. Estimate: 1 person-days. Depends on: EXC-063.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-066.1 | CodeQL workflow; SARIF results appear on the Security tab | 0.5 |
| EXC-066.2 | Dependency review; confirm with a test PR that a dependency with a known vulnerability is blocked | 0.5 |

### EXC-067 Vulnerability and secret scanning

Role: Sec. Estimate: 1 person-days. Depends on: EXC-063.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-067.1 | govulncheck and osv-scanner on PRs and daily | 0.5 |
| EXC-067.2 | gitleaks on PRs | 0.25 |
| EXC-067.3 | Make all three required status checks | 0.25 |

### EXC-072 Dependabot

Role: DevOps. Estimate: 0.5 person-days. Depends on: EXC-060.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-072.1 | Extend `dependabot.yml` to gomod, github-actions and docker: grouped, weekly, 7-day wait | 0.25 |
| EXC-072.2 | Confirm that the first automated update PR opens | 0.25 |

### EXC-073 PR title check and DCO check

Role: DevOps. Estimate: 1 person-days. Depends on: EXC-063.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-073.1 | Check that blocks a PR whose title breaks Conventional Commits | 0.5 |
| EXC-073.2 | Check that blocks a PR with a commit lacking `Signed-off-by`; one failing test PR for each check | 0.5 |

### EXC-074 release-please and changelog

Role: DevOps. Estimate: 1 person-days. Depends on: EXC-073.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-074.1 | Check and record the maintenance status of release-please, or the replacement | 0.25 |
| EXC-074.2 | Configure the release PR workflow | 0.5 |
| EXC-074.3 | Merge a release PR on a test basis: a tag and a `CHANGELOG.md` entry are created | 0.25 |

### EXC-080 GoReleaser configuration

Role: DevOps. Estimate: 1.5 person-days. Depends on: EXC-060, EXC-074.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-080.1 | Build matrix for four platforms | 0.5 |
| EXC-080.2 | Checksum file and SPDX SBOM | 0.5 |
| EXC-080.3 | `goreleaser release --snapshot` passes in CI | 0.5 |

### EXC-081 Signing and provenance in the release workflow

Role: Sec. Estimate: 1 person-days. Depends on: EXC-080.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-081.1 | Release workflow on `v*` tags with keyless cosign | 0.5 |
| EXC-081.2 | `actions/attest-build-provenance`; the Release attaches `*.sigstore.json` and `*.intoto.jsonl` | 0.25 |
| EXC-081.3 | State SLSA Build L2 only in the documentation | 0.25 |

### EXC-082 Artifact verification guide

Role: Sec. Estimate: 0.5 person-days. Depends on: EXC-081.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-082.1 | Write the guide for `cosign verify` and `gh attestation verify` | 0.25 |
| EXC-082.2 | Follow it on a clean machine; both commands pass | 0.25 |

### EXC-083 `RELEASING.md` and release rehearsal

Role: DevOps. Estimate: 1 person-days. Depends on: EXC-081, EXC-082.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-083.1 | Write the release runbook, with the "no change, no release" rule and the pre-release flag rule | 0.5 |
| EXC-083.2 | Rehearse on a test tag, verify the artifacts on a clean machine, delete the test tag | 0.5 |

## Added for v0.1.0: Opsgenie raw capture tool

### EXC-024 "Migrating from Opsgenie" page

Role: PM. Estimate: 1 person-days. Depends on: EXC-015.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-024.1 | Draft the page: what exists before 2027-04-05, the tool's target date, the gap to alpha and beta in each scenario | 0.5 |
| EXC-024.2 | Add how to keep your own data without the project, and the link to the vendor's end-of-service page | 0.25 |
| EXC-024.3 | Review that no sentence promises a replacement before the deadline; publish before 2027-01-15 | 0.25 |

### EXC-104 Short threat model for the export tool

Role: Sec. Estimate: 0.5 person-days. Depends on: EXC-015.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-104.1 | List the threats: API key, personal data in export files, TLS verification, network destinations | 0.25 |
| EXC-104.2 | Map each threat to a mitigation in the criteria of EXC-137 or EXC-141 | 0.25 |

### EXC-056 Find a real Opsgenie account for testing

Role: PM. Estimate: 0.5 person-days. Depends on: EXC-015.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-056.1 | Post the public call in the repository and send direct requests in the first week | 0.25 |
| EXC-056.2 | Record the yes or no answer before 2027-01-22; on no, label EXC-142 "experimental" | 0.25 |

### EXC-137 Export command skeleton, Opsgenie API client and raw capture mode

Role: Dev. Estimate: 2.5 person-days. Depends on: EXC-060, EXC-104.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-137.1 | Command skeleton that runs without PostgreSQL; API key from an environment variable, never logged | 0.5 |
| EXC-137.2 | API client with pagination and rate limit handling | 0.5 |
| EXC-137.3 | Raw capture of users, teams, schedules, escalations, integrations and on-call history, with a manifest file | 0.5 |
| EXC-137.4 | Safety rules: owner-only file permissions, personal data warning, no flag to turn off TLS verification | 0.5 |
| EXC-137.5 | Tests on a fake API server, including the test that no request goes to another destination | 0.5 |

### EXC-057 Raw capture on a real Opsgenie account before the deadline

Role: QA. Estimate: 0.5 person-days. Depends on: EXC-056, EXC-137.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-057.1 | Run the raw capture on at least 1 real account; the capture stays with the data provider | 0.25 |
| EXC-057.2 | File and fix the bugs found, or apply the "experimental" label rule | 0.25 |

### EXC-084 Release v0.1.0: Opsgenie raw capture tool

Role: DevOps. Estimate: 1 person-days. Depends on: EXC-007, EXC-016, EXC-018, EXC-024, EXC-057, EXC-061, EXC-062, EXC-066, EXC-067, EXC-072, EXC-073, EXC-083, EXC-137.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-084.1 | One-page usage document and release notes that say what the version does not do | 0.25 |
| EXC-084.2 | Tag and publish the pre-release with binary, checksum, signature, SBOM and provenance | 0.25 |
| EXC-084.3 | Verify the artifacts on a clean machine by following the guide | 0.25 |
| EXC-084.4 | Check the adoption criterion with one person outside the team | 0.25 |

## Added for v0.1.1: conversion to neutral JSON

### EXC-135 Opsgenie entity model and neutral JSON schema

Role: BA. Estimate: 2 person-days. Depends on: None.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-135.1 | Entity list and fields for users and teams | 0.5 |
| EXC-135.2 | Schedules: layers, rotations, time zones, overrides; the on-call history | 0.5 |
| EXC-135.3 | Escalations and integrations | 0.5 |
| EXC-135.4 | Versioned JSON schema file and the mapping table from Opsgenie entities | 0.5 |

### EXC-136 Acceptance criteria and "could not export" report template

Role: PM. Estimate: 1 person-days. Depends on: EXC-135.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-136.1 | Acceptance criteria for the conversion step | 0.5 |
| EXC-136.2 | Report format | 0.25 |
| EXC-136.3 | A developer confirms or corrects the code estimate | 0.25 |

### EXC-138 Export users and teams

Role: Dev. Estimate: 1.5 person-days. Depends on: EXC-136, EXC-137.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-138.1 | Convert users from the raw capture, with no network | 0.5 |
| EXC-138.2 | Convert teams and memberships | 0.5 |
| EXC-138.3 | Automatic schema validation and tests on fake data | 0.5 |

### EXC-139 Export on-call schedules

Role: Dev. Estimate: 2 person-days. Depends on: EXC-136, EXC-137.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-139.1 | Layers and rotations | 0.5 |
| EXC-139.2 | Time zones | 0.5 |
| EXC-139.3 | Overrides | 0.5 |
| EXC-139.4 | Schema validation and tests on fake data | 0.5 |

### EXC-140 Export escalations and integrations

Role: Dev. Estimate: 1.5 person-days. Depends on: EXC-136, EXC-137.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-140.1 | Escalations | 0.5 |
| EXC-140.2 | Integrations | 0.5 |
| EXC-140.3 | Schema validation and tests on fake data | 0.5 |

### EXC-141 Report of what could not be exported

Role: Dev. Estimate: 0.5 person-days. Depends on: EXC-138, EXC-139, EXC-140.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-141.1 | One report line with a reason for each skipped object | 0.25 |
| EXC-141.2 | Personal data warning, and a test that nothing is skipped silently | 0.25 |

### EXC-142 Try the conversion step on a real capture

Role: QA. Estimate: 2 person-days. Depends on: EXC-057, EXC-141.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-142.1 | Convert at least 1 real raw capture | 0.5 |
| EXC-142.2 | Triage what failed or was skipped | 0.5 |
| EXC-142.3 | Fix the bugs found | 0.5 |
| EXC-142.4 | Rerun and record the result, or apply the "experimental" label and say so in the documentation | 0.5 |

### EXC-143 Release v0.1.1: conversion to neutral JSON

Role: DevOps. Estimate: 1 person-days. Depends on: EXC-084, EXC-142.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-143.1 | Documentation of the conversion step | 0.25 |
| EXC-143.2 | Tag and publish the pre-release with signed artifacts | 0.25 |
| EXC-143.3 | Verify the artifacts and that the conversion runs without network | 0.25 |
| EXC-143.4 | Update the "Migrating from Opsgenie" page | 0.25 |

## E0.1 Decisions, governance, continuity

### EXC-003 `GOVERNANCE.md`

Role: PM. Estimate: 1.5 person-days. Depends on: EXC-001, EXC-015.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-003.1 | Roles, how decisions are made and the succession clause | 0.5 |
| EXC-003.2 | Commitments: N6 (SSO, RBAC, audit log and Terraform stay open source), no license change without contributor consent, N22 (no telemetry), no inflated metrics | 0.5 |
| EXC-003.3 | Review, set people's names to "(to be added)" and merge | 0.5 |

### EXC-004 `MAINTAINERS.md`

Role: PM. Estimate: 0.5 person-days. Depends on: EXC-003.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-004.1 | Table with columns for area, organization and status; every name cell reads "(to be added)" | 0.25 |
| EXC-004.2 | Check that the file holds no email address or personal information; merge | 0.25 |

### EXC-005 ADR template, ADR-0001 and RFC template

Role: SA. Estimate: 1 person-days. Depends on: EXC-015.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-005.1 | `docs/adr/0000-template.md` and `docs/rfcs/0000-template.md` | 0.25 |
| EXC-005.2 | ADR-0001: the ADR process and the baseline versions (Go, PostgreSQL) | 0.5 |
| EXC-005.3 | List of the kinds of change that require an RFC | 0.25 |

### EXC-006 `CODE_OF_CONDUCT.md` and a reporting channel

Role: PM. Estimate: 0.5 person-days. Depends on: EXC-015.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-006.1 | Finalize `CODE_OF_CONDUCT.md` with the private reporting channel chosen in Q8 and no personal email address | 0.25 |
| EXC-006.2 | Confirm that GitHub shows the file on the Community tab | 0.25 |

### EXC-008 Exit criteria review for M0a, M0x and M0

Role: PM. Estimate: 0.5 person-days. Depends on: EXC-003, EXC-007, EXC-017, EXC-019, EXC-022, EXC-051, EXC-053, EXC-083, EXC-084, EXC-101, EXC-103, EXC-113, EXC-118, EXC-143, EXC-145.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-008.1 | Collect evidence (PR link, CI run, Release) for each technical and adoption criterion of M0a, M0x and M0 | 0.25 |
| EXC-008.2 | Write the three records; mark each unmet criterion with the reason and the fallback rule applied | 0.25 |

### EXC-009 Measure velocity after 6 weeks and update `ROADMAP`

Role: PM. Estimate: 0.5 person-days. Depends on: EXC-022, EXC-045.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-009.1 | Compare closed person-days with the estimate for the first 6 weeks | 0.25 |
| EXC-009.2 | If the difference is over 15%: fix the parameters, rerun the date script and change the dates through a PR with the reason | 0.25 |

### EXC-011 Developer confirmation of thin estimates

Role: Dev. Estimate: 0.5 person-days. Depends on: None.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-011.1 | Get a developer to confirm or change the estimates of the seven task groups | 0.25 |
| EXC-011.2 | Enter the new numbers in the backlog scripts and rerun the date calculation | 0.25 |

## E0.2 Public repository, license, community files

### EXC-017 `TRADEMARKS.md`

Role: PM. Estimate: 0.5 person-days. Depends on: EXC-002, EXC-015.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-017.1 | Finalize the four points: uses allowed, uses that need permission, forks must rename, no blocking of legitimate forks | 0.25 |
| EXC-017.2 | Review and merge | 0.25 |

### EXC-019 `CONTRIBUTING.md`

Role: PM. Estimate: 1.5 person-days. Depends on: EXC-060, EXC-073.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-019.1 | Environment setup and the test requirement for new features | 0.5 |
| EXC-019.2 | `git commit -s`, the inbound = outbound rule, no CLA, PR conventions, the Company field request | 0.5 |
| EXC-019.3 | A newcomer follows the document and opens a valid PR within 30 minutes; fix what blocked them | 0.5 |

### EXC-020 Issue forms, PR template, `CODEOWNERS`

Role: DevOps. Estimate: 1 person-days. Depends on: EXC-015.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-020.1 | Issue forms: bug, feature proposal, alert source request, migration report, RFC; `config.yml` routes questions and vulnerabilities | 0.5 |
| EXC-020.2 | PR template check | 0.25 |
| EXC-020.3 | `CODEOWNERS` with organization teams, not personal accounts | 0.25 |

### EXC-021 `SUPPORT.md` and community channel

Role: PM. Estimate: 1 person-days. Depends on: EXC-006, EXC-015.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-021.1 | Enable Discussions with four categories | 0.25 |
| EXC-021.2 | `SUPPORT.md`: where to ask, first response within 2 working days, supported versions | 0.5 |
| EXC-021.3 | Answer a test question; link the channel from the README | 0.25 |

### EXC-022 Public `ROADMAP`

Role: PM. Estimate: 1.5 person-days. Depends on: EXC-001, EXC-011, EXC-015.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-022.1 | Take the numbers from the canonical numbers table; fill dates and "no later than" dates for 1, 2 and 3 engineers | 0.5 |
| EXC-022.2 | Exit criteria, confidence levels with their definition, and the contingency used | 0.5 |
| EXC-022.3 | Required statements (Opsgenie deadline, M2–M6 dates, conditional 0.4 target) and the date-change history table | 0.5 |

### EXC-023 Project board, GitHub Milestones and labels

Role: PM. Estimate: 2 person-days. Depends on: EXC-015.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-023.1 | Public Project, visible without signing in | 0.5 |
| EXC-023.2 | GitHub Milestones for M0, M1a, M1b, M1c and M2–M6 with dates from the chosen scenario | 0.5 |
| EXC-023.3 | `labels.yml` | 0.5 |
| EXC-023.4 | Label sync workflow; confirm that the repository labels match the file | 0.5 |

## E0.3 Minimal English documentation and launch announcement

### EXC-030 Update the English and Vietnamese README

Role: PM. Estimate: 0.5 person-days. Depends on: EXC-001, EXC-015.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-030.1 | Add the preview maturity label, the real status and the required links to both READMEs | 0.25 |
| EXC-030.2 | Check that both versions have the same content | 0.25 |

### EXC-031 Correct the wording of the project documents

Role: BA. Estimate: 2.5 person-days. Depends on: EXC-001, EXC-010.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-031.1 | Checklist that maps each phrase to remove to the place where it occurs | 0.5 |
| EXC-031.2 | Correct the README in both languages | 0.5 |
| EXC-031.3 | Correct the system analysis in both languages | 0.5 |
| EXC-031.4 | Correct the other two design documents in both languages | 0.5 |
| EXC-031.5 | Search for every phrase again; attach the checklist to the PR | 0.5 |

### EXC-032 Vietnamese–English glossary

Role: BA. Estimate: 0.5 person-days. Depends on: EXC-015.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-032.1 | Term table covering requirement sets A–F and N | 0.25 |
| EXC-032.2 | Check that both READMEs use the terms consistently | 0.25 |

### EXC-033 Launch announcement

Role: PM. Estimate: 1 person-days. Depends on: EXC-022, EXC-030, EXC-084.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-033.1 | Draft the post in English: the problem, the real status, how to take part | 0.5 |
| EXC-033.2 | Write the Vietnamese version | 0.25 |
| EXC-033.3 | Check that every date is in `ROADMAP`; post on the day v0.1.0 ships | 0.25 |

### EXC-034 Bilingual versions of the governance files

Role: PM. Estimate: 1 person-days. Depends on: EXC-003, EXC-006, EXC-017, EXC-021.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-034.1 | Vietnamese versions of `GOVERNANCE.md` and `SUPPORT.md` | 0.5 |
| EXC-034.2 | Vietnamese versions of `TRADEMARKS.md` and `CODE_OF_CONDUCT.md`; check that the content matches | 0.5 |

## E0.4 Requirement baseline and backlog

### EXC-040 First segments and personas

Role: BA. Estimate: 1 person-days. Depends on: None.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-040.1 | Three ranked segments and the "old tool" of each | 0.5 |
| EXC-040.2 | Conditions for calling the old tool replaced; approval by the project owner | 0.5 |

### EXC-041 M1a scope document

Role: BA. Estimate: 0.5 person-days. Depends on: EXC-001, EXC-040.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-041.1 | List what alpha includes and excludes, matching the plan | 0.25 |
| EXC-041.2 | Name the milestone that brings back each cut item; publish | 0.25 |

### EXC-042 Acceptance criteria for A1, B1, B6, B9, F1

Role: BA. Estimate: 2 person-days. Depends on: None.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-042.1 | A1: interpretation and testable criteria | 0.5 |
| EXC-042.2 | B1 and B6 | 0.5 |
| EXC-042.3 | B9 and F1 | 0.5 |
| EXC-042.4 | Review that each criterion can be checked by an automated test | 0.5 |

### EXC-043 Specification of N8–N12

Role: BA. Estimate: 2 person-days. Depends on: None.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-043.1 | N8 local accounts and tokens; N9 chat account linking | 0.5 |
| EXC-043.2 | N10 self-monitoring | 0.5 |
| EXC-043.3 | N11 test page and delivery log | 0.5 |
| EXC-043.4 | N12 upgrade and backup; approval by the project owner | 0.5 |

### EXC-044 Add N13–N25 to the requirement set

Role: BA. Estimate: 1 person-days. Depends on: EXC-043.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-044.1 | Description, source, milestone and one acceptance criterion for each of N13–N25 | 0.5 |
| EXC-044.2 | MoSCoW table per release | 0.5 |

### EXC-045 Import the backlog and the requirements as issues

Role: PM. Estimate: 2 person-days. Depends on: EXC-023, EXC-041.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-045.1 | Script that creates issues from the backlog with EXC ID, milestone, priority, epic and dependencies | 0.5 |
| EXC-045.2 | Replace epic-level dependencies of M1 on M0 with task IDs; run the cycle check | 0.5 |
| EXC-045.3 | Import every M0 task and every P0 task of M1a | 0.5 |
| EXC-045.4 | Import the 67 requirements, one issue each; add the `good first issue` label | 0.5 |

## E0.5 Design partners and migration fixtures

### EXC-050 Interview script and configuration collection form

Role: BA. Estimate: 1 person-days. Depends on: EXC-040.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-050.1 | 30-minute interview question set | 0.25 |
| EXC-050.2 | Form for collecting anonymized configuration | 0.25 |
| EXC-050.3 | Try both with 1 team and correct them | 0.5 |

### EXC-051 Recruit 3–5 design partner teams

Role: PM. Estimate: 3 person-days. Depends on: EXC-050.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-051.1 | Candidate list and outreach message | 0.5 |
| EXC-051.2 | First round of outreach | 0.5 |
| EXC-051.3 | Interviews, first batch | 0.5 |
| EXC-051.4 | Interviews, second batch | 0.5 |
| EXC-051.5 | Written acceptance from at least 3 teams with the required mix | 0.5 |
| EXC-051.6 | Store anonymized notes; apply the fallback rule if the count is short | 0.5 |

### EXC-052 Export anonymizer and `testdata/` scanner

Role: QA. Estimate: 1.5 person-days. Depends on: EXC-135.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-052.1 | Anonymizer for names, email addresses, phone numbers and internal URLs that keeps the structure | 0.5 |
| EXC-052.2 | Tests for the anonymizer | 0.5 |
| EXC-052.3 | CI script that scans `testdata/` and turns CI red on a hit | 0.5 |

### EXC-053 Opsgenie fixtures in `testdata/`

Role: QA. Estimate: 0.5 person-days. Depends on: EXC-052, EXC-057.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-053.1 | Anonymize 3 fixtures (simple, multi-layer, overrides with DST) and record source and date | 0.25 |
| EXC-053.2 | Get the data provider's approval, or build the fixtures by hand and say so; commit | 0.25 |

### EXC-054 Grafana OnCall fixtures

Role: QA. Estimate: 1 person-days. Depends on: EXC-050.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-054.1 | Collect 3 configurations with 30 days of on-call history | 0.5 |
| EXC-054.2 | Anonymize, record source and date, commit | 0.5 |

### EXC-055 PagerDuty fixtures

Role: QA. Estimate: 0.5 person-days. Depends on: EXC-050.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-055.1 | Collect 3 configurations, or record that no source exists and move the task to M3 | 0.25 |
| EXC-055.2 | Anonymize, record source and date, commit | 0.25 |

## E0.6 CI and baseline supply-chain security

### EXC-064 Lint configuration and package dependency rules

Role: Dev. Estimate: 1.5 person-days. Depends on: EXC-063.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-064.1 | golangci-lint with depguard, forbidigo, gosec and gofumpt | 0.5 |
| EXC-064.2 | Rule: a hot path package may not import `incident` | 0.5 |
| EXC-064.3 | Rule: a pure package may not import pgx; one failing sample for each rule | 0.5 |

### EXC-065 PostgreSQL matrix in CI

Role: DevOps. Estimate: 1.5 person-days. Depends on: EXC-063, EXC-111.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-065.1 | PR job on PostgreSQL 16 and 19 | 0.5 |
| EXC-065.2 | Nightly job on 16, 17, 18 and 19 | 0.5 |
| EXC-065.3 | Sample test that runs a migration and a query on all four versions | 0.5 |

### EXC-068 Dependency policy and license check

Role: Sec. Estimate: 1 person-days. Depends on: EXC-066.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-068.1 | Document with the criteria for accepting a new dependency, including the `npm ci --ignore-scripts` rule | 0.25 |
| EXC-068.2 | License allow-list check and `go mod verify` in CI | 0.5 |
| EXC-068.3 | Generate `THIRD_PARTY_LICENSES` with a separate line for River | 0.25 |

### EXC-069 SPDX header check in CI

Role: DevOps. Estimate: 0.5 person-days. Depends on: EXC-063.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-069.1 | Check script for the SPDX line | 0.25 |
| EXC-069.2 | Add it to CI; confirm that a file without the line turns CI red | 0.25 |

### EXC-070 Weekly Scorecard workflow

Role: DevOps. Estimate: 0.5 person-days. Depends on: EXC-062, EXC-063.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-070.1 | Confirm the weekly run and the SARIF upload; per-check scores are public | 0.25 |
| EXC-070.2 | Add the badge to the README | 0.25 |

### EXC-071 Register for the Best Practices Badge

Role: Sec. Estimate: 0.5 person-days. Depends on: EXC-018.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-071.1 | Register at bestpractices.dev and add the in-progress badge to the README | 0.25 |
| EXC-071.2 | Open one issue for each missing MUST criterion | 0.25 |

### EXC-075 Versioning policy and 2027 release train calendar

Role: DevOps. Estimate: 1 person-days. Depends on: EXC-001, EXC-074.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-075.1 | `docs/versioning.md`: MINOR and PATCH rules, maturity labels, pre-release flag, conditions for v1.0.0, exceptions | 0.5 |
| EXC-075.2 | Script that generates the 2027 train calendar and moves a train off a holiday | 0.25 |
| EXC-075.3 | Verify the 2027 Tet dates or mark them as an assumption; link from the README | 0.25 |

### EXC-076 Documentation link check in CI

Role: DevOps. Estimate: 0.5 person-days. Depends on: EXC-063.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-076.1 | Link check job for Markdown files | 0.25 |
| EXC-076.2 | Fix the existing broken links and make the check required | 0.25 |

## E0.8 Architecture

### EXC-090 ADR-0002: one binary, four roles

Role: SA. Estimate: 1 person-days. Depends on: EXC-005.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-090.1 | What each of the four roles owns, including the inbound chat gateway | 0.5 |
| EXC-090.2 | The `--roles` flag and a separate pool per role; review and accept | 0.5 |

### EXC-091 Postgres write-load spike

Role: SA. Estimate: 3 person-days. Depends on: EXC-060.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-091.1 | Load generator at 500 events per second with a recorded payload size | 0.5 |
| EXC-091.2 | Approach 1: one job per event | 0.5 |
| EXC-091.3 | Approach 2: inbox read in batches | 0.5 |
| EXC-091.4 | 10-minute runs of both approaches on 2 vCPU | 0.5 |
| EXC-091.5 | Collect dead tuples and p99 | 0.5 |
| EXC-091.6 | Commit the spike code, the run command and the results | 0.5 |

### EXC-092 ADR-0003 and 0004: hot path queue, scope of River

Role: SA. Estimate: 1 person-days. Depends on: EXC-005, EXC-091.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-092.1 | ADR-0003 and ADR-0004 with the measurements of EXC-091 | 0.5 |
| EXC-092.2 | Sketch of the `platform/queue` interface; review and accept | 0.5 |

### EXC-093 ADR-0005: timers and periodic work without a leader

Role: SA. Estimate: 1 person-days. Depends on: EXC-005, EXC-091.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-093.1 | Timer table, 1-second scan, `due_at` and `executed_at` | 0.5 |
| EXC-093.2 | Replica death mid-tick and PgBouncer transaction mode; review and accept | 0.5 |

### EXC-094 ADR-0006, 0007, 0008: delivery semantics, dedup, state machines

Role: SA. Estimate: 1 person-days. Depends on: EXC-001, EXC-090.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-094.1 | ADR-0006: the 7-part idempotency key and the delivery commitment | 0.5 |
| EXC-094.2 | ADR-0007 and ADR-0008 with the full state transition tables; accept after Q7 | 0.5 |

### EXC-095 ADR-0009: multi-tenancy

Role: SA. Estimate: 1 person-days. Depends on: EXC-001, EXC-005.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-095.1 | Decision: one organization per installation until 1.0 | 0.5 |
| EXC-095.2 | Machine-checkable rule for `organization_id` in unique keys and composite foreign keys | 0.5 |

### EXC-096 ADR-0013: on-call schedule algorithm and shift log

Role: SA. Estimate: 2 person-days. Depends on: EXC-005.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-096.1 | Hand-written recurrence: DAILY, WEEKLY, INTERVAL, BYDAY | 0.5 |
| EXC-096.2 | `oncall_shift_log` | 0.5 |
| EXC-096.3 | 20 DST test cases as a table | 0.5 |
| EXC-096.4 | Review and accept | 0.5 |

### EXC-097 ADR-0012: time source

Role: SA. Estimate: 1 person-days. Depends on: EXC-093.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-097.1 | `Clock` interface, Postgres time once per tick, no `now()` in business SQL | 0.5 |
| EXC-097.2 | Table of the time source of each timestamp column, including `received_at` and clock skew | 0.5 |

### EXC-098 ADR-0010: daily partitions for `alert_event`

Role: SA. Estimate: 1 person-days. Depends on: EXC-091.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-098.1 | Daily partitions, created 7 days ahead, removed by dropping | 0.5 |
| EXC-098.2 | No foreign key pointing in; review and accept | 0.5 |

### EXC-099 ADR on the Postgres failure model

Role: SRE. Estimate: 2 person-days. Depends on: EXC-001, EXC-005.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-099.1 | "Failure → expected behavior" table, rows 1 to 5 | 0.5 |
| EXC-099.2 | Rows 6 to 10 or more | 0.5 |
| EXC-099.3 | 503 with `Retry-After`, break-glass, storm protection on recovery | 0.5 |
| EXC-099.4 | The conditional "no alert lost" commitment (D8); accept after Q7 | 0.5 |

### EXC-100 ADR-0020 and the ADR on authentication, authorization and audit for M1

Role: Sec. Estimate: 2 person-days. Depends on: EXC-001, EXC-005.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-100.1 | ADR-0020: token format and hashed storage | 0.5 |
| EXC-100.2 | ADR-0020: envelope encryption and key rotation | 0.5 |
| EXC-100.3 | Authentication ADR: local accounts and the deny-by-default framework | 0.5 |
| EXC-100.4 | Audit writes; review and accept both | 0.5 |

### EXC-101 Threat model

Role: Sec. Estimate: 2 person-days. Depends on: EXC-090, EXC-104.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-101.1 | Finalize the data flow diagram and trust boundaries | 0.5 |
| EXC-101.2 | Threats, mitigations and a milestone for each surface | 0.5 |
| EXC-101.3 | Security requirement IDs that PRs can reference | 0.5 |
| EXC-101.4 | Sections for signed ack links, the OIDC issuer and the SMTP server; merge | 0.5 |

### EXC-102 Observability conventions

Role: SRE. Estimate: 1 person-days. Depends on: EXC-015.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-102.1 | Conventions: metric names, allowed labels, histogram buckets, required log fields | 0.5 |
| EXC-102.2 | Linter or test that rejects labels outside the list | 0.5 |

### EXC-103 Core schema v0

Role: SA. Estimate: 4 person-days. Depends on: EXC-092, EXC-093, EXC-094, EXC-095, EXC-096, EXC-098, EXC-100.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-103.1 | DDL: organization, users, teams, services | 0.5 |
| EXC-103.2 | DDL: integration, `alert_event`, alert group | 0.5 |
| EXC-103.3 | DDL: timer and escalation run | 0.5 |
| EXC-103.4 | DDL: schedules and `oncall_shift_log` | 0.5 |
| EXC-103.5 | DDL: notification, `contact_method`, `chat_identity` | 0.5 |
| EXC-103.6 | DDL: group event log and `idempotency_key` | 0.5 |
| EXC-103.7 | Run the DDL cleanly on PostgreSQL 16 and 19 | 0.5 |
| EXC-103.8 | Commit the ERD | 0.5 |

## E0.9 Code skeleton and vertical slice

### EXC-110 Repository and binary skeleton

Role: Dev. Estimate: 2 person-days. Depends on: EXC-060, EXC-090.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-110.1 | Tree with `cmd/`, `internal/`, `api/`, `migrations/` | 0.5 |
| EXC-110.2 | `serve` command with the `--roles` flag | 0.5 |
| EXC-110.3 | `migrate` command | 0.5 |
| EXC-110.4 | Write and merge ADR-0015 | 0.5 |

### EXC-111 Migration 0001 run by goose

Role: Dev. Estimate: 1 person-days. Depends on: EXC-098, EXC-110.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-111.1 | Embed goose together with `rivermigrate`; `migrate` wraps goose | 0.5 |
| EXC-111.2 | Migration 0001: `organization`, `integration`, `alert_event` with daily partitions; clean run on PostgreSQL 16 and 19 | 0.5 |

### EXC-112 Check whether the collector counts pre-releases

Role: DevOps. Estimate: 0.5 person-days. Depends on: EXC-015.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-112.1 | Read the collector code or run it on a test repository | 0.25 |
| EXC-112.2 | Record the conclusion in `docs/versioning.md` and correct the release column of the target table | 0.25 |

### EXC-113 Vertical slice: webhook to Telegram

Role: Dev. Estimate: 2 person-days. Depends on: EXC-092, EXC-111.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-113.1 | Webhook handler that writes `alert_event` before returning 202 | 0.5 |
| EXC-113.2 | Minimal processing from the inbox to a notification | 0.5 |
| EXC-113.3 | Send to Telegram | 0.5 |
| EXC-113.4 | Kill the process after the 202, restart it, and confirm the message is still sent | 0.5 |

### EXC-114 sqlc pipeline and store conventions

Role: Dev. Estimate: 2 person-days. Depends on: EXC-095, EXC-111.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-114.1 | sqlc configuration and code generation | 0.5 |
| EXC-114.2 | Transaction helper | 0.5 |
| EXC-114.3 | CI check that rejects a query without `organization_id` | 0.5 |
| EXC-114.4 | One-page conventions document | 0.5 |

### EXC-115 OpenAPI pipeline and API contract

Role: Dev. Estimate: 4 person-days. Depends on: EXC-110.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-115.1 | Write and merge ADR-0014 | 0.5 |
| EXC-115.2 | Skeleton `api/openapi.yaml` inside the supported OpenAPI 3.1 subset | 0.5 |
| EXC-115.3 | Pin the generator; `make generate` for the server stub | 0.5 |
| EXC-115.4 | `make generate` for the Go client | 0.5 |
| EXC-115.5 | CI check: a spec change without regeneration turns CI red | 0.5 |
| EXC-115.6 | Errors that follow RFC 9457 | 0.5 |
| EXC-115.7 | Cursor pagination and `Idempotency-Key` | 0.5 |
| EXC-115.8 | One sample resource with full CRUD | 0.5 |

### EXC-116 `clock` package and a linter that forbids direct time calls

Role: QA. Estimate: 1 person-days. Depends on: EXC-064, EXC-097.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-116.1 | `clock` package with a real and a fake implementation; a sample test advances 30 minutes in under 1 second | 0.5 |
| EXC-116.2 | Lint rule against `time.Now`, `time.Sleep`, `time.After`, and a CI check against `now()` in business SQL | 0.5 |

### EXC-117 Postgres harness: one database per test from a template

Role: QA. Estimate: 1.5 person-days. Depends on: EXC-063, EXC-111.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-117.1 | Template database with migrations run once | 0.5 |
| EXC-117.2 | One database per test, cloned from the template | 0.5 |
| EXC-117.3 | 100 empty integration tests in parallel in under 60 seconds, in any order | 0.5 |

### EXC-118 Test framework: fake notifier and two-replica helper

Role: Dev. Estimate: 2 person-days. Depends on: EXC-113, EXC-116, EXC-117, EXC-126.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-118.1 | Fake notifier that records every send | 0.5 |
| EXC-118.2 | Helper that runs two replicas inside one test | 0.5 |
| EXC-118.3 | Sample two-replica test in CI | 0.5 |
| EXC-118.4 | Automated test of the vertical slice with the fake Telegram | 0.5 |

### EXC-119 Configuration, logging, health, graceful shutdown

Role: Dev. Estimate: 2 person-days. Depends on: EXC-102, EXC-113.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-119.1 | Configuration from environment variables | 0.5 |
| EXC-119.2 | slog logging that follows the conventions | 0.5 |
| EXC-119.3 | `/healthz`, `/readyz` and `/metrics` | 0.5 |
| EXC-119.4 | Graceful shutdown on SIGTERM, with a test | 0.5 |

### EXC-120 Development environment and developer guide

Role: Dev. Estimate: 2 person-days. Depends on: EXC-119.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-120.1 | Development Compose file with no fixed default password | 0.5 |
| EXC-120.2 | Sample data | 0.5 |
| EXC-120.3 | Developer guide | 0.5 |
| EXC-120.4 | A newcomer gets it running within 10 minutes; fix what blocked them | 0.5 |

## E0.10 Test infrastructure

### EXC-125 Short test strategy

Role: QA. Estimate: 1 person-days. Depends on: EXC-063.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-125.1 | Test pyramid and how to run tests | 0.5 |
| EXC-125.2 | Flaky test policy, the rule that new features come with tests, the names of the 13 gates | 0.5 |

### EXC-126 Fake Telegram Bot API

Role: QA. Estimate: 1.5 person-days. Depends on: EXC-060.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-126.1 | Fake server that records requests with timestamps | 0.5 |
| EXC-126.2 | Injection of 429, 5xx, timeouts and delays; query API for tests | 0.5 |
| EXC-126.3 | Container image and a sample test that sends 1 message and reads it back | 0.5 |

### EXC-127 Property test spike and random schedule generator

Role: QA. Estimate: 1 person-days. Depends on: EXC-060.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-127.1 | Evaluate the rapid library and record the conclusion | 0.5 |
| EXC-127.2 | Random schedule generator: layers, rotation, time zones, overrides | 0.5 |

### EXC-128 Minute-by-minute on-call schedule oracle

Role: QA. Estimate: 1 person-days. Depends on: EXC-127, EXC-129.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-128.1 | Reference calculator, minute by minute | 0.5 |
| EXC-128.2 | Run it on 5 hand-written schedules, check by eye, save as regression cases | 0.5 |

### EXC-129 DST semantics specification

Role: QA. Estimate: 1.5 person-days. Depends on: EXC-096.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-129.1 | Rules: local time with an IANA zone, nonexistent time, repeated time | 0.5 |
| EXC-129.2 | Answers for the 20 cases of ADR-0013 | 0.5 |
| EXC-129.3 | Review and approval | 0.5 |

## E0.11 Opsgenie tool

### EXC-144 Convert the "who was on call when" history

Role: Dev. Estimate: 0.5 person-days. Depends on: EXC-137.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-144.1 | Convert the history for a user-chosen time range to neutral JSON | 0.25 |
| EXC-144.2 | Schema validation and tests on fake data | 0.25 |

## E0.12 Baseline score measurement

### EXC-145 Monthly score measurement workflow

Role: DevOps. Estimate: 1 person-days. Depends on: EXC-070.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-145.1 | Workflow that runs `criticality_score -depsdev-disable`, Scorecard and the project's own script | 0.5 |
| EXC-145.2 | Write scores and raw signals to `docs/metrics/`; commit the first month's result as measured | 0.5 |

### EXC-146 Run the real binary to check the three issue signals

Role: DevOps. Estimate: 0.5 person-days. Depends on: EXC-145.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-146.1 | Run the `criticality_score` binary once on the repository | 0.25 |
| EXC-146.2 | Record whether the three issue signals return 0; correct the target table if not | 0.25 |

### EXC-147 Target table and success metrics

Role: PM. Estimate: 1 person-days. Depends on: EXC-001, EXC-145.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-147.1 | `docs/metrics/targets.md`: quarterly targets per signal from the canonical numbers table, with the conditions of the 0.4 target | 0.5 |
| EXC-147.2 | Measurement source and frequency for each success metric; link from `ROADMAP` | 0.5 |
