# Backlog

This is the public task list of Excubitor (working name), an open-source, self-hosted platform for on-call and incident management. It holds every planned task from the first commit to the last milestone on the roadmap: 407 tasks and 1,144.5 person-days.

**Status: design stage. No code exists yet, and no task has started.** Work starts on 2027-01-04. The tasks are not GitHub Issues yet; see [Turning the backlog into GitHub Issues](#turning-the-backlog-into-github-issues).

Related documents:

- [ROADMAP.md](../ROADMAP.md): milestone scope, exit criteria, target dates, confidence and staffing scenarios. This file does not repeat them.
- [implementation-analysis.md](implementation-analysis.md): the reasoning behind scope, technology and estimates.
- [threat-model.md](threat-model.md): the security controls that many tasks implement.
- [adr/](adr/README.md): architecture decision records that tasks refer to by number.
- [work-breakdown.md](work-breakdown.md): every M0 task broken into subtasks of half a day or less.
- [work-breakdown-m1a.md](work-breakdown-m1a.md): every M1a task broken into subtasks of half a day.
- [CONTRIBUTING.md](../CONTRIBUTING.md): how to contribute.

## Contents

- [How to read this file](#how-to-read-this-file)
- [Conventions](#conventions)
- [Summary](#summary)
- [M0 Foundation](#m0-foundation)
- [M1a Alpha](#m1a-alpha)
- [M1b Beta](#m1b-beta)
- [M1c Full paging core](#m1c-full-paging-core)
- [M2 Incident coordination](#m2-incident-coordination)
- [M3 Platform](#m3-platform)
- [M4 Mobile](#m4-mobile)
- [M5 Learning](#m5-learning)
- [M6 Extensions](#m6-extensions)
- [Cross-milestone task](#cross-milestone-task)
- [Newcomer-friendly tasks](#newcomer-friendly-tasks)
- [Turning the backlog into GitHub Issues](#turning-the-backlog-into-github-issues)

## How to read this file

The backlog is grouped by milestone, then by epic. Each milestone has one section, and each epic has one table with one row per task.

| Column | Meaning |
| --- | --- |
| ID | The task ID, `EXC-nnn`. It never changes and is never reused |
| Task | A short title. It becomes the issue title |
| Role | The kind of work, not a person. See [Roles](#roles) |
| Est. | The estimate in person-days, without contingency |
| Priority | P0, P1 or P2. See [Priorities](#priorities) |
| Depends on | Tasks that must be done first |
| Done when | The acceptance criteria. Each one can be checked by a test, an artifact or a public record |
| Newcomer | "Yes" marks a task suited to a first contribution. An empty cell means the task is not open to newcomers |

Three things to keep in mind:

- **Estimates are not dates.** The roadmap turns the totals below into target dates by adding a stated contingency and walking a working-day calendar. See [How the dates are calculated](../ROADMAP.md#how-the-dates-are-calculated).
- **Community contributions are not counted in the estimates.** A task marked for newcomers still carries its full estimate, because nothing guarantees that someone will take it.
- **M2 to M6 are coarse.** They list epics and large tasks only, and their estimates have low confidence. See [Estimates](#estimates).

Requirement IDs such as A1, B6, F5 or N14 refer to the requirement sets in [requirements-and-differentiators.md](../requirements-and-differentiators.md) and [implementation-analysis.md](implementation-analysis.md). IDs such as Q1 or Q9 are open decisions for the project owner, listed in [implementation-analysis.md](implementation-analysis.md). `<org>/<repo>` is a placeholder: the GitHub organization and repository name are not decided. Maintainers are "(to be added)".

## Conventions

### Task IDs

Each milestone owns a range of IDs, and each epic owns a sub-range inside it. Gaps are left on purpose so that new tasks fit without renumbering.

| Range | Used for |
| --- | --- |
| EXC-001 to EXC-149 | M0 Foundation |
| EXC-150 to EXC-299 | M1a Alpha |
| EXC-300 to EXC-449 | M1b Beta |
| EXC-450 to EXC-599 | M1c Full paging core |
| EXC-600 to EXC-699 | M2 Incident coordination |
| EXC-700 to EXC-799 | M3 Platform |
| EXC-800 to EXC-849 | M4 Mobile |
| EXC-850 to EXC-899 | M5 Learning |
| EXC-900 to EXC-949 | M6 Extensions |
| EXC-950 to EXC-954 | Recurring work that starts in M0. Not estimated as tasks |
| EXC-980 to EXC-999 | Recurring and cross-milestone work in M2 to M6 |

Epic IDs have the form `E<milestone>.<number>`, for example E0.6 or E1b.7.

### Priorities

| Priority | Meaning |
| --- | --- |
| P0 | Needed for an exit criterion of the milestone, or a Must requirement |
| P1 | A Should requirement, or work whose delay does not block the milestone |
| P2 | A Could requirement. Done when there is room |

No P0 task in M0 or M1 depends on a task of lower priority. A script checks this.

### Estimates

An estimate is the number of person-days for one engineer experienced in the role of the task. It includes the task's own tests and excludes contingency.

- **M0 and M1:** the roles that estimated the work report an error of ±25–30%. No velocity has been measured yet. With baseline staffing, one person does all eight roles; no factor is applied for work outside that person's main skill. EXC-011 reviews the thinnest estimates.
- **M2 to M6:** no role has estimated the code bottom-up. The figures are a frame set by the backlog group and are a lower bound. They are re-estimated after beta (EXC-445) and at the start of each milestone (EXC-987).

### Dependencies

- `EXC-nnn` is a single task.
- In M1, `M0: E0.x` means the task depends on an M0 epic. EXC-045 replaces these with specific task IDs when the backlog is imported as issues.
- In M2 to M6, a range such as `EXC-315–329 (E1b.2)` means the task depends on a whole epic of an earlier milestone.
- A few dependencies are conditions and not tasks, for example "at least 2 maintainers".

### Roles

| Role | Kind of work |
| --- | --- |
| BA | Business analysis: requirements, specifications, acceptance criteria |
| Dev | Development |
| DevOps | CI, build, release, packaging |
| PM | Project and community management |
| QA | Test strategy, test infrastructure, quality gates |
| SA | Solution architecture: ADRs, spikes, core designs |
| Sec | Security |
| SRE | Reliability, observability, operations |

### Exit criteria and fallback rules

Milestone exit criteria are in the [roadmap](../ROADMAP.md#exit-criteria). They come in two kinds. Technical criteria are proven by the project itself. Adoption criteria need outside people. A task that carries an adoption criterion states its fallback rule in the "Done when" column, so that a milestone cannot wait forever.

### License

Every task delivers code under Apache-2.0 and documentation under CC BY 4.0, including OIDC, RBAC, audit log and the Terraform provider. No task creates a commercial edition. Contributions are accepted under DCO 1.1, with no CLA.

## Summary

The program has 407 tasks and 1,144.5 person-days. M0 and M1 together are 292 tasks and 535.5 person-days; M2 to M6 are 115 tasks and 609 person-days, a lower bound with no independent estimate.

| Milestone | Version | Tasks | Person-days | P0 | P1 | P2 | Newcomer-friendly tasks |
| --- | --- | ---: | ---: | ---: | ---: | ---: | ---: |
| [M0 Foundation](#m0-foundation) | v0.1.x, preview | 106 | 129.5 | 113 | 16 | 0.5 | 4 |
| [M1a Alpha](#m1a-alpha) | v0.2.0, pre-release | 65 | 136.5 | 132.5 | 4 | 0 | 4 |
| [M1b Beta](#m1b-beta) | v0.3.0, pre-release | 78 | 168.5 | 151 | 17.5 | 0 | 5 |
| [M1c Full paging core](#m1c-full-paging-core) | v0.4.0, stable 0.x | 43 | 101 | 80 | 20 | 1 | 6 |
| [M2 Incident coordination](#m2-incident-coordination) | v0.5.0 | 29 | 140 | 103 | 32 | 5 | 6 |
| [M3 Platform](#m3-platform) | v0.6.0; v1.0.0 when its conditions are met | 28 | 137 | 77 | 40 | 20 | 8 |
| [M4 Mobile](#m4-mobile) | next MINOR | 20 | 121 | 105 | 16 | 0 | 2 |
| [M5 Learning](#m5-learning) | next MINOR | 17 | 98.5 | 68.5 | 21 | 9 | 7 |
| [M6 Extensions](#m6-extensions) | next MINOR | 20 | 112.5 | 7 | 37.5 | 68 | 4 |
| [Cross-milestone task](#cross-milestone-task) (EXC-987) | | 1 | counted above | | | | 0 |
| **M0 + M1** | | **292** | **535.5** | | | | **19** |
| **M2 to M6** | | **115** | **609** | | | | **27** |
| **Whole program** | | **407** | **1,144.5** | **837** | **204** | **103.5** | **46** |

The P0, P1 and P2 columns are person-days. By task count: 313 tasks are P0, 73 are P1 and 21 are P2. EXC-987 is one task of 5 person-days that recurs at the start of M2, M3, M4, M5 and M6; its effort is split evenly, 1 person-day into each of those milestones.

M0 contains three minimal chains that ship before the rest of the milestone. Each chain is a set of target tasks plus everything they depend on.

| Chain inside M0 | Result | Tasks (cumulative) | Person-days (cumulative) |
| --- | --- | ---: | ---: |
| Up to M0a | Repository foundation and signing chain; no release | 20 | 19 |
| Up to v0.1.0 (M0x) | Opsgenie raw capture tool | 26 | 25 |
| Up to v0.1.1 | Conversion to neutral JSON | 34 | 36.5 |
| All of M0 | Foundation | 106 | 129.5 |

The tasks in each chain are listed under [M0 Foundation](#m0-foundation). Target dates for every row above are in the [roadmap](../ROADMAP.md#milestones).

## M0 Foundation

M0 builds the public repository, the signed release chain, the architecture decisions, the code skeleton and the test infrastructure, and ships the Opsgenie tool. It has no paging feature. Most M0 tasks need repository admin rights or an architecture decision, so few are open to newcomers.

Version: v0.1.x, preview. 106 tasks, 129.5 person-days. Scope, exit criteria and target dates: [roadmap](../ROADMAP.md#exit-criteria).

| Epic | IDs | Tasks | Person-days |
| --- | --- | ---: | ---: |
| E0.1 Decisions, governance, continuity | 001–014 | 11 | 8 |
| E0.2 Public repository, license, community files | 015–029 | 10 | 10.5 |
| E0.3 Minimal English documentation and launch announcement | 030–039 | 5 | 5.5 |
| E0.4 Requirement baseline and backlog | 040–049 | 6 | 8.5 |
| E0.5 Design partners and migration fixtures | 050–059 | 8 | 8.5 |
| E0.6 CI and baseline supply-chain security | 060–079 | 17 | 17 |
| E0.7 Signed release chain and the two-week train | 080–089 | 5 | 5 |
| E0.8 Architecture | 090–109 | 15 | 23.5 |
| E0.9 Code skeleton and vertical slice | 110–124 | 11 | 20 |
| E0.10 Test infrastructure | 125–134 | 5 | 6 |
| E0.11 Opsgenie tool | 135–144 | 10 | 14.5 |
| E0.12 Baseline score measurement | 145–149 | 3 | 2.5 |
| **Total** | | **106** | **129.5** |

Minimal chains inside M0, in the order they are worked on:

- **Up to M0a** (19 person-days): EXC-001, EXC-002, EXC-007, EXC-010, EXC-015, EXC-016, EXC-018, EXC-060, EXC-061, EXC-062, EXC-063, EXC-066, EXC-067, EXC-072, EXC-073, EXC-074, EXC-080, EXC-081, EXC-082, EXC-083.
- **Added for v0.1.0** (6 person-days): EXC-024, EXC-056, EXC-057, EXC-084, EXC-104, EXC-137.
- **Added for v0.1.1** (11.5 person-days): EXC-135, EXC-136, EXC-138, EXC-139, EXC-140, EXC-141, EXC-142, EXC-143.

### E0.1 Decisions, governance, continuity

IDs EXC-001 to EXC-014. 11 tasks, 8 person-days.

| ID | Task | Role | Est. | Priority | Depends on | Done when | Newcomer |
| --- | --- | --- | ---: | --- | --- | --- | --- |
| EXC-001 | Decision page for the project owner (Q1–Q14) | PM | 0.5 | P0 | None | All fourteen open owner decisions are either marked "decided" with a date or have a deadline. Q1 (staffing scenario, start dates of the second and third engineer) and Q2 (name, `<org>/<repo>`) are decided before the repository is created; deadline 2027-01-05. The outcome is recorded as a decision ADR. |  |
| EXC-002 | Name collision check and name reservation | PM | 0.5 | P0 | EXC-001 | A table of lookup results (GitHub organization, domain, Go package, image, preliminary trademark search) is in the repository. The GitHub organization name is reserved. |  |
| EXC-003 | `GOVERNANCE.md` | PM | 1.5 | P0 | EXC-001, EXC-015 | Merged. Covers: roles and how decisions are made; succession clause; commitment N6 (SSO, RBAC, audit log and Terraform always stay in the open-source edition, no commercial directory); no license change without contributor consent; commitment N22, no telemetry; a commitment not to inflate metrics. People's names read "(to be added)". |  |
| EXC-004 | `MAINTAINERS.md` | PM | 0.5 | P0 | EXC-003 | The file has columns for area, organization and status. Every name cell reads "(to be added)" until Q8 is decided. No email addresses or personal information. |  |
| EXC-005 | ADR template, ADR-0001 and RFC template | SA | 1 | P0 | EXC-015 | `docs/adr/0000-template.md`, `docs/rfcs/0000-template.md` and ADR-0001 (the ADR process; Go 1.27 with `go.mod` set to 1.26; PostgreSQL 16 or later) are merged. A list says which kinds of change require an RFC. |  |
| EXC-006 | `CODE_OF_CONDUCT.md` and a reporting channel | PM | 0.5 | P0 | EXC-015 | GitHub recognizes the file on the Community tab. The reporting channel is a private channel chosen by the project owner in Q8. The handler reads "(to be added)". No personal email address. |  |
| EXC-007 | Continuity plan and second owner | PM | 1.5 | P0 | EXC-002, EXC-015 | The GitHub organization has 2 owners, both with two-factor authentication, before v0.1.0 (risk R2). The asset inventory has no item held under a personal name. A handover runbook is merged. Fallback rule: if Q8 is still open when v0.1.0 is ready, release anyway, state "one owner" in the release notes, and this item becomes an M0 exit criterion. |  |
| EXC-008 | Exit criteria review for M0a, M0x and M0 | PM | 0.5 | P0 | EXC-003, EXC-007, EXC-017, EXC-019, EXC-022, EXC-051, EXC-053, EXC-083, EXC-084, EXC-101, EXC-103, EXC-113, EXC-118, EXC-143, EXC-145 | Three records in the repository, one per milestone. Each technical criterion and each adoption criterion in the roadmap has evidence (PR link, CI run, Release) or is marked "not met" with the reason and the fallback rule applied. |  |
| EXC-009 | Measure velocity after 6 weeks and update `ROADMAP` | PM | 0.5 | P0 | EXC-022, EXC-045 | Closed person-days are compared with the estimate for the first 6 weeks. If velocity differs by more than 15% from the assumption of the date calculation script: fix the parameters, rerun the script, and change every target date through a PR that records the reason in the date-change history table. |  |
| EXC-010 | Personal identifier sweep before going public | PM | 0.5 | P0 | EXC-001 | A list of every place that holds a name, handle, email address or personal profile link in the files to be pushed (design document bylines, `CONTRIBUTING.md`, `CODEOWNERS`) and in the local git history. The project owner decides each one in Q14. Afterwards, searching the file tree and the history to be pushed for `@` and for people's names finds nothing outside the approved places. Maintainers read "(to be added)". |  |
| EXC-011 | Developer confirmation of thin estimates | Dev | 0.5 | P0 | None | Seven groups of tasks have a developer confirmation or a new number: EXC-137–141 and 144 (export tool), EXC-176, EXC-241–242, EXC-343, EXC-344, EXC-454, and all of E1c.1. New numbers are entered in the backlog scripts; the date calculation is rerun before `ROADMAP` is published. |  |

### E0.2 Public repository, license, community files

IDs EXC-015 to EXC-029. 10 tasks, 10.5 person-days.

| ID | Task | Role | Est. | Priority | Depends on | Done when | Newcomer |
| --- | --- | --- | ---: | --- | --- | --- | --- |
| EXC-015 | Create the organization, the public repository and the first commit | DevOps | 0.5 | P0 | EXC-002, EXC-010 | The repository is public at `<org>/<repo>`. The first commit holds only `LICENSE`, `NOTICE` and a status README: no code yet; Apache-2.0 license; baseline staffing does not meet the Opsgenie deadline of 2027-04-05. Design documents are pushed only after EXC-010 and EXC-031. The local git history is not pushed as it is. The Go module path and the image path use `<org>/<repo>`. |  |
| EXC-016 | License file set and DCO | PM | 0.5 | P0 | EXC-015 | GitHub recognizes SPDX `Apache-2.0`. `NOTICE`, `DCO` (verbatim DCO 1.1), `LICENSES/Apache-2.0.txt` and `LICENSES/CC-BY-4.0.txt` exist. The README states: code under Apache-2.0, documentation under CC BY 4.0, sample code in documentation under Apache-2.0; every commit needs `git commit -s`; no CLA. Done on the same day as EXC-015. No outside PR is merged before EXC-073 runs. |  |
| EXC-017 | `TRADEMARKS.md` | PM | 0.5 | P0 | EXC-002, EXC-015 | Merged. Covers four points: uses allowed without asking; uses that need permission; forks must rename; a commitment not to use the trademark to block legitimate forks. |  |
| EXC-018 | `SECURITY.md` and Private Vulnerability Reporting | Sec | 1 | P0 | EXC-015 | `SECURITY.md` is at the repository root, with no email line and no mention of a second channel. The only vulnerability reporting channel is GitHub Private Vulnerability Reporting. PVR is enabled; a test report arrives. The response time is stated in days, at most 14. |  |
| EXC-019 | `CONTRIBUTING.md` | PM | 1.5 | P0 | EXC-060, EXC-073 | Replaces the existing draft. Covers: environment setup, `git commit -s`, the inbound = outbound rule, no CLA, PR conventions, the test requirement for new features, a request to fill in the Company field. An English and a Vietnamese version exist with the same content; which one is canonical follows the project language policy (decision Q3). A newcomer who follows the document opens a valid PR within 30 minutes. |  |
| EXC-020 | Issue forms, PR template, `CODEOWNERS` | DevOps | 1 | P0 | EXC-015 | Opening a new issue shows these forms: bug, feature proposal, alert source request, migration report, RFC. `config.yml` sends questions to Discussions and vulnerabilities to PVR. New PRs get the template. `CODEOWNERS` uses organization teams, not personal accounts. |  |
| EXC-021 | `SUPPORT.md` and community channel | PM | 1 | P1 | EXC-006, EXC-015 | Discussions is enabled with four categories. `SUPPORT.md` says where to ask, commits to a first response within 2 working days, and lists supported versions. A test question gets an answer. The README links to the channel. |  |
| EXC-022 | Public `ROADMAP` | PM | 1.5 | P0 | EXC-001, EXC-011, EXC-015 | The file is at the repository root, in English and Vietnamese, with numbers taken exactly from the canonical numbers table of the plan. Every milestone from M0a to M6 has a target date and a "no later than" date in three columns for 1, 2 and 3 engineers, exit criteria, a confidence level with its definition, and the contingency used; the start date of the second and third engineer is stated. It states that "dates for M2–M6 have no independent estimate yet". It states plainly: baseline staffing does not meet the Opsgenie deadline of 2027-04-05, and only the export tool ships before it. The criticality score of 0.4 is written as a conditional target with all its conditions; no date is set for 1 engineer. A date-change history table exists. |  |
| EXC-023 | Project board, GitHub Milestones and labels | PM | 2 | P0 | EXC-015 | The public Project is visible without signing in. GitHub Milestones exist for M0, M1a, M1b, M1c and M2–M6, with target dates from the `ROADMAP` column of the scenario chosen in Q1. `labels.yml` and a sync workflow exist; the repository labels match the file. |  |
| EXC-024 | "Migrating from Opsgenie" page | PM | 1 | P0 | EXC-015 | Published before 2027-01-15. It states: before 2027-04-05 only the export tool exists; the tool's target date and the sentence "if it ships after 2027-04-02 it no longer helps people who have not saved their data"; the importer from the export file is a Should at beta; the gap between the deadline and alpha and beta in each scenario. It explains how to keep your own data without depending on the project. No sentence promises a replacement before the deadline. It links to the vendor's end-of-service page; API details are marked "unverified". |  |

### E0.3 Minimal English documentation and launch announcement

IDs EXC-030 to EXC-039. 5 tasks, 5.5 person-days.

| ID | Task | Role | Est. | Priority | Depends on | Done when | Newcomer |
| --- | --- | --- | ---: | --- | --- | --- | --- |
| EXC-030 | Update the English and Vietnamese README | PM | 0.5 | P0 | EXC-001, EXC-015 | Both READMEs have the same content. They carry the preview maturity label and the real status (no paging feature yet), and link to `ROADMAP`, `SECURITY.md` and `CONTRIBUTING.md`. Which version is canonical follows the project language policy until the project owner answers Q3. |  |
| EXC-031 | Correct the wording of the project documents | BA | 2.5 | P0 | EXC-001, EXC-010 | The project owner has approved Q4 and Q7. The README and the three design documents, in both languages, no longer contain: a promise or invitation to meet the Opsgenie deadline; "46–58 person-weeks" and the old effort table; "paging core in 10–12 weeks"; "a small, measurable investment"; "license undecided, Apache-2.0 or AGPL-3.0"; unconditional "no duplicate sends" and "never loses an alert"; a single 99.95% figure; NATS; "about 15 weeks"; "every phase is usable in production"; "generate the Terraform provider and CLI from one spec"; "one Docker Compose command"; PostgreSQL 15; "Slack as an equal" in the first release. Replacement numbers come from the canonical numbers table. The PR includes a checklist that maps each item. Done before the design documents are pushed to the public repository. |  |
| EXC-032 | Vietnamese–English glossary | BA | 0.5 | P1 | EXC-015 | A table in the repository covers the terms of requirement sets A–F and N. The READMEs in both languages use it consistently. | Yes |
| EXC-033 | Launch announcement | PM | 1 | P1 | EXC-022, EXC-030, EXC-084 | A post in Vietnamese and English: the problem, the real status, how to take part. It gives no date that is not in `ROADMAP`. Posted on the day of the release train that ships v0.1.0. |  |
| EXC-034 | Bilingual versions of the governance files | PM | 1 | P1 | EXC-003, EXC-006, EXC-017, EXC-021 | `GOVERNANCE.md`, `SUPPORT.md`, `TRADEMARKS.md` and `CODE_OF_CONDUCT.md` exist in English and Vietnamese with the same content. Which version is canonical follows the project language policy until the project owner answers Q3. | Yes |

### E0.4 Requirement baseline and backlog

IDs EXC-040 to EXC-049. 6 tasks, 8.5 person-days.

| ID | Task | Role | Est. | Priority | Depends on | Done when | Newcomer |
| --- | --- | --- | ---: | --- | --- | --- | --- |
| EXC-040 | First segments and personas | BA | 1 | P0 | None | One page in the repository: three ranked segments, the "old tool" of each group, and the conditions for calling it replaced. Approved by the project owner. |  |
| EXC-041 | M1a scope document | BA | 0.5 | P0 | EXC-001, EXC-040 | The list of what alpha includes and excludes matches the plan (Telegram and email; CEL and presets; single-layer schedule plus overrides; no Slack, no importer, no web UI). Each item that was cut names the milestone that brings it back. Published in the repository. |  |
| EXC-042 | Acceptance criteria for A1, B1, B6, B9, F1 | BA | 2 | P0 | None | Each requirement has a settled interpretation and at least one criterion that an automated test can check. |  |
| EXC-043 | Specification of N8–N12 | BA | 2 | P0 | None | Five requirements (local accounts and tokens; chat account linking; self-monitoring; test page and delivery log; upgrade and backup) have a specification and acceptance criteria. Approved by the project owner. |  |
| EXC-044 | Add N13–N25 to the requirement set | BA | 1 | P1 | EXC-043 | Each requirement N13–N25 has a description, a source, a milestone and at least one acceptance criterion in the requirements document. The MoSCoW table per release is in the repository. |  |
| EXC-045 | Import the backlog and the requirements as issues | PM | 2 | P0 | EXC-023, EXC-041 | Every M0 task and every P0 task of M1a has an issue with its EXC ID, milestone, priority, epic and dependencies; dependencies from M1 on M0 use specific task IDs in place of epic IDs, and a cycle check then runs across all three backlogs. The 67 requirements (49 original, 18 new) have exactly one issue each. Newcomer-friendly tasks carry the `good first issue` label. |  |

### E0.5 Design partners and migration fixtures

IDs EXC-050 to EXC-059. 8 tasks, 8.5 person-days.

| ID | Task | Role | Est. | Priority | Depends on | Done when | Newcomer |
| --- | --- | --- | ---: | --- | --- | --- | --- |
| EXC-050 | Interview script and configuration collection form | BA | 1 | P0 | EXC-040 | A 30-minute question set and a form for collecting anonymized configuration. Tried with 1 team and corrected. |  |
| EXC-051 | Recruit 3–5 design partner teams | PM | 3 | P0 | EXC-050 | Adoption criterion: at least 3 teams accept in writing; among them at least 2 use Telegram, 1 uses Grafana OnCall OSS and 1 uses Opsgenie. Anonymized interview notes are stored. Fallback rule: if the count is short at the release train that reaches M0, record the actual number and mix of teams in the EXC-008 record and in `ROADMAP`; M0 still closes and the confidence of M1a drops one level. |  |
| EXC-052 | Export anonymizer and `testdata/` scanner | QA | 1.5 | P0 | EXC-135 | Run on an export: no names, email addresses, phone numbers or internal URLs remain; schedule and escalation structure is unchanged. Tests exist. A CI script scans `testdata/` for email, phone number and internal domain patterns; any hit turns CI red. |  |
| EXC-053 | Opsgenie fixtures in `testdata/` | QA | 0.5 | P0 | EXC-052, EXC-057 | At least 3 anonymized fixtures (simple; multi-layer; with overrides and DST), each with its source and collection date. The data provider approves the anonymized file before it is committed. If no real source exists: fill in with hand-built fixtures and say so. This is an exit criterion of M0, not of v0.1.0; the raw capture must exist before 2027-04-05 (EXC-057). |  |
| EXC-054 | Grafana OnCall fixtures | QA | 1 | P1 | EXC-050 | At least 3 anonymized fixtures, with 30 days of "who was on call when" data, from a partner or from a self-hosted OSS instance. Source and collection date are recorded. |  |
| EXC-055 | PagerDuty fixtures | QA | 0.5 | P2 | EXC-050 | At least 3 anonymized fixtures, with source and collection date. If no source exists, say so and move the task to M3 with the PagerDuty importer. |  |
| EXC-056 | Find a real Opsgenie account for testing | PM | 0.5 | P0 | EXC-015 | A public call in the repository, and direct requests to known teams, in the first week. A yes or no answer exists before 2027-01-22. If the answer is no: EXC-142 is labeled "experimental". |  |
| EXC-057 | Raw capture on a real Opsgenie account before the deadline | QA | 0.5 | P0 | EXC-056, EXC-137 | Run the raw capture mode of EXC-137 on at least 1 real account (target 3) before v0.1.0 is released; bugs found are fixed. The capture stays with the data provider or in private storage, never in the repository. If no account is available before 2027-01-22: v0.1.0 is labeled "experimental, not run on a real account"; the EXC-053 fixtures are hand-built. |  |

### E0.6 CI and baseline supply-chain security

IDs EXC-060 to EXC-079. 17 tasks, 17 person-days.

| ID | Task | Role | Est. | Priority | Depends on | Done when | Newcomer |
| --- | --- | --- | ---: | --- | --- | --- | --- |
| EXC-060 | Build skeleton: `go.mod`, Makefile, pinned tools | DevOps | 2 | P0 | EXC-015 | `go.mod` states `go 1.26`, toolchain 1.27. On a clean machine `make lint test build` produces a binary that prints its version. Tool versions are pinned. |  |
| EXC-061 | Harden the GitHub organization | Sec | 0.5 | P0 | EXC-015 | The organization requires two-factor authentication. The default member permission is read-only. |  |
| EXC-062 | Ruleset and repository security settings | DevOps | 1 | P0 | EXC-015 | Direct pushes to `main` are rejected. Squash only. PRs and status checks are required; 0 approvals until a second maintainer exists, then 1 approval (EXC-449). Force pushes and branch deletion are blocked. A ruleset covers `v*` tags. Secret scanning, push protection and Dependabot alerts are on; pushing a fake secret is blocked. |  |
| EXC-063 | Core CI workflow | DevOps | 2 | P0 | EXC-060 | PRs have three required checks: lint, test, build. Tests run `go test -race -shuffle=on` with a per-package coverage report. Workflow-level `permissions` are read-only; every action is pinned to a SHA; actionlint runs; `pull_request_target` is not used. The run takes under 10 minutes. |  |
| EXC-064 | Lint configuration and package dependency rules | Dev | 1.5 | P0 | EXC-063 | golangci-lint enables depguard, forbidigo, gosec and gofumpt. CI turns red when a hot path package imports `incident` or when a pure package imports pgx. |  |
| EXC-065 | PostgreSQL matrix in CI | DevOps | 1.5 | P0 | EXC-063, EXC-111 | PRs run PostgreSQL 16 and 19; nightly runs cover 16, 17, 18 and 19. A sample test runs a migration and a query and passes on all four versions. |  |
| EXC-066 | CodeQL and dependency review | DevOps | 1 | P0 | EXC-063 | SARIF results appear on the Security tab. A PR that adds a dependency with a known vulnerability is blocked. |  |
| EXC-067 | Vulnerability and secret scanning | Sec | 1 | P0 | EXC-063 | govulncheck and osv-scanner run on PRs and daily; gitleaks runs on PRs. All three are required status checks. |  |
| EXC-068 | Dependency policy and license check | Sec | 1 | P1 | EXC-066 | A document states the criteria for accepting a new dependency. CI turns red when a dependency with a license outside the allow-list is added. `go mod verify` runs in CI; the `npm ci --ignore-scripts` rule is written down for the web part (applied in EXC-452). `THIRD_PARTY_LICENSES` is generated, with a separate line for River (MPL-2.0). |  |
| EXC-069 | SPDX header check in CI | DevOps | 0.5 | P1 | EXC-063 | A source file without the line `SPDX-License-Identifier: Apache-2.0` turns CI red. | Yes |
| EXC-070 | Weekly Scorecard workflow | DevOps | 0.5 | P0 | EXC-062, EXC-063 | The workflow runs weekly and uploads SARIF. Per-check scores are public. The README carries the badge. |  |
| EXC-071 | Register for the Best Practices Badge | Sec | 0.5 | P1 | EXC-018 | Registered at bestpractices.dev; the in-progress badge is in the README. Each missing MUST criterion is an issue. |  |
| EXC-072 | Dependabot | DevOps | 0.5 | P0 | EXC-060 | `dependabot.yml` covers gomod, github-actions and docker; npm is enabled once a web directory exists. Updates are grouped, weekly, with a 7-day wait after a new version appears. The first automated update PR is open. |  |
| EXC-073 | PR title check and DCO check | DevOps | 1 | P0 | EXC-063 | A PR whose title breaks Conventional Commits is blocked. A PR with a commit that lacks `Signed-off-by` is blocked. |  |
| EXC-074 | release-please and changelog | DevOps | 1 | P0 | EXC-073 | Merging the release PR creates a tag and a `CHANGELOG.md` entry. The maintenance status of release-please is checked and recorded; if it is no longer maintained, the replacement is recorded. |  |
| EXC-075 | Versioning policy and 2027 release train calendar | DevOps | 1 | P0 | EXC-001, EXC-074 | `docs/versioning.md`: MINOR follows milestones, PATCH is a release train; the four maturity labels and the sentence for each; the pre-release flag for preview, alpha and beta; the conditions for v1.0.0; exceptions that ship outside the train calendar (security fixes, the export tool before the Opsgenie deadline). A script generates the 2027 train calendar; a train that falls on a holiday moves to the next working day. The 2027 Tet holiday dates are verified or clearly marked as an assumption. The README links to the page. |  |
| EXC-076 | Documentation link check in CI | DevOps | 0.5 | P1 | EXC-063 | A broken link in a Markdown file turns CI red. | Yes |

### E0.7 Signed release chain and the two-week train

IDs EXC-080 to EXC-089. 5 tasks, 5 person-days.

| ID | Task | Role | Est. | Priority | Depends on | Done when | Newcomer |
| --- | --- | --- | ---: | --- | --- | --- | --- |
| EXC-080 | GoReleaser configuration | DevOps | 1.5 | P0 | EXC-060, EXC-074 | `goreleaser release --snapshot` produces binaries for four platforms, a checksum file and an SPDX SBOM. |  |
| EXC-081 | Signing and provenance in the release workflow | Sec | 1 | P0 | EXC-080 | The workflow runs on `v*` tags: keyless cosign and `actions/attest-build-provenance`. The Release attaches `*.sigstore.json` and `*.intoto.jsonl`. `slsa-github-generator` is not used. The documentation claims SLSA Build L2 only. |  |
| EXC-082 | Artifact verification guide | Sec | 0.5 | P0 | EXC-081 | Following the guide on a clean machine, `cosign verify` and `gh attestation verify` both pass. |  |
| EXC-083 | `RELEASING.md` and release rehearsal | DevOps | 1 | P0 | EXC-081, EXC-082 | A step-by-step release runbook, including the rule not to release when nothing changed and the pre-release flag rule. One full rehearsal on a test tag: the artifacts of the test tag pass `cosign verify` and `gh attestation verify` on a clean machine; the test tag is deleted afterwards. |  |
| EXC-084 | Release v0.1.0: Opsgenie raw capture tool | DevOps | 1 | P0 | EXC-007, EXC-016, EXC-018, EXC-024, EXC-057, EXC-061, EXC-062, EXC-066, EXC-067, EXC-072, EXC-073, EXC-083, EXC-137 | GitHub Release v0.1.0, flagged pre-release (preview label), contains the raw capture command: binary, checksum, signature, SBOM, provenance; a one-page usage document exists. The release notes state: this version only saves data to your machine; it does not convert it and nothing can import it yet. On a clean machine, `cosign verify` and `gh attestation verify` pass by following the guide. Released outside the train calendar, as soon as the criteria are met. Adoption criterion: one person outside the team completes the verification; if not, the release notes say "not yet verified by an outside person". |  |

### E0.8 Architecture

IDs EXC-090 to EXC-109. 15 tasks, 23.5 person-days.

| ID | Task | Role | Est. | Priority | Depends on | Done when | Newcomer |
| --- | --- | --- | ---: | --- | --- | --- | --- |
| EXC-090 | ADR-0002: one binary, four roles | SA | 1 | P0 | EXC-005 | The ADR is accepted. It states what the `ingest`, `engine`, `notifier` and `api` roles each own, including the inbound chat gateway; the `--roles` flag; a separate pool per role. |  |
| EXC-091 | Postgres write-load spike | SA | 3 | P0 | EXC-060 | Reproducible measurements exist for two approaches (one job per event; inbox read in batches) at 500 events per second for 10 minutes on 2 vCPU: dead tuples, p99. The payload size used is recorded. The spike code and the run command are in the repository. |  |
| EXC-092 | ADR-0003 and 0004: hot path queue, scope of River | SA | 1 | P0 | EXC-005, EXC-091 | Both ADRs are accepted and cite the measurements of EXC-091. A sketch of the `platform/queue` interface exists. River is used only for background work, with no Pro features. |  |
| EXC-093 | ADR-0005: timers and periodic work without a leader | SA | 1 | P0 | EXC-005, EXC-091 | The ADR is accepted. It covers: the timer table, the 1-second scan cycle, the `due_at` and `executed_at` columns, behavior when a replica dies mid-tick, and how it runs through PgBouncer transaction mode. |  |
| EXC-094 | ADR-0006, 0007, 0008: delivery semantics, dedup, state machines | SA | 1 | P0 | EXC-001, EXC-090 | Three ADRs are accepted after the project owner approves Q7. They hold the 7-part idempotency key, the commitment "created exactly once, sent at least once", and the full state transition tables of alert group and notification. |  |
| EXC-095 | ADR-0009: multi-tenancy | SA | 1 | P0 | EXC-001, EXC-005 | The ADR is accepted: one organization per installation until 1.0. The rule that puts `organization_id` in unique keys and composite foreign keys is written down and machine-checkable. |  |
| EXC-096 | ADR-0013: on-call schedule algorithm and shift log | SA | 2 | P0 | EXC-005 | The ADR is accepted: a hand-written recurrence (DAILY, WEEKLY, INTERVAL, BYDAY) and `oncall_shift_log`. 20 DST test cases are written as a table. |  |
| EXC-097 | ADR-0012: time source | SA | 1 | P0 | EXC-093 | The ADR is accepted: a `Clock` interface, Postgres time read once per tick, no `now()` in business SQL. A table gives the time source of each timestamp column, including `received_at` on the ingest path (which does not run on ticks) and how clock skew is handled there. |  |
| EXC-098 | ADR-0010: daily partitions for `alert_event` | SA | 1 | P0 | EXC-091 | The ADR is accepted: daily partitions, created 7 days ahead, removed by dropping the partition, no foreign key pointing in. The partition drop spike moves to M1a. |  |
| EXC-099 | ADR on the Postgres failure model | SRE | 2 | P0 | EXC-001, EXC-005 | The ADR is accepted after the project owner approves Q7. It has a "failure → expected behavior" table of at least 10 rows: 503 with `Retry-After`, break-glass, storm protection on recovery, and the conditional "no alert lost" commitment (D8). |  |
| EXC-100 | ADR-0020 and the ADR on authentication, authorization and audit for M1 | Sec | 2 | P0 | EXC-001, EXC-005 | Both ADRs are accepted: token format and hashed storage, envelope encryption, key rotation; local accounts, a deny-by-default framework, audit writes. The data model uses a hash column in place of a token column. |  |
| EXC-101 | Threat model | Sec | 2 | P0 | EXC-090, EXC-104 | `docs/threat-model.md` is merged: data flow diagram, trust boundaries; each surface has threats, mitigations and a milestone; security requirements have IDs that PRs can reference. It has separate sections for signed ack links and for the OIDC issuer, and states whether the admin-configured SMTP server falls inside or outside N14. |  |
| EXC-102 | Observability conventions | SRE | 1 | P0 | EXC-015 | A conventions document: metric names, allowed labels, histogram buckets, required log fields. A linter or a test rejects labels outside the list. |  |
| EXC-103 | Core schema v0 | SA | 4 | P0 | EXC-092, EXC-093, EXC-094, EXC-095, EXC-096, EXC-098, EXC-100 | Draft DDL for the M1 tables runs cleanly on PostgreSQL 16 and 19. It includes the tables the original design lacked: timer, escalation run, `contact_method`, `chat_identity`, group event log, `idempotency_key`. The ERD is in the repository. |  |
| EXC-104 | Short threat model for the export tool | Sec | 0.5 | P0 | EXC-015 | One page in the repository before EXC-137 is written: the Opsgenie API key; export files that hold names, email addresses and phone numbers; TLS verification; the Opsgenie API as the only network destination. Each threat has a mitigation in the criteria of EXC-137 or EXC-141. |  |

### E0.9 Code skeleton and vertical slice

IDs EXC-110 to EXC-124. 11 tasks, 20 person-days.

| ID | Task | Role | Est. | Priority | Depends on | Done when | Newcomer |
| --- | --- | --- | ---: | --- | --- | --- | --- |
| EXC-110 | Repository and binary skeleton | Dev | 2 | P0 | EXC-060, EXC-090 | The tree has `cmd/`, `internal/`, `api/`, `migrations/`. `go build` produces one binary with the commands `serve` (flag `--roles`) and `migrate`. ADR-0015 is merged. |  |
| EXC-111 | Migration 0001 run by goose | Dev | 1 | P0 | EXC-098, EXC-110 | goose is embedded together with `rivermigrate`. Tables `organization`, `integration` and `alert_event` (daily partitions). The `migrate` command here is only a wrapper around goose and runs cleanly on an empty PostgreSQL 16 and 19. The migration lock, the schema version check and the auto-run rule are done in EXC-252. |  |
| EXC-112 | Check whether the collector counts pre-releases | DevOps | 0.5 | P1 | EXC-015 | A conclusion with evidence (reading the collector code or running it on a test repository) is recorded in `docs/versioning.md`. The pre-release flag rule does not change with the conclusion; the conclusion is used only to correct the release column of the criticality target table. |  |
| EXC-113 | Vertical slice: webhook to Telegram | Dev | 2 | P0 | EXC-092, EXC-111 | A `curl` of one alert delivers a message to Telegram. The event is written to `alert_event` before 202 is returned. Killing the process after the 202 and restarting it still sends the message. |  |
| EXC-114 | sqlc pipeline and store conventions | Dev | 2 | P0 | EXC-095, EXC-111 | A transaction helper exists. `organization_id` is the first parameter of every query. A query without `organization_id` turns CI red. A one-page conventions document exists. |  |
| EXC-115 | OpenAPI pipeline and API contract | Dev | 4 | P0 | EXC-110 | ADR-0014 is merged. The skeleton `api/openapi.yaml` stays inside the OpenAPI 3.1 subset that the generator handles correctly; the generator version is pinned. `make generate` produces the server stub and the Go client; changing the spec without regenerating turns CI red. Errors follow RFC 9457, pagination uses cursors, `Idempotency-Key` is supported. One sample resource supports full CRUD. |  |
| EXC-116 | `clock` package and a linter that forbids direct time calls | QA | 1 | P0 | EXC-064, EXC-097 | The `clock` package has a real and a fake implementation. Lint blocks `time.Now`, `time.Sleep` and `time.After` outside the `clock` package. CI checks that business SQL contains neither `now()` nor `CURRENT_TIMESTAMP`. A sample test advances the clock by 30 minutes and runs in under 1 second. |  |
| EXC-117 | Postgres harness: one database per test from a template | QA | 1.5 | P0 | EXC-063, EXC-111 | Migrations run once into the template. 100 empty integration tests run in parallel in under 60 seconds and do not depend on order. |  |
| EXC-118 | Test framework: fake notifier and two-replica helper | Dev | 2 | P0 | EXC-113, EXC-116, EXC-117, EXC-126 | The fake notifier records every send. A helper runs two replicas inside one test. A sample two-replica test runs in CI. The vertical slice of EXC-113 has an automated test that uses the fake Telegram. |  |
| EXC-119 | Configuration, logging, health, graceful shutdown | Dev | 2 | P1 | EXC-102, EXC-113 | Configuration comes from environment variables. Logging uses slog and follows the conventions of EXC-102. `/healthz`, `/readyz` and `/metrics` exist. SIGTERM does not drop work in progress, and a test proves it. |  |
| EXC-120 | Development environment and developer guide | Dev | 2 | P1 | EXC-119 | A Compose file for development and sample data. A newcomer who clones the repository has it running within 10 minutes by following the guide. The Compose file has no fixed default password. |  |

### E0.10 Test infrastructure

IDs EXC-125 to EXC-134. 5 tasks, 6 person-days.

| ID | Task | Role | Est. | Priority | Depends on | Done when | Newcomer |
| --- | --- | --- | ---: | --- | --- | --- | --- |
| EXC-125 | Short test strategy | QA | 1 | P0 | EXC-063 | `docs/testing.md` is merged: the test pyramid, how to run tests, the flaky test policy, the rule that new features come with tests. The 13 gates are named only; the detail is done in M1b. |  |
| EXC-126 | Fake Telegram Bot API | QA | 1.5 | P0 | EXC-060 | The fake server records requests with timestamps; it can inject 429, 5xx, timeouts and delays; it has a query API for tests. A sample test sends 1 message and reads it back. It runs as a separate container. |  |
| EXC-127 | Property test spike and random schedule generator | QA | 1 | P1 | EXC-060 | The rapid library is evaluated and the conclusion recorded. A random schedule generator (layers, rotation, time zones, overrides) works. |  |
| EXC-128 | Minute-by-minute on-call schedule oracle | QA | 1 | P1 | EXC-127, EXC-129 | The reference calculator runs on 5 hand-written sample schedules; the results are checked by eye and saved as regression cases. |  |
| EXC-129 | DST semantics specification | QA | 1.5 | P0 | EXC-096 | The specification is approved: local time is stored with an IANA time zone; a nonexistent time moves to the next valid instant; a repeated time takes the first occurrence. The 20 cases of ADR-0013 have answers. |  |

### E0.11 Opsgenie tool

IDs EXC-135 to EXC-144. 10 tasks, 14.5 person-days.

| ID | Task | Role | Est. | Priority | Depends on | Done when | Newcomer |
| --- | --- | --- | ---: | --- | --- | --- | --- |
| EXC-135 | Opsgenie entity model and neutral JSON schema | BA | 2 | P0 | None | A versioned JSON schema is in the repository and covers: users, teams, schedules, escalations, integrations, and the "who was on call when" history. A table maps Opsgenie entities to the schema. |  |
| EXC-136 | Acceptance criteria and "could not export" report template | PM | 1 | P0 | EXC-135 | A specification of the acceptance criteria for the conversion step and of the report format. A developer has received it and confirmed or corrected the code estimate (see EXC-011). |  |
| EXC-137 | Export command skeleton, Opsgenie API client and raw capture mode | Dev | 2.5 | P0 | EXC-060, EXC-104 | The command runs without PostgreSQL. Raw capture: store the unmodified API responses for users, teams, schedules, escalations, integrations and the "who was on call when" history in a directory, with a manifest file. The API key is read from an environment variable and never logged. Output files are created readable by the owner only; a personal data warning is shown; there is no flag to turn off TLS verification; no request goes to any destination other than the Opsgenie API (tested). Pagination and rate limits are handled. Tests run against a fake server. |  |
| EXC-138 | Export users and teams | Dev | 1.5 | P0 | EXC-136, EXC-137 | Converts from the raw capture, with no network. Output is valid against the schema of EXC-135 (checked automatically). Tests run on fake data. |  |
| EXC-139 | Export on-call schedules | Dev | 2 | P0 | EXC-136, EXC-137 | Exports all layers, rotations, time zones and overrides. Output is valid against the schema. Tests run on fake data. |  |
| EXC-140 | Export escalations and integrations | Dev | 1.5 | P0 | EXC-136, EXC-137 | Output is valid against the schema. Tests run on fake data. |  |
| EXC-141 | Report of what could not be exported | Dev | 0.5 | P0 | EXC-138, EXC-139, EXC-140 | Each object skipped during conversion has one line in the report with the reason; nothing is skipped silently. The report warns that the files hold personal data. |  |
| EXC-142 | Try the conversion step on a real capture | QA | 2 | P0 | EXC-057, EXC-141 | Convert at least 1 raw capture from a real Opsgenie account; bugs found are fixed; what could not be converted is in the report. If no real capture exists: label it "experimental" and say so in the documentation. |  |
| EXC-143 | Release v0.1.1: conversion to neutral JSON | DevOps | 1 | P0 | EXC-084, EXC-142 | GitHub Release v0.1.1 (pre-release flag, signed artifacts) adds the step that converts a raw capture to neutral JSON; it runs without network, so it still works after 2027-04-05. Documentation exists. The "Migrating from Opsgenie" page is updated to match the released version. |  |
| EXC-144 | Convert the "who was on call when" history | Dev | 0.5 | P1 | EXC-137 | The raw capture already includes the history (EXC-137). This task converts the history for a user-chosen time range to neutral JSON. Released in a patch after v0.1.1; not part of the M0x exit criteria. |  |

### E0.12 Baseline score measurement

IDs EXC-145 to EXC-149. 3 tasks, 2.5 person-days.

| ID | Task | Role | Est. | Priority | Depends on | Done when | Newcomer |
| --- | --- | --- | ---: | --- | --- | --- | --- |
| EXC-145 | Monthly score measurement workflow | DevOps | 1 | P0 | EXC-070 | The workflow runs `criticality_score -depsdev-disable` and Scorecard and writes the scores and raw signals to `docs/metrics/`. It also runs the project's own calculation script to get go_full and go_tool. A result file for the first month exists. Per-check Scorecard scores (including Branch-Protection with 0 approvals) are recorded as measured, not as expected. |  |
| EXC-146 | Run the real binary to check the three issue signals | DevOps | 0.5 | P0 | EXC-145 | The `criticality_score` binary runs once on the repository. The claim "the tool returns 0 for the three issue signals" is confirmed or refuted and recorded in `docs/metrics/`. If refuted: correct the target table and the yardstick (go_tool or go_full). |  |
| EXC-147 | Target table and success metrics | PM | 1 | P1 | EXC-001, EXC-145 | `docs/metrics/targets.md`: quarterly targets for each signal, taken exactly from the canonical numbers table. It states that go_tool ≥ 0.4 is a target, not reached and not certain to be reached; that it applies only with at least 2 full-time engineers, at least 2 maintainers and alpha released; and that quarters are counted from the actual alpha. For 1 engineer: no date is set; a single engineer does not reach it. Each success metric has a measurement source and a frequency. `ROADMAP` links to the file. |  |

### Recurring work that starts in M0

These items have no estimate of their own and are not counted in any total. Their cost is already inside the capacity deduction that the date calculation applies.

| ID | Work | Role | How the effort is accounted | Done each period when |
| --- | --- | --- | --- | --- |
| EXC-950 | Run the two-week release train | DevOps | 5% capacity deduction | Each train that has changes is a signed GitHub Release. More than 16 days without a release raises a warning. |
| EXC-951 | Run the monthly criticality and Scorecard measurement | DevOps | Automated (EXC-145) | Each month a new result file appears in `docs/metrics/`. |
| EXC-952 | Issue triage and first response | PM | 10% capacity deduction before alpha | New issues and PRs get a first response within 2 working days. |
| EXC-953 | Quarterly report comparing targets with measurements | PM | 10% capacity deduction before alpha | The report is posted in the first week of the following quarter. First one: first week of April 2027. |
| EXC-954 | Maintenance: Go and PostgreSQL upgrades, dependency updates, security fixes, broken CI | DevOps | 10% capacity deduction after beta (assumption, pending decision Q13) | The Go and PostgreSQL versions in CI are still supported; vulnerabilities get a response within 14 days. |

## M1a Alpha

M1a is the first release that pages a person: ingest, alert groups, single-layer schedules with overrides, escalation, Telegram and email. It has no Slack, no importer and no web UI.

Version: v0.2.0, pre-release. 65 tasks, 136.5 person-days. Scope, exit criteria and target dates: [roadmap](../ROADMAP.md#exit-criteria).

| Epic | IDs | Tasks | Person-days |
| --- | --- | ---: | ---: |
| E1a.1 Ingest and alert groups | 150–174 | 11 | 26.5 |
| E1a.2 Directory and on-call schedules | 175–189 | 6 | 14.5 |
| E1a.3 Escalation and notification outbox | 190–209 | 8 | 19.5 |
| E1a.4 Two-way Telegram and email | 210–224 | 9 | 15 |
| E1a.5 Authentication, tokens, secrets | 225–239 | 5 | 10 |
| E1a.6 YAML configuration and `apply` | 240–249 | 3 | 5.5 |
| E1a.7 Packaging and installation | 250–264 | 8 | 13.5 |
| E1a.8 Basic observability, end-to-end tests, alpha hardening | 265–279 | 7 | 14.5 |
| E1a.9 Community and alpha program | 280–299 | 8 | 17.5 |
| **Total** | | **65** | **136.5** |

### E1a.1 Ingest and alert groups

IDs EXC-150 to EXC-174. 11 tasks, 26.5 person-days.

| ID | Task | Role | Est. | Priority | Depends on | Done when | Newcomer |
| --- | --- | --- | ---: | --- | --- | --- | --- |
| EXC-150 | Shared row-claim library | SA | 3 | P0 | M0: E0.8, M0: E0.9 | A `FOR UPDATE SKIP LOCKED` loop with NOTIFY hints, a 1-second fallback poll and graceful shutdown. Tests: two processes never handle the same row; it runs in poll-only mode (PgBouncer transaction mode). |  |
| EXC-151 | Alert ingest endpoints: generic, Alertmanager, Grafana | Dev | 4 | P0 | M0: E0.9 | Real Alertmanager and Grafana payloads are accepted and written to `alert_event`. A wrong token returns 401. A broken payload does not return 5xx and is not lost. The endpoints are in the OpenAPI spec. |  |
| EXC-152 | Micro-batch inbox, 202 only after commit | SA | 3 | P0 | EXC-150, EXC-151 | `alert_event` rows are written in small batches. 202 is never returned before the commit. After a `kill -9` right after a 202, the event is still there. Ingest p99 is measured on a development machine and recorded. |  |
| EXC-153 | Integration tokens | Sec | 2 | P0 | EXC-151 | 256-bit tokens with a prefix, stored as SHA-256, accepted in a header and in the URL, rotated with an overlap period, masked in logs. Tests: logs and the database hold no raw token; the old token stops working after the overlap period. |  |
| EXC-154 | 1 MiB body limit, JSON depth limit, read timeouts | Sec | 1 | P0 | EXC-151 | A body over the limit returns 413 and is not written to the database. The limit is configurable. JSON nested too deep is rejected. Header and body read timeouts have tests. |  |
| EXC-155 | CEL mapping: compile on save, expression test API | Dev | 3 | P0 | EXC-151 | An invalid expression is rejected on save with the error position. The test API returns the result of an expression on a sample payload. A payload that cannot be mapped is still stored and visible. |  |
| EXC-156 | CEL sandbox: limits on cost, size, depth and output | Sec | 1.5 | P0 | EXC-155 | No function performs I/O. A set of hostile expressions (deep nesting, heavy regular expressions, huge strings) is rejected or interrupted within the time budget. The time threshold is measured before it goes into the documentation (50 ms is a proposal, not yet measured). The measurement uses a payload at the default 1 MiB limit. |  |
| EXC-157 | Preset framework and the first three presets with golden tests | Dev | 2 | P0 | EXC-155 | Presets for generic, Alertmanager and Grafana. Adding a preset takes one CEL file and one golden test, with no change to Go code. |  |
| EXC-158 | Alert groups and dedup | Dev | 4 | P0 | EXC-152 | A partial unique index on (`organization_id`, `integration_id`, `fingerprint`) for groups that are not resolved. `INSERT … ON CONFLICT` increments the counter. The inbox is processed in arrival order within each integration. The model has a suppressed flag. A group reopens within 5 minutes. Test: firing and resolved events that arrive out of order still give the right state. |  |
| EXC-159 | Daily partitions for `alert_event` | SRE | 2 | P0 | EXC-152 | Partitions are created 7 days ahead and removed by dropping them at the retention limit. Repeated alerts with the same content store only a hash. A test that advances time by 100 days shows old partitions dropped and no future partition missing. A metric reports a missing partition for tomorrow. |  |
| EXC-160 | Alert group event log (N18) | SA | 1 | P0 | EXC-158 | An append-only table records every state transition of a group, with the person and the time. The MTTA of a group can be computed with one query. |  |

### E1a.2 Directory and on-call schedules

IDs EXC-175 to EXC-189. 6 tasks, 14.5 person-days.

| ID | Task | Role | Est. | Priority | Depends on | Done when | Newcomer |
| --- | --- | --- | ---: | --- | --- | --- | --- |
| EXC-175 | Specification of single-layer schedules and overrides | BA | 1 | P0 | M0: E0.5, M0: E0.10 | One layer, daily or weekly rotation, handover time in local time, IANA time zones, overrides. Every branch has a test case that points to EXC-179. |  |
| EXC-176 | Organization, users, teams, services: tables and CRUD API | Dev | 4 | P0 | M0: E0.9 | A complete team with a service can be created through the API. Team roles, time zones and `contact_method` exist. Every table has `organization_id` in its unique keys and composite foreign keys. |  |
| EXC-177 | Core on-call schedule calculator (single layer) | Dev | 4 | P0 | EXC-175 | A pure function `Shifts(schedule, from, to)`. The recurrence is hand-written (DAILY, WEEKLY, INTERVAL, BYDAY). A nonexistent time moves to the next valid instant; a repeated time takes the first occurrence. `time/tzdata` is embedded. No shift overlaps or leaves a gap against the rules. |  |
| EXC-178 | Overrides and the "who is on call" API | Dev | 2.5 | P0 | EXC-176, EXC-177 | An override takes effect immediately. The API returns the right person for any instant in the next 90 days. A warning is raised when someone with a shift in the next 24 hours has no verified paging channel (email does not count). |  |
| EXC-179 | Hand-written table of 40 DST and time zone cases | QA | 2 | P0 | EXC-177 | At least 40 cases with hand-written expected results, checked twice independently: by the author and by a person from a design partner team or the second owner "(to be added)". If no second person exists, the minute-by-minute oracle from M0 (EXC-128) is the second check, and the record says so. Coverage: US, EU and southern hemisphere clock changes, 30- and 45-minute offsets, Asia/Ho_Chi_Minh, nonexistent and repeated times, 23- and 25-hour days, leap years. The "who is on call" API is right on all 40 cases. |  |
| EXC-180 | Append-only `oncall_shift_log` | Dev | 1 | P0 | EXC-178 | Shifts that have taken place are recorded. Changing the schedule rules does not change history. The application's database role cannot UPDATE or DELETE rows in the table. |  |

### E1a.3 Escalation and notification outbox

IDs EXC-190 to EXC-209. 8 tasks, 19.5 person-days.

| ID | Task | Role | Est. | Priority | Depends on | Done when | Newcomer |
| --- | --- | --- | ---: | --- | --- | --- | --- |
| EXC-190 | Timer table and 1-second scan loop | SA | 2 | P0 | EXC-150 | `alert_group_timer` with `due_at` and `executed_at`. Periodic work uses `pg_try_advisory_xact_lock` per tick. Correctness does not depend on a leader. Test: one replica dies mid-tick and the other replica handles the timer in the next cycle. |  |
| EXC-191 | Escalation state machine | Dev | 3 | P0 | EXC-158, EXC-177, EXC-190 | A pure core plus a store. Steps point to a schedule, a person, a team or a channel. Waits of 1–60 minutes. At most 5 repeats. An ack cancels pending steps. Simulated-time tests: the right person at the right minute at every step and in every repeat; an ack at any moment stops correctly; a step that points to a person with no usable paging channel moves to the next step at once and notifies the team's shared channel. |  |
| EXC-192 | Snooze, automatic un-ack, last step | Dev | 3 | P0 | EXC-191 | A snooze returns to firing. An ack is removed automatically after its time limit. When the repeats run out, the team's shared channel is notified. Every edge of the state transition table has a test; no edge sends a duplicate. |  |
| EXC-193 | Default route per integration | Dev | 1 | P0 | EXC-158, EXC-191 | Each integration points to one escalation policy. Every alert has a route. No alert is dropped silently. |  |
| EXC-194 | Notifier framework and shared contract test suite | Dev | 3 | P0 | M0: E0.9, M0: E0.10 | The `notify.Channel` interface, retry with backoff, per-channel rate limits, and a fake channel that records sends. The fake channel passes the whole contract test suite. A one-page guide for authors of new channels exists. |  |
| EXC-195 | `notification` outbox with a 7-part key | SA | 2.5 | P0 | EXC-191, EXC-194 | Key: (alert group, escalation run, repeat number, step, person, channel, position in the personal rule). States: `pending → sending → sent/failed`. A `sending` row has a hold time limit; when it expires another replica claims the row. The group is checked to be still firing right before the send. Tests: an ack before the send means no send; a crash midway creates no duplicate row; the second repeat still pages; an abandoned `sending` row is sent again after the hold expires. |  |
| EXC-196 | Separate connection pools and `statement_timeout` per role | SRE | 2 | P0 | M0: E0.9 | Separate pools for ingest, engine, notifier and api. A connection budget table by number of replicas (24 per replica is a proposal, to be tuned by benchmark). Test: a 60-second query on the api pool does not slow ingest. |  |
| EXC-197 | Alpha two-replica test suite | Dev | 3 | P0 | EXC-192, EXC-193, EXC-195 | 1,000 events with the same fingerprint sent in parallel through two replicas create 1 group, 1 page and a counter of 1,000. Killing one replica during an escalation still runs the next step on time. Killing the notifier during a send still delivers the page within 90 seconds. Runs in CI. |  |

### E1a.4 Two-way Telegram and email

IDs EXC-210 to EXC-224. 9 tasks, 15 person-days.

| ID | Task | Role | Est. | Priority | Depends on | Done when | Newcomer |
| --- | --- | --- | ---: | --- | --- | --- | --- |
| EXC-210 | Telegram chat model spike and ADR-0018 | SA | 2 | P0 | M0: E0.8 | A test bot handles the ack button with two processes and no duplicates, using a lease. The send rate limit is measured and recorded (currently unverified). The ADR is merged. |  |
| EXC-211 | Specification of Telegram and email messages | BA | 1.5 | P0 | M0: E0.4 | Message content, buttons, state after a button press, error messages, and the case of an unlinked user pressing a button. Message templates are approved by 2 design partner teams. |  |
| EXC-212 | Telegram send adapter | Dev | 2 | P0 | EXC-194, EXC-210 | Uses `net/http` instead of the planned `go-telegram/bot` (ADR-0018). One send queue per chat. Honors `retry_after`. Passes the contract tests of EXC-194 against the fake Telegram. |  |
| EXC-213 | Long polling with a database lease; optional webhook | Dev | 1.5 | P0 | EXC-210 | Two replicas run together with no `getUpdates` error and never process the same update twice. Webhook mode requires `secret_token`; without it the process refuses to start. |  |
| EXC-214 | Verified Telegram account linking (N9) | Sec | 1.5 | P0 | EXC-176, EXC-213 | Linking uses a one-time code or a deep link and records `chat_identity`. The code expires and works once. Unlinking takes effect immediately. |  |
| EXC-215 | Ack, resolve and snooze buttons on Telegram | Dev | 2 | P0 | EXC-192, EXC-212, EXC-214 | `callback_data` holds only a 16-byte opaque token. Every callback checks that `from.id` is linked and has permission. An ack by a linked user cancels pending steps within 5 seconds and records the right person. An unlinked user is refused and the state does not change. The message is updated after the action. |  |
| EXC-216 | Build and escape content for Telegram and email (N17) | Sec | 1.5 | P0 | EXC-212 | Content is built by a per-channel function. Users do not write raw markup. Length is truncated. A set of 30 hostile payloads produces no mention, fake link or HTML tag. |  |
| EXC-217 | Email notifier over SMTP | Dev | 2 | P0 | EXC-194 | Mail reaches a test mailbox. It passes the shared contract tests against a fake SMTP server. Temporary and permanent errors are classified. | Yes |
| EXC-218 | Test page command and per-send log (N11) | Dev | 1 | P0 | EXC-195 | A CLI command sends a test page to one person through a configured channel without creating a real alert group. The log records each send, the channel, the result and the error. |  |

### E1a.5 Authentication, tokens, secrets

IDs EXC-225 to EXC-239. 5 tasks, 10 person-days.

| ID | Task | Role | Est. | Priority | Depends on | Done when | Newcomer |
| --- | --- | --- | ---: | --- | --- | --- | --- |
| EXC-225 | Initial admin, argon2id passwords, login sessions | Dev | 3 | P0 | EXC-176 | The admin is created by CLI or by a one-time code. There is no default password. Cookies are HttpOnly, Secure and SameSite. CSRF protection is in place. Login attempts are rate limited. |  |
| EXC-226 | API tokens: hashing and revocation (N8, alpha part) | Dev | 1.5 | P0 | EXC-225 | Tokens have a prefix per type, are stored hashed and can be revoked. An integration token can only send alerts and cannot call the configuration API. Scopes and expiry are done in EXC-376 (M1b). |  |
| EXC-227 | Secret encryption module (N16) | Sec | 2.5 | P0 | M0: E0.8 | AES-256-GCM, with the master key outside the database, a key ID and a key rotation command. Without the key the process does not start. The API never returns a secret. Key rotation on test data succeeds. |  |
| EXC-228 | Deny-by-default authorization framework, 2 roles | Sec | 2 | P0 | EXC-225 | The middleware denies by default. A policy function is called in every handler. A new endpoint without a permission declaration turns CI red. The `contact_method` field (phone number) is returned only to the account owner and to admins. |  |
| EXC-229 | Authentication test over the whole API and secret leak test | Sec | 1 | P0 | EXC-226, EXC-227, EXC-228 | A test walks the whole OpenAPI spec: no administrative endpoint returns 2xx without authentication. A database dump taken after the test suite contains no raw token or secret. |  |

### E1a.6 YAML configuration and `apply`

IDs EXC-240 to EXC-249. 3 tasks, 5.5 person-days.

| ID | Task | Role | Est. | Priority | Depends on | Done when | Newcomer |
| --- | --- | --- | ---: | --- | --- | --- | --- |
| EXC-240 | Specification of the YAML configuration file and the `apply` command | BA | 1.5 | P0 | M0: E0.4 | Configuration blocks, validation rules and error messages. A design partner team can write its own configuration from the examples. |  |
| EXC-241 | `apply` command from YAML (N24) | Dev | 3 | P0 | EXC-178, EXC-193, EXC-226, EXC-240 | Applies the file through the API. Running the same file again changes nothing. A preview mode shows the changes. An invalid file is rejected with the failing line and nothing is applied partially. A warning is raised when the configuration puts on call a person with no verified paging channel. |  |
| EXC-242 | Example configuration for a 5-person team, with a golden test | Dev | 1 | P0 | EXC-241 | The `examples/` directory has a working configuration: 1 team, 1 schedule, 1 policy, Alertmanager. CI applies every example. | Yes |

### E1a.7 Packaging and installation

IDs EXC-250 to EXC-264. 8 tasks, 13.5 person-days.

| ID | Task | Role | Est. | Priority | Depends on | Done when | Newcomer |
| --- | --- | --- | ---: | --- | --- | --- | --- |
| EXC-250 | Distroless, non-root Dockerfile | DevOps | 1 | P0 | M0: E0.7 | The image is pinned by digest, runs with a non-zero UID, has no shell, and uses a subcommand of the binary as its healthcheck. |  |
| EXC-251 | Signed multi-architecture image on `ghcr.io/<org>/<repo>` | DevOps | 1.5 | P0 | EXC-250 | buildx for amd64 and arm64. `docker pull` works on both. The image is signed with keyless cosign and has an attestation. The tag convention is written down. |  |
| EXC-252 | Complete `migrate` command: migration lock, schema version check | DevOps | 3 | P0 | M0: E0.9 | goose together with `rivermigrate`. An advisory lock. A short `lock_timeout`. Auto-run is enabled only for the single-process setup. When two processes start at once, the migration runs exactly once. A binary that finds a schema too new or too old stops with a clear message. |  |
| EXC-253 | Expand/contract migration policy and DDL lint | DevOps | 1.5 | P0 | EXC-252 | A rules document. CI blocks a PR that has a `DROP COLUMN` in the same release or an index without `CONCURRENTLY` (the lint tool is not yet evaluated; an evaluation step is included). |  |
| EXC-254 | Compose file and an `init` command that generates `.env` | DevOps | 2 | P0 | EXC-227, EXC-251, EXC-252 | Two commands: `init`, then `up`. `init` generates the encryption key and random passwords. Healthchecks and memory limits are set. |  |
| EXC-255 | Container and Compose hardening | Sec | 1 | P0 | EXC-254 | Read-only file system. Postgres publishes no external port. A fresh Compose installation has no fixed credentials. The image scan reports no high-severity finding. |  |
| EXC-256 | Installation documentation | DevOps | 2 | P0 | EXC-254 | Binary plus systemd, Compose, configuration, signature verification, and a Renovate example with version-pinned images. A person who does not know the project follows it and receives a test alert. | Yes |
| EXC-257 | 15-minute quickstart and its measurement | BA | 1.5 | P0 | EXC-218, EXC-256 | On a clean machine, `init` then `up` reaches a test page within 15 minutes, measured on 3 first-time users (people from design partner teams or from outside the team; if there are fewer, record the actual number). The measurement is recorded in the repository. |  |

### E1a.8 Basic observability, end-to-end tests, alpha hardening

IDs EXC-265 to EXC-279. 7 tasks, 14.5 person-days.

| ID | Task | Role | Est. | Priority | Depends on | Done when | Newcomer |
| --- | --- | --- | ---: | --- | --- | --- | --- |
| EXC-265 | User stories and acceptance criteria for the alert-to-page flow | BA | 1.5 | P0 | M0: E0.4 | US-01 to US-04 are written as test scenarios. A test author can turn them into tests without asking further questions. |  |
| EXC-266 | Escalation decision table | BA | 1.5 | P0 | EXC-265 | Every combination: ack, no ack, a step with nobody, a person with no usable paging channel, steps exhausted, repeat, resolve from the source, automatic un-ack. No cell reads "undefined". Each row points to a test of EXC-191 or EXC-192. |  |
| EXC-267 | Hot path metrics on `/metrics` | SRE | 4 | P0 | EXC-152, EXC-191, EXC-195, EXC-196 | Every metric in the M0 observability conventions appears on `/metrics`. A test checks names and labels. `/metrics` is served only on the internal listener. |  |
| EXC-268 | End-to-end smoke test on Compose | QA | 3 | P0 | EXC-215, EXC-254 | A real Alertmanager sends an alert and the message reaches the fake Telegram in under 10 seconds; ack, escalation and resolve are covered. It runs in under 5 minutes on every PR that touches the hot path. CI turns red above 10 seconds. |  |
| EXC-269 | Hardening and alpha release candidate | Dev | 2 | P0 | EXC-197, EXC-229, EXC-241, EXC-257, EXC-268 | No P0 bug is open. One v0.1.x release train is labeled alpha release candidate and flagged pre-release. The release notes have an "Upgrading" section, a "back up before upgrading" section and the label "do not use as the only paging tool". |  |
| EXC-270 | Fix trial findings and release v0.2.0 | Dev | 1 | P0 | EXC-269, EXC-271, EXC-283, EXC-285 | The alpha go/no-go record is written as defined in EXC-283. GitHub Release v0.2.0 is flagged pre-release, ships no earlier than 14 days after the release candidate, and has the binary, image, signature, SBOM and provenance. |  |
| EXC-271 | Minimal upgrade test from the alpha release candidate | DevOps | 1.5 | P0 | EXC-252, EXC-269 | Install the previous release, load sample data, run `migrate`, and check the counts of alert groups, schedules and users. Runs on every PR that contains a migration, starting from the alpha release candidate. |  |

### E1a.9 Community and alpha program

IDs EXC-280 to EXC-299. 8 tasks, 17.5 person-days.

| ID | Task | Role | Est. | Priority | Depends on | Done when | Newcomer |
| --- | --- | --- | ---: | --- | --- | --- | --- |
| EXC-280 | Community operating cadence | PM | 1 | P1 | M0: E0.2 | `docs/community/cadence.md`, a monthly update template, and saved replies for issue triage. The first monthly update is posted. |  |
| EXC-281 | Guides for writing a preset and a notifier | PM | 2 | P0 | EXC-157, EXC-194 | Two step-by-step guides with working examples. A tester finishes a preset within 1 hour by following the guide. |  |
| EXC-282 | 15 `good first issue` issues | PM | 2 | P0 | EXC-281 | 15 open issues with context, the files to change and done criteria (presets, translations, notifiers, example configurations). An outside person completes one of them without asking further questions. |  |
| EXC-283 | Go/no-go criteria for alpha, beta and M1c | PM | 1 | P0 | M0: E0.10 | A criteria file in the repository copies the exit criteria of the roadmap exactly, split into technical criteria and adoption criteria with their fallback rules. It says who signs. The alpha decision is recorded using the template. |  |
| EXC-284 | English design summary | PM | 3 | P1 | M0: E0.3 | `docs/design/overview.md`, about 2,500 words: scope, architecture after the design corrections, requirements A–F and N, hot path principles. A person who does not read Vietnamese understands the M1 scope. | Yes |
| EXC-285 | Alpha trial program with design partner teams | BA | 5.5 | P0 | EXC-257, EXC-269 | Adoption criterion: at least 3 teams run the alpha release candidate for 2 weeks in parallel with their old tool. A public report gives the number of pages sent, missed and duplicated. Feedback becomes labeled issues. Fallback rule: if 3 teams are not reached 2 release trains after the release candidate, release v0.2.0 and state the actual number of teams in the release notes. |  |
| EXC-286 | Alpha announcement | PM | 2 | P0 | EXC-270 | A post in Vietnamese and English and a 3-minute recorded demo, published on release day. It states that alpha has Telegram and email only. Every question in the first week gets an answer within 2 working days. |  |
| EXC-287 | Per-release production-ready checklist | SRE | 1 | P0 | EXC-283 | The "production-ready criteria per release" table becomes a checklist in the repository, attached to the release template. It has rows for dead-man, break-glass, backup and SLIs 1–5. EXC-418 runs this checklist. |  |

## M1b Beta

M1b adds full routing, multi-layer schedules, silences, Slack, ntfy, the importers, self-monitoring and the beta quality gates.

Version: v0.3.0, pre-release. 78 tasks, 168.5 person-days. Scope, exit criteria and target dates: [roadmap](../ROADMAP.md#exit-criteria).

| Epic | IDs | Tasks | Person-days |
| --- | --- | ---: | ---: |
| E1b.1 Routing, full schedules, silences | 300–314 | 7 | 15 |
| E1b.2 Slack and ChatOps parity | 315–329 | 7 | 15 |
| E1b.3 ntfy and safe outbound HTTP | 330–339 | 4 | 7.5 |
| E1b.4 Importers | 340–354 | 6 | 17 |
| E1b.5 Self-monitoring and controlled degradation | 355–374 | 8 | 20 |
| E1b.6 Audit and organization isolation | 375–379 | 3 | 5 |
| E1b.7 Beta quality gates | 380–409 | 18 | 39.5 |
| E1b.8 Upgrades, reference HA, runbooks | 410–429 | 9 | 21 |
| E1b.9 SLOs, capacity, benchmark specification | 430–434 | 4 | 8 |
| E1b.10 Beta security gate | 435–439 | 2 | 3 |
| E1b.11 Migration, UAT, second maintainer | 440–449 | 10 | 17.5 |
| **Total** | | **78** | **168.5** |

### E1b.1 Routing, full schedules, silences

IDs EXC-300 to EXC-314. 7 tasks, 15 person-days.

| ID | Task | Role | Est. | Priority | Depends on | Done when | Newcomer |
| --- | --- | --- | ---: | --- | --- | --- | --- |
| EXC-300 | Specification of silences and maintenance windows | BA | 1 | P0 | EXC-265 | Acceptance criteria for A4, including the test case of a silence that expires while the group is still firing. |  |
| EXC-301 | Full routing with CEL | Dev | 3 | P0 | EXC-155, EXC-193 | Conditions on labels and severity. The first matching rule wins. Working hours follow the team's time zone. Low-severity alerts are held until the start of working hours. An alert that matches no rule still reaches the default route. |  |
| EXC-302 | "Who does this alert page" preview API | Dev | 1 | P0 | EXC-301 | The API returns the right policy and on-call person for 20 sample cases. |  |
| EXC-303 | Multi-layer schedules and time-of-day restrictions | Dev | 3 | P0 | EXC-178 | An upper layer overrides a lower one. Layers can be restricted to time windows. The "who is on call" API is right on a multi-layer sample set. The 40 DST cases of EXC-179 stay green. |  |
| EXC-304 | Schedule gap warning 24 hours ahead | Dev | 1 | P0 | EXC-303 | A gap in a schedule sends a warning to the team lead exactly once. A step that points into a gap is skipped and the skip is recorded. |  |
| EXC-305 | Silences and maintenance windows (A4) | Dev | 4 | P0 | EXC-158, EXC-190, EXC-300 | A group is always created. Suppression is evaluated when the notification is created. A suppressed group stays visible. Expiry is triggered by a timer. Simulated-time test: when a silence expires and the group is still firing, the page goes out within 60 seconds. |  |
| EXC-306 | Alert grouping by label and window (A3) | Dev | 2 | P0 | EXC-158, EXC-301 | Grouping labels and the window are configured per integration. N alerts with different fingerprints in the same group create one page. Simulated-time tests cover the window boundary. |  |

### E1b.2 Slack and ChatOps parity

IDs EXC-315 to EXC-329. 7 tasks, 15 person-days.

| ID | Task | Role | Est. | Priority | Depends on | Done when | Newcomer |
| --- | --- | --- | ---: | --- | --- | --- | --- |
| EXC-315 | ChatOps action matrix per release and Slack message specification | BA | 1.5 | P0 | EXC-211 | A table of actions per release on Slack and Telegram, with platform limits. It replaces the current wording of N3 and is used as a release checklist. |  |
| EXC-316 | Slack adapter: sending, Socket Mode, HTTP mode with signature check | Dev | 3 | P0 | EXC-194, EXC-315 | Uses slack-go. Socket Mode is the default and works without a public URL. A request with a wrong signature or older than 5 minutes is rejected. 429 responses are handled according to `Retry-After`. |  |
| EXC-317 | Slack account linking and ack, resolve, snooze buttons | Dev | 3.5 | P0 | EXC-215, EXC-316 | An unlinked user who presses ack gets a refusal and the state does not change. An ack records the right person. The message is updated after the action. |  |
| EXC-318 | Content escaping for Slack (N17) | Sec | 0.5 | P0 | EXC-216, EXC-316 | `@channel` and `@here` are neutralized. The 30 hostile payloads of EXC-216 are green on Slack. |  |
| EXC-319 | Fake Slack and Slack contract tests | QA | 2.5 | P0 | EXC-316, EXC-317 | The fake Slack records requests and can inject 429, 5xx and timeouts. Every B6 action on Slack has a test. |  |
| EXC-320 | Telegram contract tests | QA | 2 | P0 | EXC-215 | Inline keyboards, callback queries, the webhook `secret_token`, rate limits, account linking: every B6 action on Telegram has a test against the fake Telegram. |  |
| EXC-321 | Slack–Telegram ChatOps parity suite | QA | 2 | P0 | EXC-315, EXC-319, EXC-320 | One list of cases (ack, resolve, snooze, override) is green on both adapters. Adding an action on one side without the other turns CI red. |  |

### E1b.3 ntfy and safe outbound HTTP

IDs EXC-330 to EXC-339. 4 tasks, 7.5 person-days.

| ID | Task | Role | Est. | Priority | Depends on | Done when | Newcomer |
| --- | --- | --- | ---: | --- | --- | --- | --- |
| EXC-330 | Single outbound HTTP client with SSRF protection (N14) | Sec | 3 | P0 | M0: E0.8 | The IP address is checked at connect time. Loopback, link-local and metadata addresses are blocked. Private ranges are blocked by default and opened through the configuration file. Redirects are not followed. Tests: DNS rebinding and a redirect into a private range are blocked. Lint forbids `http.DefaultClient` outside this package. |  |
| EXC-331 | ntfy notifier | Dev | 2.5 | P0 | EXC-194, EXC-330 | A high-priority push reaches a phone through a self-hosted ntfy server. The ack button uses a signed URL: bound to one person and one alert group, with an expiry, single use, ack only (no resolve), and a confirmation step by POST (a GET changes no state). It passes the shared contract tests. |  |
| EXC-332 | Revocable secret URLs; `/metrics` and pprof on the internal listener | Sec | 1.5 | P1 | EXC-153 | Revoking a URL that carries a token takes effect immediately. `/metrics` and pprof cannot be reached from the public listener. |  |
| EXC-333 | Network test: no telemetry, no outbound request before configuration (N22) | Sec | 0.5 | P0 | EXC-330 | A default installation runs for 10 minutes in a network that blocks outbound traffic: no outbound connection is attempted. The test runs in CI. |  |

### E1b.4 Importers

IDs EXC-340 to EXC-354. 6 tasks, 17 person-days.

| ID | Task | Role | Est. | Priority | Depends on | Done when | Newcomer |
| --- | --- | --- | ---: | --- | --- | --- | --- |
| EXC-340 | Grafana OnCall model and importer specification | BA | 3 | P0 | M0: E0.5 | An entity mapping table, what cannot be mapped, and a template for the post-import report. Checked against the real configuration of 1 design partner team. |  |
| EXC-341 | Specification of the importer from the neutral JSON of the Opsgenie export tool | BA | 1 | P1 | M0: E0.11 | A mapping of every field of the neutral JSON to configuration. A list of what cannot be imported. |  |
| EXC-342 | Importer framework | Dev | 2 | P0 | EXC-241 | An `import` command. A dry-run mode. A report of each skipped object with the reason. A table of old URLs to new URLs. Importing twice gives the same result. |  |
| EXC-343 | Importer from Opsgenie JSON | Dev | 3 | P1 | EXC-301, EXC-303, EXC-341, EXC-342 | Imports users, teams, schedules, escalations and integrations from the exported file. It does not call the Opsgenie API. Every M0 fixture imports without error. |  |
| EXC-344 | Grafana OnCall importer | Dev | 4 | P0 | EXC-301, EXC-303, EXC-340, EXC-342 | Imports a sample OnCall OSS installation running on Compose, and every OnCall fixture from M0. | Yes: one object mapper at a time, once EXC-342 is stable |
| EXC-345 | Importer tests on fixtures | QA | 4 | P0 | EXC-344 | For every Grafana OnCall fixture, and for the Opsgenie fixtures if EXC-343 has shipped: the 30-day schedule matches the source data 100%; what could not be imported is listed, not skipped silently; a broken fixture gives a clear error. |  |

### E1b.5 Self-monitoring and controlled degradation

IDs EXC-355 to EXC-374. 8 tasks, 20 person-days.

| ID | Task | Role | Est. | Priority | Depends on | Done when | Newcomer |
| --- | --- | --- | ---: | --- | --- | --- | --- |
| EXC-355 | Full hot path canary and dead-man (N10) | SRE | 3 | P0 | EXC-195, EXC-330 | A synthetic alert every 30 seconds travels the whole hot path, and the last step calls an external check URL. It causes no real page. A missing dead-man configuration raises a warning in four places: a warning-level log at startup and periodically, a metric, the output of the configuration check CLI command, and a periodic reminder in the team's shared channel. When the engine or the notifier stops, the outbound ping stops within 90 seconds. |  |
| EXC-356 | Behavior when Postgres is down, and the break-glass channel (N13) | SRE | 3 | P0 | M0: E0.8, EXC-151 | Ingest returns 503 with `Retry-After: 5`. The break-glass channel is configured statically and needs no database. With Postgres off, the warning message arrives within 90 seconds; another message follows when the database is back. |  |
| EXC-357 | Full ingest limits (N15) | SRE | 3.5 | P0 | EXC-154 | A token bucket per IP before authentication and per integration after it. A trusted proxy list. 429 with `Retry-After`. A metric for rejected requests. A daily byte quota per integration (configurable); above it, 429 and a metric. When one token sends 10 times its limit, other tokens keep their ingest p99. When one token sends at the rate limit for 10 minutes, the size of `alert_event` stays within the quota. |  |
| EXC-358 | Outbox: priority and oldest-row age metric | SRE | 1.5 | P0 | EXC-195 | High-priority notifications are picked before low-priority ones. A metric reports the age of the oldest row. A backlog of 100,000 events waiting for normalization does not delay notifications by more than 10 seconds. |  |
| EXC-359 | Notifier resilience | SRE | 3 | P0 | EXC-194, EXC-195 | A 5-second timeout, 3 attempts within 30 seconds, failover to the next channel, a circuit breaker per provider, and classification of temporary and permanent errors. When the fake channel returns 500 or 429 or hangs, the next channel receives the notification within 60 seconds, with no duplicate send. |  |
| EXC-360 | Storm protection after an outage and the `--after-restore` flag | SRE | 3 | P0 | EXC-191, EXC-356 | Postgres stops for 10 minutes and comes back: each group still firing produces exactly one notification per person. Restoring a 2-hour-old backup with `--after-restore`: pending work older than 15 minutes is quarantined and not sent. |  |
| EXC-361 | Hardening of the Telegram lease and the tick lock | SRE | 1 | P0 | EXC-190, EXC-213 | When the network of the replica holding the lease is cut, another replica takes over with no duplicate send. A metric shows who holds the lease. TCP keepalive is set on database connections. |  |
| EXC-362 | Prometheus alert rules with `promtool` tests | SRE | 2 | P0 | EXC-267 | A rule file in the repository covers a failed canary, outbox backlog and a Postgres disk close to full. Each rule has a test and a runbook link. CI runs `promtool test rules`. | Yes |

### E1b.6 Audit and organization isolation

IDs EXC-375 to EXC-379. 3 tasks, 5 person-days.

| ID | Task | Role | Est. | Priority | Depends on | Done when | Newcomer |
| --- | --- | --- | ---: | --- | --- | --- | --- |
| EXC-375 | Audit writes (N25) | Sec | 2.5 | P0 | EXC-228 | An append-only table. Events for configuration, login, tokens and secrets. JSON is printed to stdout. No secret is written. Every write through the API produces exactly one record. The application's database role cannot UPDATE or DELETE rows in the table. |  |
| EXC-376 | API tokens with full scopes | Sec | 1.5 | P0 | EXC-226, EXC-228 | Personal tokens and service tokens: scope, expiry, last used, revocation. A read-only token cannot write. An expired token is rejected. |  |
| EXC-377 | Two-organization isolation test | QA | 1 | P0 | EXC-228 | Data for two organizations. A scan of 100% of endpoints: organization A cannot read or change resources of B. A new sqlc query without an `organization_id` filter turns CI red. |  |

### E1b.7 Beta quality gates

IDs EXC-380 to EXC-409. 18 tasks, 39.5 person-days.

| ID | Task | Role | Est. | Priority | Depends on | Done when | Newcomer |
| --- | --- | --- | ---: | --- | --- | --- | --- |
| EXC-380 | Full test strategy and definition of the 13 gates | QA | 1 | P0 | EXC-283 | `docs/testing.md` lists the 13 gates, which gates apply to beta (1–6) and to M1c (all 13), and the flaky test policy. |  |
| EXC-381 | Property tests for the schedule calculator: 5 invariants | QA | 4 | P0 | EXC-303 | 5 invariants, each green on at least 10,000 randomly generated cases. Counterexamples are saved as regression cases. |  |
| EXC-382 | Cross-check of the schedule calculator against the oracle | QA | 2 | P1 | EXC-381 | 1,000 random schedules over 90 days at 1-minute resolution, with 0 differences. Runs nightly with a new seed. |  |
| EXC-383 | Tests for overrides and schedule gaps | QA | 2 | P0 | EXC-304, EXC-381 | Overlapping overrides, an override on a handover boundary, and a gap that causes a step to be skipped. The invariant "an override always wins over lower layers" is green on 10,000 cases. |  |
| EXC-384 | Escalation state machine tests: scenarios and properties | QA | 3 | P0 | EXC-192, EXC-266 | At least 60 scenarios. The properties "never page after an ack" and "never stuck in a state with no next timer" are green. Out-of-order and repeated events have tests. The whole suite runs in under 5 seconds. |  |
| EXC-385 | Escalation integration tests with a database and an injected clock | QA | 2 | P0 | EXC-384 | A policy of 3 steps of 5 minutes each completes in under 10 seconds of real time on a real Postgres. Timers survive a restart between two steps. |  |
| EXC-386 | Missing integration tests for ingest and dedup | QA | 1 | P0 | EXC-158 | Every acceptance criterion of A1–A3 has a green test, including reopening within 5 minutes and 1,000 events in 60 seconds. |  |
| EXC-387 | Tests for routing, silences and maintenance | QA | 2 | P0 | EXC-302, EXC-305, EXC-306 | The criteria of A4 and B5 have green tests. The property "no alert without a route" holds on 10,000 cases. |  |
| EXC-388 | Two-replica test: 100 consecutive runs | QA | 3 | P0 | EXC-197, EXC-410 | Two processes with all roles on one Postgres and 1,000 alert groups, counted at the fake channel by the 7-part key: 100 consecutive runs with 0 duplicates and 0 losses. Runs nightly. |  |
| EXC-389 | Tests for process freeze, leases and PgBouncer transaction mode | QA | 2.5 | P0 | EXC-361, EXC-388 | SIGSTOP and then release the replica that holds a row or a lease: no duplicate notification. Another replica takes over in under 10 seconds in 20 of 20 runs. The whole suite runs again through PgBouncer transaction mode and is green. |  |
| EXC-390 | `kill -9` chaos test and history checker | QA | 4 | P0 | EXC-388 | 20 rounds of random `kill -9` on each role under a load of 50 alerts per second: 0 alerts that received a 202 are lost; duplicates do not exceed the number of in-flight requests. The actual figure is published. |  |
| EXC-391 | Nightly fault injection suite | SRE | 3 | P0 | EXC-356, EXC-359, EXC-360, EXC-390 | Automated scenarios: Postgres down, Postgres 500 ms slower, provider returning 500 or 429 or hanging, disk full. Each scenario has assertions on loss, duplicates and latency. |  |
| EXC-392 | Fuzz framework, nightly job and webhook parser fuzzing | QA | 3 | P0 | EXC-151 | Targets for generic, Alertmanager and Grafana. 1 hour per target with no crash and bounded memory. The corpus is in the repository. The nightly job opens an issue on a crash. Scorecard detects the Fuzzing check. |  |
| EXC-393 | Fuzzing of CEL and of signature verification functions | QA | 2 | P1 | EXC-156, EXC-392 | 1 hour of fuzzing with no panic. No expression runs longer than the threshold measured in EXC-156. |  |
| EXC-394 | Traceability matrix from requirements to tests | QA | 1.5 | P1 | EXC-380 | A table from requirements and acceptance criteria to test names. CI warns when a Must requirement of the current milestone has no test. | Yes |
| EXC-395 | Gate result collection script and quality note template | QA | 1 | P0 | EXC-380, EXC-396, EXC-397 | One command collects the results of gates 1–6 (gate 3 comes from EXC-396) and of the real-provider smoke test (EXC-397) into a report attached to the release. |  |
| EXC-396 | Gate 3: coverage threshold for core packages | QA | 1 | P0 | EXC-380 | Coverage of the `schedule`, `escalation`, `ingest` and `notify` packages is at least 90%. CI turns red when core package coverage drops below the main branch. |  |
| EXC-397 | Weekly smoke test with real Telegram and Slack (gate 11, beta part) | QA | 1.5 | P0 | EXC-215, EXC-317 | A weekly workflow on the main branch sends and acks a message through a test Telegram bot and a test Slack workspace. The secrets are held by the person the project owner names in Q12. A red run opens an issue. |  |

### E1b.8 Upgrades, reference HA, runbooks

IDs EXC-410 to EXC-429. 9 tasks, 21 person-days.

| ID | Task | Role | Est. | Priority | Depends on | Done when | Newcomer |
| --- | --- | --- | ---: | --- | --- | --- | --- |
| EXC-410 | Two-replica HA Compose file for tests | DevOps | 2 | P0 | EXC-254 | Two replicas and a fake channel. A CI job counts notifications: 1,000 alerts give exactly the expected number. Runs on every PR that touches the hot path. |  |
| EXC-411 | Automated upgrade test | DevOps | 3 | P0 | EXC-252, EXC-253, EXC-270, EXC-271 | Extends EXC-271: binary N-1 runs correctly on schema N; alerts sent during an upgrade are not lost; two replicas starting at the same time 50 times do not break the migration. Runs on every PR that contains a migration. |  |
| EXC-412 | Graceful shutdown and rolling restart | SRE | 1 | P0 | EXC-410 | On SIGTERM: stop accepting, drain work in progress for at most 25 seconds. A rolling restart of 2 replicas under load gives no 5xx and no duplicate send. |  |
| EXC-413 | Nightly: `edge` image and the full PostgreSQL matrix | DevOps | 1 | P1 | EXC-251 | A new `edge` image exists for every day that has commits. The PostgreSQL 16–19 matrix runs nightly. Images older than 30 days are cleaned up. |  |
| EXC-414 | Upgrade, backup and restore documentation, and a restore drill | DevOps | 3.5 | P0 | EXC-360, EXC-411 | A step-by-step procedure: `pg_dump` for profile S, base backup plus WAL archiving, backup of the encryption key, rollback. A point-in-time restore drill meets the RTO of the profile. The result is recorded in the repository. |  |
| EXC-415 | Versioned documentation site | DevOps | 1.5 | P1 | EXC-256 | The site uses HTTPS and has a version per MINOR. The tool is chosen after an evaluation. | Yes |
| EXC-416 | Reference HA deployment | SRE | 4 | P0 | EXC-196, EXC-361, EXC-410 | A template with 2 replicas plus Postgres with a synchronous standby and automatic failover (a sample Compose file for trials; documentation for a Kubernetes operator). A multi-host connection string. Failover under load: ingest is interrupted for under 2 minutes and no alert that received a 202 is lost. |  |
| EXC-417 | First batch of 8 runbooks | SRE | 4 | P0 | EXC-362, EXC-391, EXC-414 | Failed canary, Postgres down, failover, outbox backlog, channel failure, stuck lease, disk full, restore from backup. Each runbook has symptoms, check commands, steps and a way to confirm, and has been run at least once. |  |
| EXC-418 | Production-ready review for beta | SRE | 1 | P0 | EXC-287, EXC-395, EXC-417, EXC-436 | Run the checklist of EXC-287, including the row "SLIs 1–5 have measurements on the release candidate". The go/no-go record and the list of known limitations are public in the repository before the tag is created. |  |

### E1b.9 SLOs, capacity, benchmark specification

IDs EXC-430 to EXC-434. 4 tasks, 8 person-days.

| ID | Task | Role | Est. | Priority | Depends on | Done when | Newcomer |
| --- | --- | --- | ---: | --- | --- | --- | --- |
| EXC-430 | Reference SLO document: 2 profiles, 5 SLIs (N20) | SRE | 2 | P0 | M0: E0.8 | `docs/reliability/slo.md`: the Single and HA profiles; each SLI has a formula and a data source, measured from `received_at`. It states that self-hosters own their SLOs. It has the project's error budget policy: at 100% spent, feature merges into the hot path stop until a public postmortem exists. |  |
| EXC-431 | Capacity model for S, M and L | SRE | 2 | P0 | EXC-159 | A script computes row counts, storage and connection counts. The table in the repository can be regenerated. Assumptions are stated, including the daily byte quota per integration of EXC-357. No figure is a commitment before the N7 benchmark. |  |
| EXC-432 | N7 benchmark specification and latency budget | QA | 2 | P0 | EXC-430, EXC-431 | `docs/benchmark.md`: hardware, Postgres configuration, fingerprint distribution, payload size, measurement method. The 10 seconds are split across the stages. An outside person can rerun it from the document. |  |
| EXC-433 | Timestamps stored as columns and an SLI print command | SRE | 2 | P0 | EXC-195, EXC-267, EXC-430 | Columns `received_at`, `first_attempt_at`, `due_at`, `executed_at`. A CLI command prints the 30-day SLIs from the database, matching the histograms within one bucket. |  |

### E1b.10 Beta security gate

IDs EXC-435 to EXC-439. 2 tasks, 3 person-days.

| ID | Task | Role | Est. | Priority | Depends on | Done when | Newcomer |
| --- | --- | --- | ---: | --- | --- | --- | --- |
| EXC-435 | Beta security test suite | Sec | 2 | P0 | EXC-317, EXC-375, EXC-376, EXC-377 | The 2-role authorization matrix on every endpoint, IDOR, API token scope and expiry, phone numbers not returned to regular members, token leaks in logs, Slack and Telegram callback signatures. Runs in CI. |  |
| EXC-436 | Security release checklist and self-review against the threat model | Sec | 1 | P0 | EXC-435 | The checklist is signed off in the release PR. It states that this is a self-review and that the independent review is in EXC-449. No known vulnerability of high severity or above is left unhandled. |  |

### E1b.11 Migration, UAT, second maintainer

IDs EXC-440 to EXC-449. 10 tasks, 17.5 person-days.

| ID | Task | Role | Est. | Priority | Depends on | Done when | Newcomer |
| --- | --- | --- | ---: | --- | --- | --- | --- |
| EXC-440 | Migration guide and cutover checklist | BA | 3 | P0 | EXC-345 | From Grafana OnCall, and from the Opsgenie export file if EXC-343 has shipped: run in parallel, change webhook URLs, check a test page, criteria for turning the old tool off. 1 team follows it without direct support. |  |
| EXC-441 | Beta UAT with design partner teams | BA | 3 | P0 | EXC-345, EXC-355, EXC-440 | Adoption criterion: at least 2 teams run the beta release candidate for 14 days, one of them using Slack. A report gives the number of pages sent, missed and duplicated, and the migration obstacles. Fallback rule: if 2 teams are not reached after 2 release trains, release and state the actual number of teams. |  |
| EXC-442 | Recruit a second reviewer and maintainer | PM | 2 | P0 | EXC-282 | A second person has review rights in `CODEOWNERS`; the name goes in `MAINTAINERS.md` (currently "(to be added)"). Fallback rule: if no second person exists 2 release trains after the beta release candidate, beta ships with the note "no independent review yet"; in that case M1c must not carry the word "production". |  |
| EXC-443 | Release rehearsal by a second person | PM | 1 | P0 | EXC-442 | A person who is not the lead ships one release train alone by following `RELEASING.md`. The runbook is corrected for the problems found. |  |
| EXC-444 | Release v0.3.0 and announce beta | PM | 1 | P0 | EXC-418, EXC-441, EXC-443, EXC-449 | GitHub Release v0.3.0 is flagged pre-release, ships no earlier than 14 days after the release candidate, and comes with the gate report and the chaos figure. The announcement in both languages carries the label "run in parallel with your existing tool; not yet recommended as the only paging tool" and does not use the word "production". |  |
| EXC-445 | Re-estimate M2–M6 from measured velocity | PM | 1.5 | P0 | EXC-444 | `ROADMAP` has target dates and "no later than" dates for M2–M6 recomputed from the velocity measured over M0–M1b, with confidence levels. Tasks of M2–M6 above 10 person-days are split. |  |
| EXC-446 | First three adopters | PM | 1 | P1 | EXC-441 | An `ADOPTERS.md` skeleton and three rows, each sent as a PR by the adopter itself. |  |
| EXC-447 | Process for keeping the English and Vietnamese versions in sync | PM | 1.5 | P1 | EXC-284 | The source version follows the project language policy (decision Q3). CI warns when a translation is older than its source. A guide explains how to add a new language. | Yes |
| EXC-448 | Consolidate feedback into the M2 backlog | BA | 1.5 | P1 | EXC-441 | A post-installation survey, classified. The M2 MoSCoW table is updated and published. |  |
| EXC-449 | Raise the ruleset to 1 approval and independently review sensitive packages | Sec | 2 | P0 | EXC-442 | The `main` ruleset requires 1 approval and a `CODEOWNERS` review. The second person has reviewed the `auth` package, secret encryption, outbound HTTP, `escalation` and the inbound chat gateway. Findings are recorded as issues and high-severity bugs are fixed. |  |

## M1c Full paging core

M1c completes the paging core: the configuration web UI, voice and SMS, personal notification rules, basic OIDC, and the public benchmark.

Version: v0.4.0, stable 0.x. 43 tasks, 101 person-days. Scope, exit criteria and target dates: [roadmap](../ROADMAP.md#exit-criteria).

| Epic | IDs | Tasks | Person-days |
| --- | --- | ---: | ---: |
| E1c.1 Configuration web UI | 450–479 | 9 | 27.5 |
| E1c.2 Voice, SMS, personal rules | 480–499 | 9 | 18 |
| E1c.3 Shift swaps, iCal, heartbeat, PagerDuty Events | 500–514 | 5 | 12 |
| E1c.4 Basic OIDC | 515–519 | 2 | 4.5 |
| E1c.5 Public benchmark, soak, database chaos | 520–539 | 7 | 18 |
| E1c.6 Operations and dogfooding | 540–559 | 6 | 12 |
| E1c.7 Architecture review and M1 release | 560–599 | 5 | 9 |
| **Total** | | **43** | **101** |

### E1c.1 Configuration web UI

IDs EXC-450 to EXC-479. 9 tasks, 27.5 person-days.

| ID | Task | Role | Est. | Priority | Depends on | Done when | Newcomer |
| --- | --- | --- | ---: | --- | --- | --- | --- |
| EXC-450 | Specification of the minimal configuration web UI | BA | 3 | P0 | EXC-240 | The list of screens is frozen. Each screen has a flow, a low-fidelity wireframe and acceptance criteria. |  |
| EXC-451 | Web skeleton and a client generated from the spec | Dev | 4 | P0 | EXC-225, EXC-450 | Vite plus React. A TypeScript client generated from OpenAPI. Login. Layout. The binary serves the web UI at `/`. |  |
| EXC-452 | Web build pipeline embedded in the binary | DevOps | 2 | P0 | EXC-451 | CI builds the web UI and then uses `go:embed`. No JS bundle is in git. The `noweb` build tag allows a Go build without Node. CI uses `npm ci --ignore-scripts`. Dependabot for npm has a 7-day wait. |  |
| EXC-453 | Team, service and integration screens | Dev | 4 | P0 | EXC-451 | CRUD. The webhook URL is shown. Mapping expressions can be tested. An integration can be created and a test alert sent entirely from the web UI. | Yes: simple CRUD screens, once EXC-451 is stable |
| EXC-454 | On-call schedule editor | Dev | 5 | P0 | EXC-303, EXC-451 | A two-layer schedule with overrides can be built in the web UI. The 4-week preview matches the API. Times are shown in the viewer's time zone. |  |
| EXC-455 | Policy, route, personal rule and chat linking screens | Dev | 4 | P0 | EXC-301, EXC-451, EXC-486 | A complete path from alert to person can be configured in the web UI without calling the API by hand. |  |
| EXC-456 | Alert group list and detail, send log and test page in the web UI | Dev | 3 | P0 | EXC-218, EXC-451 | Filter by state and service. Silenced groups are visible. The log shows each send and its result. Ack, resolve and test pages work from the web UI (N11). |  |
| EXC-457 | i18n framework and Vietnamese UI | Dev | 2 | P1 | EXC-453 | Every UI string goes through a language file. English and Vietnamese exist. CI reports strings that lack a translation. | Yes |
| EXC-458 | Security headers for the web UI | Sec | 0.5 | P0 | EXC-451 | CSP, HSTS, `frame-ancestors`, CORS blocked. A header scan passes in CI. |  |

### E1c.2 Voice, SMS, personal rules

IDs EXC-480 to EXC-499. 9 tasks, 18 person-days.

| ID | Task | Role | Est. | Priority | Depends on | Done when | Newcomer |
| --- | --- | --- | ---: | --- | --- | --- | --- |
| EXC-480 | Specification of voice calls, SMS and the provider interface | BA | 1.5 | P0 | EXC-266 | The key-press ack flow, the spoken content, per-country limits, behavior when the provider fails. A list of the countries the design partner teams need. |  |
| EXC-481 | Specification of personal notification rules | BA | 1 | P0 | EXC-211 | Channel order and delays, two urgency levels. The criterion "reject a configuration that leaves no high-urgency channel" has a test case. |  |
| EXC-482 | SMS and voice provider interface (N5) | Dev | 2 | P0 | EXC-194, EXC-480 | An interface for sending SMS, placing voice calls and receiving responses. A fake provider. Adding a provider does not change the `escalation` package. The contract tests run against the fake. |  |
| EXC-483 | Twilio voice calls and key-press ack | Dev | 3 | P0 | EXC-330, EXC-482 | Calls go through the Twilio REST API. The inbound webhook checks the signature and rejects forgeries. A key-press ack cancels pending steps within 5 seconds on a test account. |  |
| EXC-484 | Twilio one-way SMS | Dev | 1 | P1 | EXC-482 | An SMS reaches a verified number on a test account. The message has an ack link. An ack by SMS reply is not accepted. |  |
| EXC-485 | SMS and voice safety | Sec | 2.5 | P0 | EXC-483 | Numbers are verified before use. A daily quota; above it, sending stops and the admin is warned. A list of allowed countries. TwiML escaping: a payload that contains TwiML tags creates no voice command. |  |
| EXC-486 | Personal notification rules (B7) | Dev | 3 | P0 | EXC-195, EXC-481 | A chain of channels and delays for two urgency levels. The high level requires at least one channel. Simulated test: Telegram at once, the second channel after 3 minutes without an ack. |  |
| EXC-487 | Contract tests for Twilio, ntfy and email, and fallback channel switching | QA | 3.5 | P0 | EXC-331, EXC-483, EXC-486 | Fake Twilio: calls, key presses, signature check, status callbacks. ntfy. SMTP. The fallback channel is used when the primary channel keeps failing. |  |
| EXC-488 | Weekly smoke test with real Twilio (gate 11, M1c part) | QA | 0.5 | P0 | EXC-397, EXC-483 | The workflow of EXC-397 adds a test call and a key-press ack on a test Twilio account. It is green for the last 7 days before v0.4.0 is tagged. |  |

### E1c.3 Shift swaps, iCal, heartbeat, PagerDuty Events

IDs EXC-500 to EXC-514. 5 tasks, 12 person-days.

| ID | Task | Role | Est. | Priority | Depends on | Done when | Newcomer |
| --- | --- | --- | ---: | --- | --- | --- | --- |
| EXC-500 | Two-way shift swap in chat | Dev | 3 | P0 | EXC-303, EXC-317 | A swap needs the other side to agree. It works end to end in Telegram and in Slack. It is in the parity suite of EXC-321. History is written to `oncall_shift_log`. |  |
| EXC-501 | iCal export with a revocable token (B9) | Dev | 2 | P1 | EXC-303, EXC-332 | An iCal URL per schedule and per person. Google Calendar can subscribe and shows the right shifts. Revocation takes effect immediately. | Yes |
| EXC-502 | Heartbeat (A5) | Dev | 3 | P0 | EXC-153, EXC-301 | A signal URL with a token. A period plus a grace time. When signals stop, an alert is raised through routing; when they resume, the group closes. Simulated-time tests cover a late heartbeat. |  |
| EXC-503 | Mapping specification for PagerDuty Events API v2 | BA | 1 | P1 | EXC-157 | A mapping table for `trigger`, `acknowledge`, `resolve`, `routing_key` and `dedup_key`. 3 real payloads from design partner teams map correctly on paper. |  |
| EXC-504 | Endpoint compatible with PagerDuty Events API v2 (N1) | Dev | 3 | P1 | EXC-158, EXC-392, EXC-503 | Alertmanager with `pagerduty_configs` can send by changing only the URL and the key. The endpoint is outside the OpenAPI spec and has a golden test and a fuzz target. |  |

### E1c.4 Basic OIDC

IDs EXC-515 to EXC-519. 2 tasks, 4.5 person-days.

| ID | Task | Role | Est. | Priority | Depends on | Done when | Newcomer |
| --- | --- | --- | ---: | --- | --- | --- | --- |
| EXC-515 | OIDC login, linked by `iss` and `sub` | Sec | 3 | P0 | EXC-225, EXC-330, EXC-451 | Login through one OIDC provider using go-oidc. PKCE, state, nonce. Tests against a fake provider. Local accounts still work. An OIDC account is bound to a user by (`iss`, `sub`) from the first release; it is never merged with a local account by email; a false `email_verified` is rejected. Every discovery, JWKS and token request goes through the SSRF-protected client (N14); an issuer that points to loopback or to a metadata address is blocked. Group-to-role mapping is left to M3. |  |
| EXC-516 | Negative OIDC test suite with a fake provider | QA | 1.5 | P0 | EXC-515 | Tokens with a wrong issuer, wrong nonce or wrong audience, expired tokens and a false `email_verified` are all rejected. A local account with the same email is not taken over. Runs in CI. |  |

### E1c.5 Public benchmark, soak, database chaos

IDs EXC-520 to EXC-539. 7 tasks, 18 person-days.

| ID | Task | Role | Est. | Priority | Depends on | Done when | Newcomer |
| --- | --- | --- | ---: | --- | --- | --- | --- |
| EXC-520 | Load generator in the repository | SRE | 4 | P0 | EXC-432 | A bench command: fixed arrival rate, configurable fingerprint distribution, fake receiving channel. It measures ingest p50 and p99, lost events and backlog drain time. | Yes: extra benchmark scenarios, once the command is stable |
| EXC-521 | N7 benchmark for profiles S and M | SRE | 4 | P0 | EXC-520 | 500 alerts per second for 10 minutes. p99 from `received_at` to the request at the fake channel. Minimum resources. It states where PostgreSQL runs. The result is recorded whether it passes or not. Non-functional targets are corrected to the measurements. |  |
| EXC-522 | cgroup resource limit job | DevOps | 1 | P0 | EXC-520 | Compose runs the binary with 1 vCPU and 512 MB in profile S as defined in decision Q7. The all-in-one setup is not OOM-killed during 1 hour at 5 alerts per second. If it fails, record the real measured figure and correct the published figure in the README in the same PR. |  |
| EXC-523 | 72-hour soak test | SRE | 3 | P0 | EXC-521 | Profile M load for 72 hours without a break: memory does not grow monotonically; goroutines are stable; the oldest outbox row is under 5 seconds old. |  |
| EXC-524 | Database connection loss chaos test | QA | 4 | P0 | EXC-356, EXC-390 | A 30-second cut, a 2-second delay, a bandwidth choke and a one-way cut (the network fault proxy is chosen after an evaluation). 20 rounds: no 202 without the event in the database; recovery in under 30 seconds after the database returns. |  |
| EXC-525 | PostgreSQL 16–19 and PgBouncer matrix for the benchmark | DevOps | 1 | P1 | EXC-521 | The profile S benchmark runs on PostgreSQL 16 and 19, with and without PgBouncer transaction mode. The differences are recorded. |  |
| EXC-526 | One-command benchmark workflow and README update | DevOps | 1 | P0 | EXC-521 | Results are published with the machine configuration, the versions and the command to reproduce them. The README replaces "design targets" with measurements. |  |

### E1c.6 Operations and dogfooding

IDs EXC-540 to EXC-559. 6 tasks, 12 person-days.

| ID | Task | Role | Est. | Priority | Depends on | Done when | Newcomer |
| --- | --- | --- | ---: | --- | --- | --- | --- |
| EXC-540 | Dogfood and dead-man plan | SRE | 1 | P0 | EXC-355 | A one-page plan: what is monitored, where it runs, the kind of external check service, the monthly cost, the person responsible "(to be added)". The project owner approves the cost (Q9). |  |
| EXC-541 | Postgres tuning guide | SRE | 2 | P1 | EXC-431, EXC-521 | Values for autovacuum, `max_connections`, WAL and checkpoints for S, M and L. After 1 hour of profile M load, the outbox and timer tables have not bloated beyond 2 times. |  |
| EXC-542 | Three Grafana dashboards | SRE | 3 | P1 | EXC-267, EXC-433 | SLO overview, hot path, database and queues. The JSON is in the repository. Importing into a clean Grafana works at once. Each panel answers one operational question. | Yes |
| EXC-543 | Dogfood deployment and SLO page | SRE | 3 | P0 | EXC-355, EXC-540 | A Single-profile installation (per Q9) monitors the project's infrastructure with an external dead-man. It runs for 7 days without a break. The SLO page shows real measurements and names the profile. It makes no commitment to the SLO of the HA profile. |  |
| EXC-544 | Clock skew metric | SRE | 1 | P1 | EXC-267 | The process clock is compared with Postgres time periodically. A warning is raised above 2 seconds of skew. When the container clock is skewed on purpose, the warning fires and escalation times do not change. | Yes |
| EXC-545 | Signed fallback ack link (N19) | SRE | 2 | P1 | EXC-451 | Every notification has a signed ack link: bound to one person and one alert group, with an expiry, single use, ack only (no resolve), and a confirmation step by POST. The behavior of link previewers on Slack and Telegram is tested and recorded (unverified). With inbound traffic from Slack and Telegram blocked, an ack through the link still works. |  |

### E1c.7 Architecture review and M1 release

IDs EXC-560 to EXC-599. 5 tasks, 9 person-days.

| ID | Task | Role | Est. | Priority | Depends on | Done when | Newcomer |
| --- | --- | --- | ---: | --- | --- | --- | --- |
| EXC-560 | Breaking spec change check in CI | SA | 1.5 | P0 | M0: E0.9 | A PR that breaks the API is blocked unless it carries the label that allows it. |  |
| EXC-561 | Architecture review at the end of M1 | SA | 2 | P1 | EXC-523, EXC-524 | The code is compared with the ADRs. Every ADR is either accepted or superseded. ADRs that have drifted are updated. |  |
| EXC-562 | Review of default values with design partner teams | BA | 1 | P2 | EXC-441 | The 5-minute group reopen threshold, the step wait time, the 90-day payload retention: each value has at least 2 teams that confirm it or ask for a change. |  |
| EXC-563 | M1c UAT and migration report | BA | 4 | P0 | EXC-440, EXC-455, EXC-483, EXC-521, EXC-523, EXC-524 | Adoption criterion, on a release candidate that is green on the benchmark, the soak test and the database chaos test: 3 teams use it as their main paging tool for at least 14 days, still keeping a dead-man and an independent fallback channel; no page is missed; each team confirms in writing that it understands the label. Fallback rule: if 3 teams are not reached after 2 release trains, release v0.4.0 with the actual number of teams, which must be at least 1. A report gives migration time and obstacles. |  |
| EXC-564 | 13-gate report, release v0.4.0 and announcement | PM | 0.5 | P0 | EXC-395, EXC-449, EXC-487, EXC-488, EXC-516, EXC-522, EXC-523, EXC-524, EXC-526, EXC-543, EXC-563 | All 13 gates are green in the attached report. The independent review of EXC-449 is done (if no second person exists: v0.4.0 still ships but keeps the pre-release flag and the beta label, and states "no independent review yet"). GitHub Release v0.4.0 is not flagged pre-release and ships no earlier than 14 days after the release candidate. The label reads "usable in production in the Single profile, with a dead-man check and an independent fallback channel; the SLO of the HA profile has not been measured for 30 days". The announcement is in both languages. |  |

## M2 Incident coordination

M2 adds incident coordination in chat: incidents, roles, timeline, workflows, alert storm protection, outbound webhooks and the Helm chart. It starts after M1c meets its exit criteria.

Version: v0.5.0. 29 tasks, 140 person-days. This total includes 1 person-day of EXC-987, listed under [Cross-milestone task](#cross-milestone-task). Scope, exit criteria and target dates: [roadmap](../ROADMAP.md#exit-criteria).

| Epic | IDs | Tasks | Person-days |
| --- | --- | ---: | ---: |
| E2.1 Incident model, roles, timeline | 600–619 | 6 | 34 |
| E2.2 Slack channels and Telegram topics, incident ChatOps | 620–639 | 5 | 27.5 |
| E2.3 Runbooks, workflows, update reminders | 640–654 | 6 | 27.5 |
| E2.4 Alert storm protection | 655–664 | 2 | 10 |
| E2.5 Signed outbound webhooks, retention limits | 665–674 | 3 | 13 |
| E2.6 Helm chart | 675–684 | 2 | 6 |
| E2.7 Demo, game day, handover to a maintainer group | 685–699 | 5 | 21 |
| Share of EXC-987 | 987 | | 1 |
| **Total** | | **29** | **140** |

### E2.1 Incident model, roles, timeline

IDs EXC-600 to EXC-619. 6 tasks, 34 person-days.

| ID | Task | Role | Est. | Priority | Depends on | Done when | Newcomer |
| --- | --- | --- | ---: | --- | --- | --- | --- |
| EXC-600 | Specification of the incident lifecycle, Telegram topics and the N3 matrix for M2 (C1–C3) | BA | 4 | P0 | EXC-450–599 (M1c complete) | One simulated incident is walked through on paper on both Slack and Telegram. Bot API limits for topics are recorded with their source. Each incident action has one row in the N3 matrix. |  |
| EXC-601 | ADR-0023: incident model, timeline, workflows | SA | 4 | P0 | EXC-600 | The ADR is merged. The schema has a table that links incidents to alert groups. A test proves that a failing workflow does not block a state transition. |  |
| EXC-602 | Incident schema and API: declaration, renamable severities SEV1–SEV4, states, links to alert groups and services (C1) | Dev | 8 | P0 | EXC-601 | Declaring from an alert group links that group and its service automatically. The endpoints are in the OpenAPI spec. An alert never becomes an incident by itself. |  |
| EXC-603 | Incident roles and handover: incident commander, comms lead, scribe (C2) | Dev | 5 | P0 | EXC-602 | The person who declares holds the incident commander role until it is handed over. One person can hold several roles. Every role change is written to the timeline. |  |
| EXC-604 | Automatic timeline: state, severity, roles, linked alerts, pinned or reaction-marked messages (C3) | Dev | 7 | P0 | EXC-602 | A simulated incident has all 5 kinds of event in its timeline with no manual entry. The full conversation is not recorded. |  |
| EXC-605 | Minimal web UI for incidents: list, detail page, declaration from the web | Dev | 6 | P1 | EXC-602, EXC-604, EXC-450–479 (E1c.1) | Declaring, viewing the timeline and changing state work in the web UI. No action is available only in the web UI. | Yes: read-only screens |

### E2.2 Slack channels and Telegram topics, incident ChatOps

IDs EXC-620 to EXC-639. 5 tasks, 27.5 person-days.

| ID | Task | Role | Est. | Priority | Depends on | Done when | Newcomer |
| --- | --- | --- | ---: | --- | --- | --- | --- |
| EXC-620 | Slack: create a dedicated channel per incident, invite role holders, pin a summary (C3) | Dev | 6 | P0 | EXC-602, EXC-315–329 (E1b.2) | A new incident has its own channel within 5 seconds. The channel is private by default. |  |
| EXC-621 | Telegram: create a topic in a preconfigured supergroup (C3) | Dev | 6 | P0 | EXC-602, EXC-210–224 (E1a.4) | A new incident has its own topic within 5 seconds. If the bot lacks the right to manage topics, it reports a clear error and the incident is still created. |  |
| EXC-622 | Incident ChatOps commands on both platforms: declare, change severity and state, assign roles, link alerts | Dev | 10 | P0 | EXC-603, EXC-620, EXC-621 | Every row of the N3 matrix (EXC-600) works on both Slack and Telegram. Any difference is recorded in the matrix. |  |
| EXC-623 | Permission checks for incident ChatOps commands | Sec | 1.5 | P0 | EXC-622 | A person outside a team cannot declare an incident on behalf of that team. A user with no linked account is refused and the state does not change. |  |
| EXC-624 | End-to-end simulated incident on Slack and Telegram; extend the ChatOps parity suite | QA | 4 | P0 | EXC-622, EXC-604 | An automated test runs a whole incident without leaving chat on both adapters: channel or topic within 5 seconds, roles, timeline. |  |

### E2.3 Runbooks, workflows, update reminders

IDs EXC-640 to EXC-654. 6 tasks, 27.5 person-days.

| ID | Task | Role | Est. | Priority | Depends on | Done when | Newcomer |
| --- | --- | --- | ---: | --- | --- | --- | --- |
| EXC-640 | Runbooks attached to services, pinned in the incident channel on the move to Investigating (C4) | Dev | 5 | P1 | EXC-620, EXC-621 | On the state change to Investigating, the service's runbook is pinned in the channel and in the topic. | Yes |
| EXC-641 | Workflow engine: fixed triggers and actions, CEL conditions, run through River, decoupled from state transitions (C5, the Must part of M2) | Dev | 10 | P0 | EXC-601 | Test `TestWorkflowFailureDoesNotBlockTransition`: with a workflow that fails or hangs for 60 seconds, the incident state transition still completes in under 1 second, repeated 100 times. No arbitrary code, no loops. At least the send-message action exists. |  |
| EXC-642 | Workflow actions: page a schedule, call a webhook | Dev | 6 | P1 | EXC-641, EXC-666 | Each action has a test. Webhook calls go through the SSRF-protected client. The actions that create a ticket and update the status page are in EXC-869 and EXC-855. |  |
| EXC-643 | Workflow quotas and loop protection; workflows run with the creator's permissions | Sec | 1.5 | P0 | EXC-641 | Workflows that trigger each other are cut off after the configured number of rounds. Above the quota, the workflow stops and an audit record is written. |  |
| EXC-644 | Periodic update reminders for the incident commander, less frequent once Mitigated (C6) | Dev | 3 | P2 | EXC-603 | Simulated-time test: reminders come at the right interval and stop when the incident is resolved. | Yes |
| EXC-645 | SLO for outbound webhooks and workflows; visible failed-job queue | SRE | 2 | P1 | EXC-641, EXC-666 | With a webhook target that hangs for 30 seconds, hot path SLIs 2 and 3 do not change. A metric and a page for failed jobs exist. |  |

### E2.4 Alert storm protection

IDs EXC-655 to EXC-664. 2 tasks, 10 person-days.

| ID | Task | Role | Est. | Priority | Depends on | Done when | Newcomer |
| --- | --- | --- | ---: | --- | --- | --- | --- |
| EXC-655 | Alert storm protection: per-service limit, from the 11th group onward everything is merged into one summary page (A6) | Dev | 7 | P0 | EXC-190–209 (E1a.3) | 200 new groups in 5 minutes create at most 11 pages for that service. The threshold is configurable. |  |
| EXC-656 | Storm protection load test: 10,000 alerts in 5 minutes on one service | SRE | 3 | P0 | EXC-655, EXC-520–539 (E1c.5) | The number of pages follows rule A6. SLI 2 of other services does not change. The 200-group test runs in CI. |  |

### E2.5 Signed outbound webhooks, retention limits

IDs EXC-665 to EXC-674. 3 tasks, 13 person-days.

| ID | Task | Role | Est. | Priority | Depends on | Done when | Newcomer |
| --- | --- | --- | ---: | --- | --- | --- | --- |
| EXC-665 | ADR-0021: extend the outbound call policy to webhooks and workflows | SA | 1 | P0 | EXC-330–339 (E1b.3) | The ADR is merged. Requests to 169.254.169.254 and to internal ranges are blocked by default in both outbound webhooks and workflow actions. |  |
| EXC-666 | Outbound webhooks for alert and incident events: HMAC-SHA256, secret rotation, retry with backoff, separate send queue (F3) | Dev | 9 | P0 | EXC-665, EXC-225–239 (E1a.5) | The signature covers the ID, the timestamp and the body. Sample verification code for receivers exists. Rotating the secret drops no event. Every request goes through the SSRF-protected client. |  |
| EXC-667 | Delete payloads at the retention limit, mask sensitive fields in the original payload | Sec | 3 | P1 | EXC-150–174 (E1a.1) | Payloads older than 90 days are deleted. Fields that match a masking rule do not appear in the database. |  |

### E2.6 Helm chart

IDs EXC-675 to EXC-684. 2 tasks, 6 person-days.

| ID | Task | Role | Est. | Priority | Depends on | Done when | Newcomer |
| --- | --- | --- | ---: | --- | --- | --- | --- |
| EXC-675 | Helm chart: split roles, pre-upgrade migration Job, PDB, probes, safe defaults | DevOps | 4 | P0 | EXC-250–264 (E1a.7), EXC-410–429 (E1b.8) | `helm install` works on kind. Upgrading the chart does not stop ingest. The chart uses `apiVersion: v2`. | Yes: listed as community work in the roadmap |
| EXC-676 | Chart CI and release: lint, test install on Helm 3 and 4, OCI push, signing | DevOps | 2 | P1 | EXC-675 | The chart is on `ghcr.io/<org>/<repo>` with a signature. CI runs a test install on both Helm versions. | Yes |

### E2.7 Demo, game day, handover to a maintainer group

IDs EXC-685 to EXC-699. 5 tasks, 21 person-days.

| ID | Task | Role | Est. | Priority | Depends on | Done when | Newcomer |
| --- | --- | --- | ---: | --- | --- | --- | --- |
| EXC-685 | Public demo environment, demo monitoring and release train monitoring | DevOps | 5 | P1 | EXC-675; the project owner approves the cost (Q9) | A public URL exists and is reset every 6 hours. No request goes to a channel provider. More than 16 days without a release opens an issue automatically. |  |
| EXC-686 | Quarterly game day process on the dogfood deployment | SRE | 2 | P2 | EXC-540–559 (E1c.6) | One game day has been run. The result is published in the repository. |  |
| EXC-687 | Hand governance to a maintainer group; first community call | PM | 3 | P1 | EXC-440–449 (E1b.11); 3 maintainers from 2 organizations | The governance RFC is adopted after 14 days of comments. Notes of the community call are posted in Discussions. Without 3 maintainers the task waits and does not block M2. |  |
| EXC-688 | M2 UAT with design partner teams; incident coordination documentation in English and Vietnamese | BA | 5 | P0 | EXC-624, EXC-656 | At least 2 design partner teams run a simulated incident on their own installation. Blocking bugs are closed. The documentation exists in both languages. | Yes: the translation part |
| EXC-689 | Hardening and release of v0.5.0: remaining bugs, upgrade notes, production-ready checklist, add `stale.yml` | Dev | 6 | P0 | EXC-688, EXC-987 | The M2 exit criteria are met. The go/no-go record is public. An upgrade from v0.4.x succeeds on sample data. |  |

## M3 Platform

M3 adds the platform features: OIDC group mapping, four-role RBAC, full audit, the Terraform provider, more importers and channels, and the 1.0 criteria.

Version: v0.6.0; v1.0.0 when its conditions are met. 28 tasks, 137 person-days. This total includes 1 person-day of EXC-987, listed under [Cross-milestone task](#cross-milestone-task). Scope, exit criteria and target dates: [roadmap](../ROADMAP.md#exit-criteria).

| Epic | IDs | Tasks | Person-days |
| --- | --- | ---: | ---: |
| E3.1 OIDC hardening | 700–709 | 3 | 9 |
| E3.2 Four-role RBAC and permission matrix | 710–729 | 4 | 22 |
| E3.3 Full audit | 730–739 | 2 | 11 |
| E3.4 Terraform provider | 740–759 | 6 | 37 |
| E3.5 PagerDuty importer, alerts by email, Teams | 760–774 | 4 | 28 |
| E3.6 Rolling upgrades, release branches, 1.0 criteria, security review | 775–799 | 8 | 27 |
| Cross-milestone tasks counted in M3 | 980–999 | 1 | 2 |
| Share of EXC-987 | 987 | | 1 |
| **Total** | | **28** | **137** |

### E3.1 OIDC hardening

IDs EXC-700 to EXC-709. 3 tasks, 9 person-days.

| ID | Task | Role | Est. | Priority | Depends on | Done when | Newcomer |
| --- | --- | --- | ---: | --- | --- | --- | --- |
| EXC-700 | ADR-0024: OIDC, team-based RBAC, audit log | SA | 3 | P0 | EXC-689 | The ADR is merged. Permissions are checked in the service layer. Audit records are written in the same transaction. The permission matrix can be turned into tests. |  |
| EXC-701 | OIDC: map groups to roles; upgrade path from local accounts | Dev | 5 | P0 | EXC-700, EXC-515–519 (E1c.4) | Identity provider groups map to the 4 roles. A local account is upgraded to OIDC by an action that an admin confirms, with no loss of permissions or history and no merge by email. Linking by (`iss`, `sub`) already exists since M1c (EXC-515). |  |
| EXC-702 | Tests for group mapping and the account upgrade path with a fake provider (Dex) | QA | 1 | P0 | EXC-701 | A person removed from a group loses the role at the next login. Upgrading the wrong person's account is rejected. The negative test suite of M1c (EXC-516) stays green. Runs in CI. |  |

### E3.2 Four-role RBAC and permission matrix

IDs EXC-710 to EXC-729. 4 tasks, 22 person-days.

| ID | Task | Role | Est. | Priority | Depends on | Done when | Newcomer |
| --- | --- | --- | ---: | --- | --- | --- | --- |
| EXC-710 | RBAC permission matrix: four roles times every API action | BA | 3 | P0 | EXC-700 | Each endpoint has exactly one row in the matrix. An upgrade path from the 2-role framework exists. |  |
| EXC-711 | Four-role RBAC bound to teams: policy, role assignment API, migration from the 2-role framework, applied to chat commands (F5) | Dev | 10 | P0 | EXC-710 | A person outside a team cannot change that team's schedules and policies, through the API or through chat. Viewers do not see phone numbers. |  |
| EXC-712 | RBAC matrix generated from OpenAPI: every endpoint times every role | Sec | 4 | P0 | EXC-711 | 100% of endpoints are green. A new endpoint without a permission declaration turns CI red. |  |
| EXC-713 | Web UI: manage roles and members per team | Dev | 5 | P1 | EXC-711 | Roles are assigned and revoked in the web UI. Every change produces an audit record. | Yes |

### E3.3 Full audit

IDs EXC-730 to EXC-739. 2 tasks, 11 person-days.

| ID | Task | Role | Est. | Priority | Depends on | Done when | Newcomer |
| --- | --- | --- | ---: | --- | --- | --- | --- |
| EXC-730 | Full audit: tamper-evident hash chain, chain verification command, SIEM export, view permissions, event coverage review (F6) | Sec | 6 | P0 | EXC-375–379 (E1b.6), EXC-700 | The verification command detects a modified or deleted record. Every write through the API has exactly one audit record. |  |
| EXC-731 | Filter API and audit viewer in the web UI | Dev | 5 | P1 | EXC-730, EXC-711 | Filter by person, object and time. Only permitted roles can view. | Yes |

### E3.4 Terraform provider

IDs EXC-740 to EXC-759. 6 tasks, 37 person-days.

| ID | Task | Role | Est. | Priority | Depends on | Done when | Newcomer |
| --- | --- | --- | ---: | --- | --- | --- | --- |
| EXC-740 | ADR-0025: design of a hand-written Terraform provider, with a test that detects spec drift | SA | 3 | P0 | EXC-560–599 (E1c.7) | The ADR is merged. CI warns when a field is added to the spec and the provider does not have it. |  |
| EXC-741 | Provider skeleton on terraform-plugin-framework, in a separate repository, calling the Go client generated from the spec | Dev | 5 | P0 | EXC-740 | One sample resource can be created, read, updated, deleted and imported. A `plan` after `apply` is empty. |  |
| EXC-742 | Resources and data sources for the whole configuration: users, teams, services, schedules, escalations, integrations, routing, silences, personal rules, workflows | Dev | 20 | P0 | EXC-741, EXC-711 | The whole sample configuration can be rebuilt with Terraform. The state holds no raw secret. The estimate has low confidence: no bottom-up figure exists for a hand-written provider. | Yes: one resource at a time, once the sample resource exists |
| EXC-743 | Provider acceptance tests on Terraform and OpenTofu | QA | 3 | P0 | EXC-742 | Create, update, import, no drift after `apply`. Rebuilding the whole configuration and then running `plan` gives an empty plan on both tools. |  |
| EXC-744 | Provider release pipeline: signing as the registries require, release for Terraform and OpenTofu | DevOps | 3 | P1 | EXC-741 | The provider installs from the registry. The registries' signing requirements are unverified and must be checked before the work starts. |  |
| EXC-745 | Provider documentation and configuration rebuild examples | Dev | 3 | P1 | EXC-742 | Each resource has a documentation page and an example that runs in CI. | Yes |

### E3.5 PagerDuty importer, alerts by email, Teams

IDs EXC-760 to EXC-774. 4 tasks, 28 person-days.

| ID | Task | Role | Est. | Priority | Depends on | Done when | Newcomer |
| --- | --- | --- | ---: | --- | --- | --- | --- |
| EXC-760 | PagerDuty importer on the M1b importer framework; print the table of old to new webhook URLs (F8) | Dev | 7 | P1 | EXC-340–354 (E1b.4) | PagerDuty fixtures import without error. The schedule for the next 30 days matches the old system. What could not be imported is listed. | Yes: one object-type mapper at a time |
| EXC-761 | Alerts by email: one address per integration, subject and body go through a template (A7) | Dev | 8 | P2 | EXC-150–174 (E1a.1) | Mail sent to the integration address creates an alert through the same ingest path. Size and rate limits exist. It passes the security review of EXC-779. |  |
| EXC-762 | Microsoft Teams: notifications and ack, resolve actions (B10) | Dev | 8 | P2 | EXC-190–209 (E1a.3) | It passes the shared notifier contract tests. An ack checks the linked identity. | Yes: with a maintainer review of the authentication part |
| EXC-763 | Second SMS and voice provider through the N5 interface | Dev | 5 | P1 | EXC-480–499 (E1c.2) | The new provider passes the contract tests of E1c.2 with no change to core code. Forged webhooks are rejected. | Yes |

### E3.6 Rolling upgrades, release branches, 1.0 criteria, security review

IDs EXC-775 to EXC-799. 8 tasks, 27 person-days.

| ID | Task | Role | Est. | Priority | Depends on | Done when | Newcomer |
| --- | --- | --- | ---: | --- | --- | --- | --- |
| EXC-775 | Zero-downtime rolling upgrade between two MINOR versions under load | SRE | 3 | P0 | EXC-410–429 (E1b.8) | The `upgrade-rolling` test in nightly CI: an upgrade between two MINOR versions under profile M load, with 0 bad minutes by SLI 1 and no canary failure, repeated 5 times. |  |
| EXC-776 | `release/X.Y` branches and automatic backport labels | DevOps | 2 | P1 | EXC-777 | A patch for the previous MINOR can be released from a label. |  |
| EXC-777 | 1.0 criteria and plan; support policy after 1.0 | PM | 2 | P0 | EXC-689 | The RFC "Definition of 1.0" is adopted: the `/v1` API is frozen; 6 consecutive releases upgraded without incident; at least 2 maintainers; at least 3 public adopters; the security review of EXC-779 is done; the rolling upgrade test of EXC-775 is green; the reference SLO is met for 30 consecutive days on the dogfood deployment in the published profile. |  |
| EXC-778 | Freeze the `/v1` API: spec review, breaking change check in CI, deprecation policy | SA | 5 | P1 | EXC-777, EXC-742 | CI turns red when a PR breaks the `/v1` spec. The list of endpoints that are not yet stable is published. |  |
| EXC-779 | Security review before 1.0; complete the Best Practices Badge at passing level | Sec | 3 | P0 | EXC-702, EXC-712, EXC-730 | The badge is at passing level. The review report is public after fixes. A paid external review waits for funding (Q9); until then a community review is used. |  |
| EXC-780 | Assessment of joining a neutral foundation | PM | 2 | P2 | EXC-687 | An assessment with a recommendation to apply or not. The current conditions of the foundations are unverified. |  |
| EXC-781 | M3 UAT with design partner teams; administration documentation (SSO, RBAC, audit, Terraform) in English and Vietnamese | BA | 5 | P1 | EXC-743, EXC-712 | One design partner team rebuilds its real configuration with Terraform. The documentation exists in both languages. | Yes: the translation part |
| EXC-782 | Hardening and release of v0.6.0 | Dev | 5 | P0 | EXC-743, EXC-775, EXC-779, EXC-987 | The M3 exit criteria are met. The go/no-go record is public. v1.0.0 is tagged only when the criteria of EXC-777 are met. |  |

### Cross-milestone tasks counted in M3

These tasks use the cross-milestone ID range but belong to M3. 1 task, 2 person-days.

| ID | Task | Role | Est. | Priority | Depends on | Done when | Newcomer |
| --- | --- | --- | ---: | --- | --- | --- | --- |
| EXC-980 | Monthly reliability report generated automatically from the dogfood deployment | SRE | 2 | P2 | EXC-540–559 (E1c.6) | The first monthly report is committed to the repository automatically. |  |

## M4 Mobile

M4 adds the mobile app and the push relay. It starts only when the project has at least 2 maintainers and someone holds and pays for the Apple and Google accounts and the relay host (EXC-800). The time Apple takes to approve the Critical Alerts entitlement is unverified.

Version: next MINOR. 20 tasks, 121 person-days. This total includes 1 person-day of EXC-987, listed under [Cross-milestone task](#cross-milestone-task). Scope, exit criteria and target dates: [roadmap](../ROADMAP.md#exit-criteria).

| Epic | IDs | Tasks | Person-days |
| --- | --- | ---: | ---: |
| E4.1 Spike and mobile app | 800–819 | 10 | 64 |
| E4.2 Push relay | 820–834 | 5 | 34 |
| E4.3 Mobile CI/CD, relay SLO | 835–849 | 5 | 22 |
| Share of EXC-987 | 987 | | 1 |
| **Total** | | **20** | **121** |

### E4.1 Spike and mobile app

IDs EXC-800 to EXC-819. 10 tasks, 64 person-days.

| ID | Task | Role | Est. | Priority | Depends on | Done when | Newcomer |
| --- | --- | --- | ---: | --- | --- | --- | --- |
| EXC-800 | Push relay operations plan and go/no-go decision for M4 | PM | 2 | P0 | EXC-782; at least 2 maintainers | An ADR states who holds and pays for the Apple and Google accounts and the relay host, and who is on call for the relay. If one condition is missing, M4 does not start. |  |
| EXC-801 | 1-week spike on real devices; decide the mobile framework (keep Flutter unless the spike rejects it) | Dev | 5 | P0 | EXC-800 | A critical-level push rings on one iOS device and one Android device with Do Not Disturb on. The decision is recorded as an ADR. |  |
| EXC-802 | Apply for Apple's Critical Alerts entitlement; open developer accounts held by the organization | PM | 2 | P0 | EXC-800 | The application is filed and the accounts are not held by one individual. The approval time is unverified: apply as soon as the go decision exists. |  |
| EXC-803 | API for mobile: device registration and revocation, device tokens, push notifier in the outbox | Dev | 8 | P0 | EXC-801, EXC-190–209 (E1a.3) | Device revocation takes effect immediately. Push is a channel in personal rules and passes the notifier contract tests. |  |
| EXC-804 | App: login, pairing with an installation, list of open alerts, ack, resolve, snooze | Dev | 15 | P0 | EXC-803 | An ack in the app cancels pending steps within 5 seconds. It runs on iOS and Android. |  |
| EXC-805 | App: urgent push that overrides silent mode on iOS and Android, ack from the notification | Dev | 12 | P0 | EXC-804, EXC-802, EXC-822 | A push to a real device with Do Not Disturb on still rings, on both iOS and Android. |  |
| EXC-806 | App: my on-call schedule, who is on call, quick override | Dev | 8 | P1 | EXC-804 | The data matches the "who is on call" API. An override created in the app shows in the web UI and in chat. | Yes |
| EXC-807 | App security: tokens in the operating system keystore, device binding, management of signing keys and APNs and FCM keys | Sec | 3 | P0 | EXC-804, EXC-820 | Signing keys are not on one personal machine only. Device revocation takes effect immediately. |  |
| EXC-808 | Real-device testing: iOS and Android matrix, Do Not Disturb, no network, app killed | QA | 5 | P0 | EXC-805 | A result table per device and operating system version is in the repository; every row rings. QA has not estimated M4; this figure comes from the backlog group. |  |
| EXC-809 | App UI in English and Vietnamese; installation and self-build guide | Dev | 4 | P1 | EXC-804 | An outside person can build the app by following the guide. Both languages are complete. | Yes |

### E4.2 Push relay

IDs EXC-820 to EXC-834. 5 tasks, 34 person-days.

| ID | Task | Role | Est. | Priority | Depends on | Done when | Newcomer |
| --- | --- | --- | ---: | --- | --- | --- | --- |
| EXC-820 | ADR-0026 and push relay threat model: end-to-end encryption, installation registration by key pair, quotas, no content logging | Sec | 6 | P0 | EXC-800 | The ADR and the threat model are merged. ntfy is documented as the alternative path. |  |
| EXC-821 | Relay service: receive from installations, forward to APNs and FCM, per-installation quota, no content storage | Dev | 12 | P0 | EXC-820 | The quota blocks an abusive installation. The relay's logs and database hold no notification content. |  |
| EXC-822 | End-to-end encryption: the installation encrypts, the app decrypts on the device | Dev | 8 | P0 | EXC-821 | Test `TestRelayCannotDecrypt`: a fake relay records every byte it receives; the title, body and service name of 100 sample alerts do not appear in the record; the relay holds no decryption key. |  |
| EXC-823 | Fail over to the next channel when the relay is down | Dev | 4 | P0 | EXC-821, EXC-803 | Simulated test: with the relay off, the next channel receives the notification within 60 seconds in 20 of 20 runs. No duplicate send when the relay returns. |  |
| EXC-824 | Path for self-builders: configure their own APNs and FCM keys, bypassing the project's relay | Dev | 4 | P1 | EXC-821 | A self-built app sends push without touching the project's infrastructure (network test). |  |

### E4.3 Mobile CI/CD, relay SLO

IDs EXC-835 to EXC-849. 5 tasks, 22 person-days.

| ID | Task | Role | Est. | Priority | Depends on | Done when | Newcomer |
| --- | --- | --- | ---: | --- | --- | --- | --- |
| EXC-835 | Mobile and relay CI/CD: build and sign iOS and Android; relay deployment pipeline; certificate management | DevOps | 5 | P0 | EXC-801, EXC-807 | Internal test builds are released automatically from a tag. |  |
| EXC-836 | Publish the app on the App Store and Google Play | DevOps | 4 | P0 | EXC-835, EXC-802 | The app installs from both stores. The process and the actual review time are recorded. |  |
| EXC-837 | SLO, dead-man and runbook for the push relay | SRE | 3 | P0 | EXC-821 | A push delivery SLI and a separate dead-man exist. The runbook has been run. Turning the relay off raises a warning. |  |
| EXC-838 | Production relay deployment and relay on-call schedule | SRE | 4 | P0 | EXC-837, EXC-800 | The relay meets its SLO for 14 days. At least 2 people are in the on-call schedule. |  |
| EXC-839 | Closed beta with design partner teams, hardening and M4 release | Dev | 6 | P0 | EXC-808, EXC-836, EXC-838, EXC-987 | The M4 exit criteria are met. At least 2 teams use the app for 14 days. The go/no-go record is public. |  |

## M5 Learning

M5 adds the status page, postmortems with action items, and analytics.

Version: next MINOR. 17 tasks, 98.5 person-days. This total includes 1 person-day of EXC-987, listed under [Cross-milestone task](#cross-milestone-task). Scope, exit criteria and target dates: [roadmap](../ROADMAP.md#exit-criteria).

| Epic | IDs | Tasks | Person-days |
| --- | --- | ---: | ---: |
| E5.1 Status page | 850–864 | 6 | 32 |
| E5.2 Postmortems and action items | 865–879 | 5 | 33 |
| E5.3 Analytics and on-call compensation report | 880–899 | 4 | 23.5 |
| Cross-milestone tasks counted in M5 | 980–999 | 2 | 9 |
| Share of EXC-987 | 987 | | 1 |
| **Total** | | **17** | **98.5** |

### E5.1 Status page

IDs EXC-850 to EXC-864. 6 tasks, 32 person-days.

| ID | Task | Role | Est. | Priority | Depends on | Done when | Newcomer |
| --- | --- | --- | ---: | --- | --- | --- | --- |
| EXC-850 | Specification of status page and postmortem: C7, D1, approval flow for public updates | BA | 4 | P0 | EXC-689 | Each requirement C7 and D1–D4 has acceptance criteria that a test can check. |  |
| EXC-851 | ADR-0027: read model for analytics and the status page | SA | 1.5 | P0 | EXC-850 | The ADR is merged: read-only, a separate pool, an optional read replica; the status page has a static copy. |  |
| EXC-852 | Public and internal status page: components mapped to services, separate listener and origin, updates sent by a person (C7) | Dev | 12 | P0 | EXC-851, EXC-602 | No admin cookie on the public origin. Update content is sanitized and the XSS tests fail to inject. The internal page requires login. No update is published automatically. |  |
| EXC-853 | Subscribers by email, webhook and RSS: two-step subscription, rate limit, webhooks through the SSRF-protected client | Dev | 7 | P0 | EXC-852, EXC-666 | No mail can be sent to an unconfirmed address. A subscriber webhook to an internal range is blocked. |  |
| EXC-854 | Cached static copy of the status page; isolation test with the hot path and Postgres down | SRE | 4.5 | P0 | EXC-852 | Test `TestStatusPageSurvivesOutage` in CI: with Postgres and the `ingest`, `engine` and `notifier` roles off, the status page keeps returning 200 with the latest state and its timestamp for 10 minutes without a break. |  |
| EXC-855 | Workflow action and chat command that draft a status page update | Dev | 3 | P1 | EXC-852, EXC-641 | A draft becomes public only after a person presses send. | Yes |

### E5.2 Postmortems and action items

IDs EXC-865 to EXC-879. 5 tasks, 33 person-days.

| ID | Task | Role | Est. | Priority | Depends on | Done when | Newcomer |
| --- | --- | --- | ---: | --- | --- | --- | --- |
| EXC-865 | Postmortem built from the timeline: template, review step, automatic draft for SEV1 and SEV2 (D1) | Dev | 12 | P0 | EXC-850, EXC-604 | End-to-end test: from a simulated incident with all 5 kinds of event, a postmortem draft is built with no field entered by hand. It cannot be closed before the review. |  |
| EXC-866 | Action items and two-way sync with GitHub: title, state, assignee (D2) | Dev | 9 | P0 | EXC-865, EXC-225–239 (E1a.5) | Closing the issue on GitHub closes the action item within 5 minutes. On a conflict the ticket system wins. A webhook with a wrong signature is rejected. The documentation states the minimum scope. |  |
| EXC-867 | Action item sync with Jira | Dev | 6 | P1 | EXC-866 | The same contract test suite as GitHub. The token has the minimum scope. | Yes: once the GitHub adapter exists as a model |
| EXC-868 | Action item sync with Linear | Dev | 4 | P2 | EXC-866 | The same contract test suite as GitHub. | Yes |
| EXC-869 | Workflow action that creates a ticket | Dev | 2 | P1 | EXC-866, EXC-641 | A workflow can create a GitHub issue. A ticket creation failure does not block a state transition. | Yes |

### E5.3 Analytics and on-call compensation report

IDs EXC-880 to EXC-899. 4 tasks, 23.5 person-days.

| ID | Task | Role | Est. | Priority | Depends on | Done when | Newcomer |
| --- | --- | --- | ---: | --- | --- | --- | --- |
| EXC-880 | Analytics: MTTA, MTTR, frequency per service, on-call load per person; separate read pool (D3) | Dev | 10 | P0 | EXC-851 | MTTA and MTTR can be reproduced with one query and are computed separately for alert groups and incidents. Heavy queries do not change the hot path SLIs. |  |
| EXC-881 | Web UI: analytics page | Dev | 6 | P1 | EXC-880 | The four metrics of D3 can be filtered by team, service and time range. | Yes |
| EXC-882 | On-call compensation report: on-call hours by weekday, weekend and public holiday; out-of-hours pages; CSV export (D4) | Dev | 5 | P2 | EXC-880, EXC-175–189 (E1a.2) | The team's total on-call hours match `oncall_shift_log`. The report does not compute money. | Yes |
| EXC-883 | Tests that reproduce the metrics from prepared data | QA | 2.5 | P0 | EXC-880 | Recomputed MTTA and MTTR match the prepared data. If EXC-882 exists, total on-call hours match the schedule. |  |

### Cross-milestone tasks counted in M5

These tasks use the cross-milestone ID range but belong to M5. 2 tasks, 9 person-days.

| ID | Task | Role | Est. | Priority | Depends on | Done when | Newcomer |
| --- | --- | --- | ---: | --- | --- | --- | --- |
| EXC-983 | M5 UAT with design partner teams; status page, postmortem and analytics documentation in English and Vietnamese | BA | 4 | P1 | EXC-854, EXC-865, EXC-883 | One design partner team writes a real postmortem from a timeline. The documentation exists in both languages. | Yes: the translation part |
| EXC-984 | Hardening and M5 release | Dev | 5 | P0 | EXC-854, EXC-866, EXC-883, EXC-987 | The M5 exit criteria are met. The go/no-go record is public. |  |

## M6 Extensions

M6 adds synthetic checks, SLOs with burn rate alerts, and optional AI features that are off by default. Most of M6 is P1 or P2.

Version: next MINOR. 20 tasks, 112.5 person-days. This total includes 1 person-day of EXC-987, listed under [Cross-milestone task](#cross-milestone-task). Scope, exit criteria and target dates: [roadmap](../ROADMAP.md#exit-criteria).

| Epic | IDs | Tasks | Person-days |
| --- | --- | ---: | ---: |
| E6.1 Synthetic checks | 900–914 | 4 | 25 |
| E6.2 SLOs and burn rate | 915–929 | 5 | 32 |
| E6.3 AI and guardrails | 930–949 | 7 | 42 |
| Cross-milestone tasks counted in M6 | 980–999 | 4 | 12.5 |
| Share of EXC-987 | 987 | | 1 |
| **Total** | | **20** | **112.5** |

### E6.1 Synthetic checks

IDs EXC-900 to EXC-914. 4 tasks, 25 person-days.

| ID | Task | Role | Est. | Priority | Depends on | Done when | Newcomer |
| --- | --- | --- | ---: | --- | --- | --- | --- |
| EXC-900 | Synthetic checks for HTTP, TCP and TLS certificate expiry, run from the installation itself (A8) | Dev | 14 | P2 | EXC-330–339 (E1b.3), EXC-300–314 (E1b.1) | An HTTP check that fails 3 times in a row raises an alert through routing. One measurement point; no multi-region measurement. |  |
| EXC-901 | Synthetic check policy: only admins create checks, target list from the configuration file, no response body returned, quotas | Sec | 2 | P2 | EXC-900 | A non-admin cannot create a check. Test: checks to 169.254.169.254, loopback and private ranges are blocked. Required if EXC-900 is done. |  |
| EXC-902 | Separate the check runner from the hot path; metrics and load test | SRE | 4 | P2 | EXC-900 | 1,000 checks per minute do not change hot path SLI 2. |  |
| EXC-903 | Web UI and Terraform resource for synthetic checks | Dev | 5 | P2 | EXC-900, EXC-742 | A check can be created in the web UI and with Terraform. A `plan` after `apply` is empty. | Yes |

### E6.2 SLOs and burn rate

IDs EXC-915 to EXC-929. 5 tasks, 32 person-days.

| ID | Task | Role | Est. | Priority | Depends on | Done when | Newcomer |
| --- | --- | --- | ---: | --- | --- | --- | --- |
| EXC-915 | Specification of D5: SLI data sources, windows, burn rate formula | BA | 4 | P1 | EXC-880 | The acceptance criteria can be checked by tests. The SLI source is settled in an ADR. The original requirement does not name an SLI source. |  |
| EXC-916 | SLO and error budget: model, calculation, API (D5) | Dev | 12 | P1 | EXC-915 | The error budget can be recomputed from the source data. Tests use a prepared data series. |  |
| EXC-917 | Burn rate alerts through routing and escalation | Dev | 7 | P1 | EXC-916 | A budget burn rate above the threshold raises an alert. A simulated-time test proves the window is right. |  |
| EXC-918 | Web UI and Terraform resource for SLOs | Dev | 6 | P1 | EXC-916, EXC-742 | An SLO can be declared in the web UI and with Terraform. The page shows the remaining budget. | Yes |
| EXC-919 | Run burn rate alerts on a real SLO of the dogfood deployment | SRE | 3 | P1 | EXC-917, EXC-540–559 (E1c.6) | Burn rate alerts run on a real SLO of the dogfood deployment for 30 consecutive days. The result is published. |  |

### E6.3 AI and guardrails

IDs EXC-930 to EXC-949. 7 tasks, 42 person-days.

| ID | Task | Role | Est. | Priority | Depends on | Done when | Newcomer |
| --- | --- | --- | ---: | --- | --- | --- | --- |
| EXC-930 | ADR on AI: pluggable providers, off by default, which data is sent out | SA | 4 | P2 | EXC-865 | The ADR is merged. AI has no permission to act. With AI off, the system is fully functional. |  |
| EXC-931 | Model call layer and guardrails: secret filtering, no tools, output escaping, quotas, audit, calls through the SSRF-protected client | Sec | 8 | P2 | EXC-930 | A prompt injection test set in alert payloads produces no action and no markup. |  |
| EXC-932 | Incident summary for people who join the channel late (E1) | Dev | 8 | P2 | EXC-931, EXC-622 | The summary is built from the timeline and is marked as machine-written. A provider failure does not affect the incident channel. |  |
| EXC-933 | Suggestions of similar incidents and related runbooks with pgvector (E2) | Dev | 12 | P2 | EXC-931, EXC-640 | Without the pgvector extension, the feature turns off cleanly and core migrations do not break. |  |
| EXC-934 | AI postmortem draft from the timeline (E3) | Dev | 6 | P2 | EXC-931, EXC-865 | The draft is a starting point for a person to edit. It still goes through the review step of D1. |  |
| EXC-935 | Network test with AI off (the default) | QA | 1 | P0 | EXC-330–339 (E1b.3) | Extends the N22 network test of EXC-333: a default installation (AI off) runs for 10 minutes in a network that blocks outbound traffic, and no outbound connection is attempted. Runs in CI. It can run even before any AI feature exists. |  |
| EXC-936 | Prompt injection test suite for AI features | QA | 3 | P2 | EXC-931 | A set of alert payloads with hostile instructions produces no action and no markup. Done only if EXC-931 ships. |  |

### Cross-milestone tasks counted in M6

These tasks use the cross-milestone ID range but belong to M6. 4 tasks, 12.5 person-days.

| ID | Task | Role | Est. | Priority | Depends on | Done when | Newcomer |
| --- | --- | --- | ---: | --- | --- | --- | --- |
| EXC-981 | Continuous fuzzing: ClusterFuzzLite on PRs; consider applying to OSS-Fuzz when eligible | Sec | 2 | P2 | EXC-380–409 (E1b.7) | Fuzzing runs on every PR that touches a parser. | Yes |
| EXC-982 | ADR-0028: scaling thresholds and the conditions for adding a broker | SA | 1.5 | P1 | EXC-520–539 (E1c.5) | The ADR states thresholds as figures measured by the N7 benchmark. The default is no broker. |  |
| EXC-985 | M6 UAT; SLO, synthetic check and AI documentation in English and Vietnamese | BA | 4 | P1 | EXC-919 | The documentation states that AI is off by default and which data leaves the installation when it is on. Both languages are complete. | Yes: the translation part |
| EXC-986 | Hardening and M6 release | Dev | 5 | P0 | EXC-935, EXC-987 | The M6 exit criteria are met for the features that ship. The go/no-go record is public. |  |

## Cross-milestone task

EXC-987 recurs at the start of each milestone from M2 to M6. It is one task of 5 person-days; 1 person-day is counted in each of the five milestones.

| ID | Task | Milestone | Role | Est. | Priority | Depends on | Done when | Newcomer |
| --- | --- | --- | --- | ---: | --- | --- | --- | --- |
| EXC-987 | At the start of each milestone M2–M6: re-estimate from measured velocity and review the threat model (1 day per milestone) | M2–M6 | PM | 5 | P0 | EXC-440–449 (E1b.11) | Each milestone has a PR that changes `ROADMAP` with the reason and a PR that updates `docs/threat-model.md` before coding starts. Tasks of that milestone above 10 person-days are split (currently EXC-742, EXC-804, EXC-805, EXC-900 and similar tasks). |  |

## Newcomer-friendly tasks

46 of the 407 tasks are marked as suited to a first contribution. A task opens only once the interface it builds on is stable. Where only part of a task is open, or it waits for a specific task, the Note column says so.

The packages `escalation` and `schedule`, the queue, the migrations and `auth` are not open to newcomers. They need a maintainer review and are protected by `CODEOWNERS`. No task in those areas carries the mark.

| ID | Task | Milestone | Epic | Est. | Note |
| --- | --- | --- | --- | ---: | --- |
| EXC-032 | Vietnamese–English glossary | M0 | E0.3 | 0.5 |  |
| EXC-034 | Bilingual versions of the governance files | M0 | E0.3 | 1 |  |
| EXC-069 | SPDX header check in CI | M0 | E0.6 | 0.5 |  |
| EXC-076 | Documentation link check in CI | M0 | E0.6 | 0.5 |  |
| EXC-217 | Email notifier over SMTP | M1a | E1a.4 | 2 |  |
| EXC-242 | Example configuration for a 5-person team, with a golden test | M1a | E1a.6 | 1 |  |
| EXC-256 | Installation documentation | M1a | E1a.7 | 2 |  |
| EXC-284 | English design summary | M1a | E1a.9 | 3 |  |
| EXC-344 | Grafana OnCall importer | M1b | E1b.4 | 4 | One object mapper at a time, once EXC-342 is stable |
| EXC-362 | Prometheus alert rules with `promtool` tests | M1b | E1b.5 | 2 |  |
| EXC-394 | Traceability matrix from requirements to tests | M1b | E1b.7 | 1.5 |  |
| EXC-415 | Versioned documentation site | M1b | E1b.8 | 1.5 |  |
| EXC-447 | Process for keeping the English and Vietnamese versions in sync | M1b | E1b.11 | 1.5 |  |
| EXC-453 | Team, service and integration screens | M1c | E1c.1 | 4 | Simple CRUD screens, once EXC-451 is stable |
| EXC-457 | i18n framework and Vietnamese UI | M1c | E1c.1 | 2 |  |
| EXC-501 | iCal export with a revocable token (B9) | M1c | E1c.3 | 2 |  |
| EXC-520 | Load generator in the repository | M1c | E1c.5 | 4 | Extra benchmark scenarios, once the command is stable |
| EXC-542 | Three Grafana dashboards | M1c | E1c.6 | 3 |  |
| EXC-544 | Clock skew metric | M1c | E1c.6 | 1 |  |
| EXC-605 | Minimal web UI for incidents: list, detail page, declaration from the web | M2 | E2.1 | 6 | Read-only screens |
| EXC-640 | Runbooks attached to services, pinned in the incident channel on the move to Investigating (C4) | M2 | E2.3 | 5 |  |
| EXC-644 | Periodic update reminders for the incident commander, less frequent once Mitigated (C6) | M2 | E2.3 | 3 |  |
| EXC-675 | Helm chart: split roles, pre-upgrade migration Job, PDB, probes, safe defaults | M2 | E2.6 | 4 | Listed as community work in the roadmap |
| EXC-676 | Chart CI and release: lint, test install on Helm 3 and 4, OCI push, signing | M2 | E2.6 | 2 |  |
| EXC-688 | M2 UAT with design partner teams; incident coordination documentation in English and Vietnamese | M2 | E2.7 | 5 | The translation part |
| EXC-713 | Web UI: manage roles and members per team | M3 | E3.2 | 5 |  |
| EXC-731 | Filter API and audit viewer in the web UI | M3 | E3.3 | 5 |  |
| EXC-742 | Resources and data sources for the whole configuration: users, teams, services, schedules, escalations, integrations, routing, silences, personal rules, workflows | M3 | E3.4 | 20 | One resource at a time, once the sample resource exists |
| EXC-745 | Provider documentation and configuration rebuild examples | M3 | E3.4 | 3 |  |
| EXC-760 | PagerDuty importer on the M1b importer framework; print the table of old to new webhook URLs (F8) | M3 | E3.5 | 7 | One object-type mapper at a time |
| EXC-762 | Microsoft Teams: notifications and ack, resolve actions (B10) | M3 | E3.5 | 8 | With a maintainer review of the authentication part |
| EXC-763 | Second SMS and voice provider through the N5 interface | M3 | E3.5 | 5 |  |
| EXC-781 | M3 UAT with design partner teams; administration documentation (SSO, RBAC, audit, Terraform) in English and Vietnamese | M3 | E3.6 | 5 | The translation part |
| EXC-806 | App: my on-call schedule, who is on call, quick override | M4 | E4.1 | 8 |  |
| EXC-809 | App UI in English and Vietnamese; installation and self-build guide | M4 | E4.1 | 4 |  |
| EXC-855 | Workflow action and chat command that draft a status page update | M5 | E5.1 | 3 |  |
| EXC-867 | Action item sync with Jira | M5 | E5.2 | 6 | Once the GitHub adapter exists as a model |
| EXC-868 | Action item sync with Linear | M5 | E5.2 | 4 |  |
| EXC-869 | Workflow action that creates a ticket | M5 | E5.2 | 2 |  |
| EXC-881 | Web UI: analytics page | M5 | E5.3 | 6 |  |
| EXC-882 | On-call compensation report: on-call hours by weekday, weekend and public holiday; out-of-hours pages; CSV export (D4) | M5 | E5.3 | 5 |  |
| EXC-903 | Web UI and Terraform resource for synthetic checks | M6 | E6.1 | 5 |  |
| EXC-918 | Web UI and Terraform resource for SLOs | M6 | E6.2 | 6 |  |
| EXC-981 | Continuous fuzzing: ClusterFuzzLite on PRs; consider applying to OSS-Fuzz when eligible | M6 | Cross-milestone | 2 |  |
| EXC-983 | M5 UAT with design partner teams; status page, postmortem and analytics documentation in English and Vietnamese | M5 | Cross-milestone | 4 | The translation part |
| EXC-985 | M6 UAT; SLO, synthetic check and AI documentation in English and Vietnamese | M6 | Cross-milestone | 4 | The translation part |

Most of these tasks cannot start today, because the code they build on does not exist yet. What can be done now is to review the design: see [CONTRIBUTING.md](../CONTRIBUTING.md). The roadmap also lists [community work in parallel](../ROADMAP.md#community-work-in-parallel) that is outside this backlog, such as alert source presets and new notifiers. EXC-282 prepares 15 `good first issue` issues once M1a gives them a stable base.

## Turning the backlog into GitHub Issues

This file is the source until the issues exist. Two M0 tasks do the conversion: EXC-023 creates the project board, the GitHub Milestones and the labels, and EXC-045 imports the tasks. After the import, the issues are the working copy and this file stays as the overview.

### What is imported, and when

- **In M0 (EXC-045):** every M0 task and every P0 task of M1a. Each of the 67 requirements also gets exactly one issue.
- **Later:** the remaining tasks of M1 and the tasks of M2 to M6 are imported when their milestone approaches. The M2 to M6 tasks are re-estimated first (EXC-445, EXC-987), and any task above 10 person-days is split before it becomes an issue.
- **Never as tasks:** the recurring items EXC-950 to EXC-954. They describe ongoing duties, not work that closes.

### GitHub Milestones

One GitHub Milestone per roadmap milestone: M0, M1a, M1b, M1c, M2, M3, M4, M5 and M6. M0a and M0x are checkpoints inside M0 and do not get a GitHub Milestone of their own; their tasks are listed under [M0 Foundation](#m0-foundation). The due date of each GitHub Milestone is the target date in the [roadmap](../ROADMAP.md#milestones), in the column of the staffing scenario chosen in decision Q1. When the roadmap changes a date, the GitHub Milestone changes in the same pull request cycle.

### Mapping a task to an issue

| Backlog field | In the issue |
| --- | --- |
| ID and Task | Title, in the form `EXC-nnn: <task>`. The ID stays in the title so that commits, pull requests and documents can refer to it |
| Milestone | The GitHub Milestone |
| Priority | A `priority/` label: `priority/P0`, `priority/P1` or `priority/P2` |
| Epic | A field on the project board. Each epic may also have a tracking issue that lists its tasks |
| Role and code area | An `area/` label for the part of the system the task touches |
| Est. | A size field on the project board, in person-days |
| Depends on | A "Depends on" list of issue links in the body. For M1 tasks, replace each `M0: E0.x` with the specific M0 task IDs |
| Done when | A checklist in the body, one box per criterion |
| Newcomer | The `good first issue` label. Add the note from this file to the body |

Labels come in four prefixed groups, declared in `.github/labels.yml` and synced by a workflow (EXC-023): `kind/` (bug, feature, docs, rfc, chore), `area/`, `priority/` and `status/` (needs-triage, needs-info, accepted, blocked). The GitHub default names `good first issue` and `help wanted` are kept as they are.

### Checks after the import

1. Every imported task has exactly one issue, and no issue lacks a milestone or a priority.
2. For a milestone that is imported in full, the task count and the person-day total match the [Summary](#summary).
3. Every dependency points to an existing issue. Dependencies from M1 on M0 use task IDs, not epic IDs.
4. A cycle check runs across the whole backlog and finds no cycle.
5. No P0 task depends on a task of lower priority.
6. Every task marked for newcomers in this file carries `good first issue`.

### Keeping the two in step

- An ID is never reused. A dropped task keeps its ID and is closed as not planned.
- A new task takes the next free ID in the range of its epic.
- A change of scope, estimate or milestone is made in the issue and in this file in the same pull request. If it moves a date, the pull request also updates the [roadmap change log](../ROADMAP.md#roadmap-change-log).
- Pull requests name the task they implement: `Closes #<issue>` in the description and the `EXC-nnn` ID in the body.
