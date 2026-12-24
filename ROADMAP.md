# Roadmap

This is the public roadmap of Excubitor (working name), an open-source, self-hosted platform for on-call and incident management. It lists every milestone with its scope, exit criteria, target date and confidence, so that anyone can check progress against the plan.

## Current status

**Last updated: 2026-12-24. Status: design phase. There is no code, no public repository and no release yet.**

| Item | Value |
| --- | --- |
| Work starts | 2027-01-04, with 1 full-time engineer |
| Repository | `<org>/<repo>` (organization and repository name not decided) |
| Maintainers | (to be added) |
| Program size | 1,144.5 person-days in 407 tasks: M0 129.5, M1 406, M2-M6 609 |
| First public release | v0.1.0, the Opsgenie raw capture tool; target date 2027-03-03 |
| First runnable paging release | v0.2.0 alpha; target date 2028-08-15 with 1 engineer |
| License | Code: Apache-2.0. Docs: CC BY 4.0. Contributions: DCO 1.1, no CLA |

Three things to know before reading further:

- **One engineer cannot meet the Opsgenie deadline of 2027-04-05.** See [The Opsgenie deadline](#the-opsgenie-deadline).
- **With one engineer the alpha has a target date of 2028-08-15 and the beta 2029-10-09.** Confidence is low. Two or three engineers bring these dates forward; see [Staffing scenarios](#staffing-scenarios). Nobody has been hired yet.
- **An OpenSSF criticality score of 0.4 is a target, not the current state.** The project has no score today, and the plan does not forecast that it will reach 0.4. See [Project health targets](#project-health-targets).

The task list behind each milestone is in [docs/backlog.md](docs/backlog.md). The reasoning behind scope, technology and estimates is in [docs/implementation-analysis.md](docs/implementation-analysis.md).

## Principles

### Dates are targets, not commitments

Every date in this file is a target date computed from the backlog estimate plus a stated contingency. None is a promise. Each milestone has two dates:

- **Target date:** the first release train on or after the day the work is expected to finish, with 20% contingency for M0-M1c and 35% for M2-M6. Two points are exceptions: M0a has no release, so its date is the day the work finishes, and v0.1.0 ships outside the train schedule.
- **No-later-than date:** the same calculation with 40% contingency for M0-M1c. For M2-M6, non-code effort is raised to equal code effort, then 35% is added. This is also a target, not a commitment.

### How the dates are calculated

A script reads the person-day totals from the backlog and walks a working-day calendar. Its assumptions:

| Assumption | Value |
| --- | --- |
| Start | 2027-01-04. Monday to Friday only |
| Tet holiday | 5 working days a year; 2027-02-04 to 2027-02-10 in 2027, as announced (notice 11483/TB-BNV). Assumed for later years |
| Other public holidays | Modeled from the usual Vietnamese calendar. The announced days of 2027 are in [tools/release/holidays.txt](tools/release/holidays.txt); whether the dates on this page count the two new ones, 27 July and 24 November, was not checked |
| Release train | Every two weeks, on Tuesday, from 2027-02-02. A train that falls on a holiday moves to the next working day. No release when nothing changed |
| Capacity | 1 engineer = 1.0; 2 engineers = 1.7; 3 engineers = 2.25 |
| Deductions | Community support 10% before alpha and 20% after; release train operations 5%; leave and sickness 5%; maintenance 10% after beta |
| Effective factor | 0.8 before alpha; 0.7 from alpha to beta; 0.6 after beta |
| Release candidates | Alpha, beta and M1c each run a release candidate for at least 14 calendar days before the final release |
| Ordering | Milestones run one after another. The calculation does not schedule individual tasks |
| Community contributions | Not counted in any estimate |

There is no measured velocity yet. Velocity is measured after the first 6 weeks (EXC-009). If it differs from the assumption by more than 15%, the script is rerun and every date in this file changes.

**M2-M6 have no independent estimate.** No role has produced a bottom-up code estimate for these milestones, and the 609 person-days are a lower bound. Their dates are for ordering only. They are recalculated from measured velocity after beta (EXC-445) and at the start of each milestone (EXC-987).

### Confidence levels

| Level | Meaning |
| --- | --- |
| Medium | Bottom-up estimate with few external dependencies. Expected to land between the target date and the no-later-than date |
| Low | Bottom-up estimate, but no measured velocity and some conditions depend on outside people. May pass the no-later-than date |
| Very low | No bottom-up code estimate, or depends on many earlier milestones. Use for ordering only; it will be recalculated |

No milestone is rated high. From M0 onward the 2-engineer and 3-engineer columns are one level lower than the 1-engineer column, because those people do not exist yet.

### Update cadence

- This file is reviewed once a month. The "Last updated" date is refreshed even when nothing changes.
- Every date change goes through a pull request that edits this file, states the reason and adds a line to the [Roadmap change log](#roadmap-change-log).
- A milestone is reached at the first release train that meets all its exit criteria. Reaching or missing a milestone is recorded here in the same pull request as the release notes.
- A quarterly health report compares targets with measurements. It is published in the first week of the following quarter; the first one is due in the first week of April 2027.

### How to propose a change

1. Open an issue that names the milestone or task, what should change and why. Evidence helps: a real configuration, a measurement, a failed attempt.
2. Maintainers answer within 2 working days.
3. An accepted change becomes a pull request against this file, following [CONTRIBUTING.md](CONTRIBUTING.md). The change log records it.

Exit criteria can be made stricter by this route. Technical exit criteria are not lowered to hit a date; the date moves instead.

## Milestones

### Versions and labels

MINOR versions are tied to milestones, and PATCH versions are release trains. Version numbers do not depend on the staffing scenario.

| Milestone | Name | Version | Label | GitHub pre-release flag |
| --- | --- | --- | --- | --- |
| M0a | Repository foundation and signing chain | no release | | |
| M0x | Opsgenie raw capture tool | v0.1.0 | preview | yes |
| (part of M0) | Conversion to neutral JSON | v0.1.1 | preview | yes |
| M0 | Foundation | v0.1.x | preview | yes |
| M1a | Alpha | v0.2.0 | alpha: run in parallel as a trial; do not use as the only paging tool | yes |
| M1b | Beta | v0.3.0 | beta: run in parallel with your existing tool; not yet recommended as the only paging tool | yes |
| M1c | Full paging core | v0.4.0 | stable 0.x: usable in production in the Single profile, with a dead-man check and an independent fallback channel | no |
| M2 | Incident coordination | v0.5.0 | stable 0.x | no |
| M3 | Platform | v0.6.0; v1.0.0 when its conditions are met, not earlier than M3 | stable | no |
| M4 | Mobile | next MINOR | | no |
| M5 | Learning | next MINOR | | no |
| M6 | Extensions | next MINOR | | no |

In preview and alpha, any release train may contain breaking changes and carries an "Upgrading" section. From beta onward only MINOR versions may break. The stable 0.x label does not promise the SLO of the HA profile, a stable API or rolling upgrades.

v1.0.0 needs all of the following: the `/v1` API frozen; 6 consecutive releases upgraded without incident; a passing rolling-upgrade test; at least 2 maintainers; at least 3 public adopters; a completed security review and the OpenSSF Best Practices passing badge; and the reference SLO met for 30 consecutive days on the dogfood deployment.

### Milestone table, base scenario (1 engineer)

M0a, M0x and v0.1.1 are three points on the same chain inside M0. Their person-days are cumulative and are already part of the 129.5 person-days of M0.

| Milestone | Version | Scope | Key exit criteria | Person-days | Target date | No later than | Confidence |
| --- | --- | --- | --- | ---: | --- | --- | --- |
| M0a Repository foundation and signing chain | none; rehearsal on a test tag | Name, public repository, license files, DCO, `SECURITY.md`, branch rules, minimal CI, security scanning, signing chain | A release rehearsal produces a signed binary with checksum, SBOM and provenance that verifies on a clean machine | 19 (cumulative) | **2027-02-18** | 2027-02-25 | Medium |
| M0x Opsgenie raw capture tool | v0.1.0 | Save raw Opsgenie API responses to disk | Runs without PostgreSQL or a server; sends requests to no destination other than the Opsgenie API | 25 (cumulative) | **2027-03-03** | 2027-03-11 | Medium |
| Conversion step (part of M0) | v0.1.1 | Convert the raw capture to neutral JSON | Output validates against a schema; items that cannot be converted are listed | 36.5 (cumulative) | **2027-03-30** | 2027-04-13 | Medium |
| M0 Foundation | v0.1.x | Hot path ADRs and load spike, code skeleton, vertical slice from webhook to Telegram, test framework, governance documents | `curl` one alert and a message reaches Telegram; kill the process after the 202 and it still sends after restart | 129.5 | **2027-10-26** | 2027-12-07 | Medium |
| M1a Alpha | v0.2.0 | Telegram and email, CEL mapping and presets, single-layer schedule with overrides, full escalation policy, local accounts, API and `apply` from YAML. No web UI, no Slack, no importer | 1,000 events with one fingerprint through two replicas create 1 alert group and 1 page | 136.5 | **2028-08-15** | 2028-11-21 | Low |
| M1b Beta | v0.3.0 | Slack on par with Telegram, multi-layer schedules, full routing, silences, ntfy, Grafana OnCall importer, self-monitoring, audit records, upgrade and backup | 20 rounds of `kill -9` lose 0 alerts; two replicas show 0 duplicates and 0 losses in 100 consecutive runs | 168.5 | **2029-10-09** | 2030-03-26 | Low |
| M1c Full paging core | v0.4.0 | Web configuration, voice calls with keypress ack, OIDC sign-in, heartbeats, personal notification rules, published benchmark | All 13 quality gates pass; benchmark published and reproducible with one command | 101 | **2030-07-30** | 2031-03-11 | Very low |
| M2 Incident coordination | v0.5.0 | Incidents, roles, dedicated channels, workflows, alert storm protection, outgoing webhooks, Helm chart, demo environment | A simulated incident runs end to end without leaving chat, on Slack and on Telegram | 140 | **2031-11-04** | 2032-11-02 | Very low |
| M3 Platform | v0.6.0, then v1.0.0 | OIDC group mapping, RBAC with 4 roles, full audit log, hand-written Terraform provider, PagerDuty importer | Rebuild the whole configuration with Terraform, then `plan` returns no changes | 137 | **2033-01-25** | 2034-05-30 | Very low |
| M4 Mobile | next MINOR | Mobile app and push relay | A critical push rings on a real device in Do Not Disturb, on iOS and on Android | 121 | **2034-02-27** | 2035-12-11 | Very low; has prerequisites |
| M5 Learning | next MINOR | Status page, postmortems, action item sync, analytics | A postmortem is built from the timeline with no manual entry | 98.5 | **2035-01-09** | 2037-05-26 | Very low |
| M6 Extensions | next MINOR | Synthetic checks, SLOs, AI features | The network test with AI turned off passes | 112.5 | **2036-01-08** | 2038-09-28 | Very low |

Release candidates in the base scenario have these target dates: alpha 2028-08-01, beta 2029-09-25, M1c 2030-07-16.

With no contingency at all, one engineer would reach v0.1.0 on 2027-02-23, M0 on 2027-08-31, alpha on 2028-05-09, beta on 2029-04-24 and M1c on 2030-01-02. This is the lower bound, not a plan.

### Exit criteria

Exit criteria come in two kinds. **Technical** criteria are proven by the project itself, with a test or an artifact. **Adoption** criteria need outside people; each one has a fallback rule so that a milestone cannot hang forever. The task that proves each criterion is listed in [docs/backlog.md](docs/backlog.md).

#### M0a Repository foundation and signing chain

No release. Technical criteria:

- A direct push to `main` is rejected. A pull request without `Signed-off-by` is blocked by CI from the first pull request on.
- GitHub detects the SPDX identifier `Apache-2.0`. Private Vulnerability Reporting is on and a test report arrives. No personal email address is in the repository or in the pushed git history (EXC-010).
- The organization enforces 2FA. CodeQL, vulnerability scanning, secret scanning and Dependabot (with a 7-day wait after a new version) run on `main`.
- A release rehearsal on a test tag produces a binary, checksum, signature, SBOM and provenance. `cosign verify` and `gh attestation verify` both pass on a clean machine.
- The GitHub organization has a second owner. Fallback: without one, v0.1.0 still ships, `GOVERNANCE.md` says "(to be added)" and records the single-owner risk.

#### M0x Opsgenie raw capture tool (v0.1.0, preview)

Technical criteria:

- Runs without PostgreSQL and without installing a server. Saves the raw API responses for users, teams, schedules, escalations, integrations and the "who was on call when" history to a directory, with a manifest file.
- A short threat model is merged before the code is written (EXC-104). The API key is read from an environment variable and never logged. Output files are readable by the owner only. There is no flag to disable TLS verification. A test proves that no request goes anywhere except the Opsgenie API.
- Artifacts are signed as in M0a. The "Migrating from Opsgenie" page is published.

Adoption criteria: the tool has run against at least 1 real Opsgenie account (EXC-057), and one person outside the team has verified the signature. Fallback: with no real account by 2027-01-22, the release is labeled "experimental, not run against a real account"; with no outside verifier, the release notes say so.

#### Conversion step (v0.1.1, preview)

Part of M0, not a milestone of its own. Converts the raw capture into neutral JSON under an automatically validated schema and prints what could not be converted. Converting the on-call history comes in a later patch release.

#### M0 Foundation (v0.1.x, preview)

Technical criteria:

- The hot path ADRs, the PostgreSQL failure model ADR (EXC-099) and the M1 authentication ADR (EXC-100) are accepted. The write-path load spike has reproducible measurements that state the payload size.
- `curl` one alert and a message reaches Telegram. Kill the process after the 202, restart it, and the message is still sent.
- A sample test that fast-forwards the clock by 30 minutes runs in under 1 second. A sample two-replica test runs in CI.
- CI takes under 10 minutes on PostgreSQL 16 and 19. Lint blocks `time.Now()` outside the `clock` package and any query missing `organization_id`.
- `GOVERNANCE.md`, `CONTRIBUTING.md`, this roadmap and `TRADEMARKS.md` are merged. The threat model is merged.
- Migration fixtures in `testdata/` have passed an independent anonymization check and an automatic scanner in CI (EXC-052, EXC-053).
- The first month's criticality and Scorecard measurements are in `docs/metrics/`. Velocity for the first 6 weeks has been measured (EXC-009).

Adoption criteria: at least 3 partner teams have agreed in writing (EXC-051). Fallback: if that is not reached after 2 release trains, M0 closes with the real number, recorded in this file, and the adoption criteria of M1a are lowered to match.

#### M1a Alpha (v0.2.0, pre-release)

Technical criteria:

- End to end in CI: a real Alertmanager sends an alert and the message reaches a fake Telegram in under 10 seconds.
- 1,000 events with the same fingerprint, sent in parallel through two replicas, create 1 alert group, 1 page and a counter of 1,000.
- Kill the notifier while it is sending: the page still arrives within 90 seconds.
- Simulated-time tests: the right person at the right minute at every escalation step and every loop; an ack at any moment stops the escalation; a person with no usable channel is skipped to the next step.
- An ack in Telegram by a linked user cancels the waiting step within 5 seconds. An unlinked user is rejected and the state does not change.
- The "who is on call" API is correct for 40 hand-written DST cases, with a second cross-check.
- A test walks the whole OpenAPI spec: no admin endpoint returns 2xx without authentication. A database dump contains no raw token or secret.
- A minimal upgrade test passes from the release candidate onward (EXC-271).
- On a clean machine, `init` then `up` reaches a test page within 15 minutes.

Adoption criteria: 3 partner teams run the release candidate for 2 weeks next to their existing tool; 3 people complete the quickstart for the first time; 15 issues labeled `good first issue` are open. Fallback: if that is not reached 2 release trains after the release candidate, v0.2.0 ships and the release notes state the real numbers.

#### M1b Beta (v0.3.0, pre-release)

Technical criteria:

- Quality gates 1-6 pass, including at least 90% coverage of the core packages. Two replicas: 0 duplicates and 0 losses in 100 consecutive runs.
- Chaos: 20 rounds of `kill -9`, 0 alerts lost, duplicates not above the number of in-flight requests. The number is published.
- The ChatOps parity suite passes on Slack and on Telegram. A weekly smoke test against real Telegram and real Slack passes.
- Grafana OnCall importer: every fixture imports without error; a 30-day schedule matches the source data 100%; whatever cannot be imported is listed. The importer for Opsgenie JSON is a Should and does not block beta.
- An upgrade from the previous release with sample data succeeds. The N-1 binary runs correctly on schema N. Two replicas starting at the same time 50 times do not break the migration.
- Stop the engine or the notifier: the outgoing ping stops within 90 seconds. Stop PostgreSQL: ingest returns 503 and the break-glass message arrives within 90 seconds. A missing dead-man configuration raises a warning in four places that need no web UI.
- SLIs 1-5 are measured on the release candidate. Alert rules have tests. The error budget policy is written.
- API tokens have scopes and expiry. The per-integration byte quota has a test.
- The security checklist is complete. No known vulnerability of high severity or above.
- A restore drill has passed and is recorded. The first 8 runbooks have been exercised. The production-ready checklist has been run (EXC-287, EXC-418).

Adoption criteria: a second person has review rights in `CODEOWNERS`, has cut one release train alone and has reviewed the 5 sensitive packages; the branch rule requires 1 approval (EXC-442, EXC-443, EXC-449). 2 teams run the beta release candidate for 14 days. Fallback: if there is no second person after 2 release trains, beta ships with the note "no independent review yet", and M1c may not use the word "production" until there is one. With fewer than 2 teams, beta ships and states the real number.

#### M1c Full paging core (v0.4.0, stable 0.x)

Technical criteria:

- One full path from alert to person can be configured in the web UI without calling the API by hand.
- A keypress ack during a voice call cancels the waiting step within 5 seconds. A forged webhook is rejected.
- OIDC links accounts by (`iss`, `sub`), never by email, and passes the negative test suite and the SSRF-safe client.
- All 13 quality gates pass, including a smoke test against a real voice provider. The benchmark is published for the S and M capacity profiles and can be rerun with one command. The README replaces "design target" with measured numbers. If the 1 vCPU, 512 MB job fails, the published figure is corrected in the same pull request.
- A 72-hour soak shows no monotonic memory growth. 20 rounds of database disconnect chaos pass.
- The dogfood deployment in the Single profile runs for 7 consecutive days and its SLO page shows real measurements.

Adoption criteria: on a release candidate that has already passed benchmark, soak and database chaos, 3 teams use it as their main paging tool for 14 days, keep a dead-man check and an independent fallback channel, and miss no page. The independent review (EXC-449) is done. Fallback: with fewer than 3 teams after 2 release trains, it ships with the real number, with at least 1 team. Without the independent review, v0.4.0 keeps the pre-release flag and the beta label.

#### M2 Incident coordination (v0.5.0)

Technical criteria: an end-to-end test runs a simulated incident without leaving chat, on Slack and on Telegram (EXC-624). 200 alert groups in 5 minutes create at most 11 pages (EXC-655, EXC-656). Outgoing webhooks are HMAC-signed and go through the SSRF-safe client (EXC-666). A failing workflow does not block a state change in 100 iterations (EXC-641). `helm install` works on kind (EXC-675).

Adoption criteria: UAT with partner teams (EXC-688). Fallback: with too few teams after 2 release trains, it ships and states the real number.

#### M3 Platform (v0.6.0, then v1.0.0)

Technical criteria: the whole configuration is rebuilt with Terraform and `plan` then returns no changes, on Terraform and on OpenTofu (EXC-742, EXC-743). The RBAC matrix generated from OpenAPI passes on 100% of endpoints (EXC-712). OIDC group mapping has tests and the M1c negative suite still passes (EXC-702). The audit hash-chain check detects a modified record (EXC-730). The OpenSSF Best Practices passing badge is earned (EXC-779).

#### M4 Mobile

Prerequisites: at least 2 maintainers, and a named owner who pays for the Apple account, the Google account and the relay host (EXC-800). M4 does not start without them.

Technical criteria: a critical push rings on a real device in Do Not Disturb, on iOS and on Android (EXC-805, EXC-808). `TestRelayCannotDecrypt` passes (EXC-822). With the relay turned off, the next channel receives the page within 60 seconds (EXC-823, EXC-837).

#### M5 Learning

Technical criteria: a postmortem is built from the timeline with no manual entry (EXC-865). `TestStatusPageSurvivesOutage` passes (EXC-851, EXC-854). MTTA and MTTR can be reproduced with one query (EXC-880, EXC-883).

#### M6 Extensions

Required: the network test with AI turned off passes (EXC-935), and the closing release passes the production-ready checklist (EXC-986).

Per feature, only if the feature is delivered: for SLOs, burn-rate alerts run on a real SLO for 30 days (EXC-919); for synthetic checks, a check aimed at a metadata address is blocked (EXC-901); for AI features, the prompt injection suite passes (EXC-936). A feature that is not delivered is named in the release notes and the milestone still closes.

## Staffing scenarios

The base scenario is 1 full-time engineer from 2027-01-04. The other two columns assume the second and third engineers start on **2027-04-05**. That is an assumption: nobody has been hired. All three columns are identical until that date.

| Milestone | Version | 1 engineer: target | 1 engineer: no later than | 2 engineers: target | 2 engineers: no later than | 3 engineers: target | 3 engineers: no later than | Confidence (1 / 2 / 3 engineers) |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| M0a | no release | 2027-02-18 | 2027-02-25 | 2027-02-18 | 2027-02-25 | 2027-02-18 | 2027-02-25 | Medium / Medium / Medium |
| M0x | v0.1.0 | 2027-03-03 | 2027-03-11 | 2027-03-03 | 2027-03-11 | 2027-03-03 | 2027-03-11 | Medium / Medium / Medium |
| Conversion | v0.1.1 | 2027-03-30 | 2027-04-13 | 2027-03-30 | 2027-04-13 | 2027-03-30 | 2027-04-13 | Medium / Medium / Medium |
| M0 | v0.1.x | 2027-10-26 | 2027-12-07 | 2027-08-03 | 2027-08-31 | 2027-07-06 | 2027-08-03 | Medium / Low / Low |
| M1a | v0.2.0 | 2028-08-15 | 2028-11-21 | 2028-02-01 | 2028-03-28 | 2027-11-23 | 2028-01-04 | Low / Very low / Very low |
| M1b | v0.3.0 | 2029-10-09 | 2030-03-26 | 2028-10-10 | 2029-01-02 | 2028-06-06 | 2028-08-15 | Low / Very low / Very low |
| M1c | v0.4.0 | 2030-07-30 | 2031-03-11 | 2029-03-27 | 2029-07-31 | 2028-10-10 | 2029-01-02 | Very low / Very low / Very low |
| M2 | v0.5.0 | 2031-11-04 | 2032-11-02 | 2029-12-18 | 2030-07-30 | 2029-04-24 | 2029-10-09 | Very low / Very low / Very low |
| M3 | v0.6.0 | 2033-01-25 | 2034-05-30 | 2030-09-10 | 2031-06-17 | 2029-11-06 | 2030-06-18 | Very low / Very low / Very low |
| M4 | next MINOR | 2034-02-27 | 2035-12-11 | 2031-04-22 | 2032-05-18 | 2030-05-07 | 2031-02-25 | Very low / Very low / Very low |
| M5 | next MINOR | 2035-01-09 | 2037-05-26 | 2031-11-04 | 2033-03-22 | 2030-09-24 | 2031-10-07 | Very low / Very low / Very low |
| M6 | next MINOR | 2036-01-08 | 2038-09-28 | 2032-06-15 | 2034-01-10 | 2031-03-11 | 2032-05-18 | Very low / Very low / Very low |

Release candidate target dates:

| Milestone | 1 engineer | 2 engineers | 3 engineers |
| --- | --- | --- | --- |
| M1a | 2028-08-01 | 2028-01-18 | 2027-11-09 |
| M1b | 2029-09-25 | 2028-09-26 | 2028-05-23 |
| M1c | 2030-07-16 | 2029-03-13 | 2028-09-26 |

The dates move with the day the extra engineers start:

| Extra engineers start | Alpha, 2 engineers | Alpha, 3 engineers | Beta, 2 engineers | Beta, 3 engineers |
| --- | --- | --- | --- | --- |
| 2027-04-05 (assumed) | 2028-02-01 | 2027-11-23 | 2028-10-10 | 2028-06-06 |
| 2027-07-05 | 2028-03-14 | 2028-01-04 | 2028-11-07 | 2028-07-18 |
| 2027-10-04 | 2028-04-11 | 2028-02-29 | 2028-12-19 | 2028-09-12 |

One mixed case was also calculated: 2 engineers until beta, then 1 engineer. Its target dates are alpha 2028-02-01, beta 2028-10-10, M1c 2029-07-17, M2 2030-10-22, M3 2032-01-13, M4 2033-02-22, M5 2033-12-27 and M6 2034-12-26.

The decision on which scenario the project runs under is open; it is due by 2027-01-05. Until it is made and people have actually started, read the 1-engineer column.

## Gantt chart

The chart shows target dates only. Each bar ends on the milestone's target date and the next bar starts there. The no-later-than dates are in the tables above.

```mermaid
gantt
    title Target dates by staffing scenario
    dateFormat YYYY-MM-DD
    axisFormat %Y
    todayMarker off

    section Before the Opsgenie deadline
    M0a repository and signing chain        :m0a, 2027-01-04, 2027-02-18
    M0x v0.1.0 raw capture tool             :m0x, 2027-02-18, 2027-03-03
    v0.1.1 conversion step                  :cnv, 2027-03-03, 2027-03-30
    Opsgenie deadline 2027-04-05            :milestone, crit, ops, 2027-04-05, 0d

    section 1 engineer (base)
    M0 Foundation v0.1.x                    :a0, 2027-01-04, 2027-10-26
    M1a Alpha v0.2.0                        :a1, 2027-10-26, 2028-08-15
    M1b Beta v0.3.0                         :a2, 2028-08-15, 2029-10-09
    M1c Full paging core v0.4.0             :a3, 2029-10-09, 2030-07-30
    M2 Incident coordination v0.5.0         :a4, 2030-07-30, 2031-11-04
    M3 Platform v0.6.0                      :a5, 2031-11-04, 2033-01-25
    M4 Mobile                               :a6, 2033-01-25, 2034-02-27
    M5 Learning                             :a7, 2034-02-27, 2035-01-09
    M6 Extensions                           :a8, 2035-01-09, 2036-01-08

    section 2 engineers (assumed from 2027-04-05)
    M0 Foundation v0.1.x                    :b0, 2027-01-04, 2027-08-03
    M1a Alpha v0.2.0                        :b1, 2027-08-03, 2028-02-01
    M1b Beta v0.3.0                         :b2, 2028-02-01, 2028-10-10
    M1c Full paging core v0.4.0             :b3, 2028-10-10, 2029-03-27
    M2 Incident coordination v0.5.0         :b4, 2029-03-27, 2029-12-18
    M3 Platform v0.6.0                      :b5, 2029-12-18, 2030-09-10
    M4 Mobile                               :b6, 2030-09-10, 2031-04-22
    M5 Learning                             :b7, 2031-04-22, 2031-11-04
    M6 Extensions                           :b8, 2031-11-04, 2032-06-15

    section 3 engineers (assumed from 2027-04-05)
    M0 Foundation v0.1.x                    :c0, 2027-01-04, 2027-07-06
    M1a Alpha v0.2.0                        :c1, 2027-07-06, 2027-11-23
    M1b Beta v0.3.0                         :c2, 2027-11-23, 2028-06-06
    M1c Full paging core v0.4.0             :c3, 2028-06-06, 2028-10-10
    M2 Incident coordination v0.5.0         :c4, 2028-10-10, 2029-04-24
    M3 Platform v0.6.0                      :c5, 2029-04-24, 2029-11-06
    M4 Mobile                               :c6, 2029-11-06, 2030-05-07
    M5 Learning                             :c7, 2030-05-07, 2030-09-24
    M6 Extensions                           :c8, 2030-09-24, 2031-03-11
```

## The Opsgenie deadline

**Excubitor will not replace Opsgenie before 2027-04-05, under any staffing scenario.** The vendor's end-of-service page gives that date: https://www.atlassian.com/licensing/opsgenie . Whether the API stops on the same day is not verified.

The numbers:

- From 2027-01-04 to 2027-04-02 there are 60 working days, after 5 Tet days.
- M0 alone needs 129.5 person-days and contains no paging feature.
- The alpha arrives about 16 months after the deadline with 1 engineer, 10 months with 2 and 8 months with 3. The beta arrives about 30, 18 and 14 months after it.

If you run Opsgenie today, plan your move to another tool now. Do not wait for this project.

What the project aims to ship before the deadline:

| Deliverable | Version | Target date | No later than | Relation to the deadline |
| --- | --- | --- | --- | --- |
| "Migrating from Opsgenie" page, including how to save your data without any tool from this project | none | by 2027-01-15 | | Before |
| Raw capture tool: saves your users, teams, schedules, escalations, integrations and on-call history to disk | v0.1.0 | 2027-03-03 | 2027-03-11 | 33 calendar days and 22 working days before; two bug-fix trains remain (2027-03-16, 2027-03-30) |
| Conversion step: turns the raw capture into neutral JSON; runs offline | v0.1.1 | 2027-03-30 | 2027-04-13 | The no-later-than date is after the deadline. That is acceptable because this step calls no API |

These are target dates, not commitments. The only thing with a hard deadline is getting your data out while the API still answers. The raw capture tool does exactly that and nothing more. If it slips past the deadline, it is useless to anyone who has not saved their data another way, which is why the migration page documents a tool-free method first.

Later, the beta includes an importer for Grafana OnCall (Must) and an importer for the neutral Opsgenie JSON (Should, does not block beta).

## Community work in parallel

These items are not in the estimates and have no dates. Each opens once the interface it depends on is stable.

| Work | Opens after |
| --- | --- |
| Alert source presets (CloudWatch, Datadog, Zabbix, Sentry): one CEL file and one golden test | M1a |
| New notifiers (Gotify, webhook, other channels), through the shared contract tests | M1a |
| iCal export, CLI commands, benchmark scenarios, example Alertmanager and Grafana configurations | M1a |
| Per-object mappers for the Grafana OnCall importer; PagerDuty importer | M1b |
| Helm chart | M1b |
| Simple CRUD screens in the web UI; a Vietnamese translation of the UI | M1c |
| A second SMS or voice provider | M1c |
| Alerts by email; Microsoft Teams | M2 |

The packages `escalation`, `schedule`, the queue, migrations and `auth` are not open to first-time contributors. They need maintainer review and are protected by `CODEOWNERS`.

## Not on the roadmap

These items have no task and no date. Proposing one follows [How to propose a change](#how-to-propose-a-change).

| Item | Reason |
| --- | --- |
| A commercial edition or directory for SSO, RBAC, audit log or Terraform | These features are always part of the Apache-2.0 code. No task splits them out |
| Multi-tenancy in one deployment | One organization per deployment until 1.0 |
| SAML and LDAP in the core | Handled by putting Dex or Keycloak in front |
| NATS JetStream or another broker as a scaling path | Removed. A broker is reconsidered only if the published benchmark shows a gap after roles and PostgreSQL have been split |
| A disk buffer for ingest | It would create a second place that holds state outside PostgreSQL. When PostgreSQL is down, ingest returns 503 with `Retry-After` |
| Generating the Terraform provider and CLI from the OpenAPI spec | Replaced by a hand-written provider and CLI |
| Synthetic checks from multiple regions | Checks run from one point, the deployment itself |
| Pay calculation in the on-call compensation report | The report covers on-call hours and page counts only |
| Collecting metrics, logs or traces | Excubitor receives alerts from monitoring tools; it does not replace them |
| A replacement for Opsgenie before 2027-04-05 | See [The Opsgenie deadline](#the-opsgenie-deadline) |

## Project health targets

Project health is measured, published and compared with targets every quarter. The method, formula and sources are in [docs/openssf.md](docs/openssf.md).

### OpenSSF criticality score

**A score of 0.4 is a target. It has not been reached and may never be.** Today there is no public repository and no score.

- The public infrastructure that published official scores stopped in May 2026 (https://github.com/ossf/criticality_score/issues/833). The project runs the tool itself every month and publishes the result with the raw signals in `docs/metrics/`.
- The measure is `go_tool`, the score as the current tool computes it. It is stricter than the published formula; both are reported.
- A single engineer working alone has a ceiling of 0.32, even after 10 years.
- **With base staffing (1 engineer) the plan sets no date for 0.4.** At the low community level of the research, the score is 0.287 at month 12, 0.334 at month 24 and 0.355 at month 36. It does not reach 0.4.
- **Conditional target: `go_tool` at or above 0.4 by the end of Q1 2029**, the fourth quarter after alpha. With 3 engineers and the same signal table, the matching quarter is Q4 2028.

The conditional target holds only if all of these are true:

| Condition | Level needed | In the project's control |
| --- | --- | --- |
| Full-time engineers | At least 2, from 2027-04-05 | Depends on an open staffing decision |
| Maintainers with review rights | At least 2, before beta | Partly; they must be recruited from contributors or partners |
| Alpha reached | Target date 2028-02-01 (2-engineer scenario) | Partly |
| Contributors, organizations and mentions | Grow as in the table below | No |
| Distribution paths contain `<org>/<repo>` | Before the first code commit | Yes, once the name is decided |

Quarterly targets are tied to the number of quarters after alpha, not to calendar dates. If alpha slips, the whole table slips with it.

| End of quarter | Quarters after alpha | Contributors | Organizations | Mentions | `go_tool` target (2 engineers, conditional) | `go_tool` tracking (1 engineer, moderate community; not a target) |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Q1 2027 | 0 | 1 | 1 | 0 | 0.191 | 0.191 |
| Q2 2027 | 0 | 2 | 1 | 1 | 0.247 | 0.236 |
| Q3 2027 | 0 | 3 | 1 | 1 | 0.276 | 0.266 |
| Q4 2027 | 0 | 3 | 1 | 1 | 0.290 | 0.279 |
| Q1 2028 | 0 | 3 | 1 | 1 | 0.299 | 0.287 |
| Q2 2028 | 1 | 8 | 2 | 3 | 0.347 | 0.291 |
| Q3 2028 | 2 | 14 | 3 | 8 | 0.384 | 0.294 |
| Q4 2028 | 3 | 20 | 3 | 15 | 0.403 | 0.309 |
| Q1 2029 | 4 | 25 | 4 | 25 | 0.426 | 0.320 |
| Q2 2029 | 5 | 30 | 4 | 35 | 0.436 | 0.345 |
| Q3 2029 | 6 | 35 | 4 | 45 | 0.445 | 0.356 |
| Q4 2029 | 7 | 40 | 5 | 60 | 0.461 | 0.367 |
| Q1 2030 | 8 | 45 | 5 | 80 | 0.469 | 0.373 |

The contributor, organization and mention columns belong to the 2-engineer scenario. Q4 2028 reaches 0.403, which is too close to the threshold to announce, so the target quarter is Q1 2029. The tracking column is more optimistic than the research's low level and is not a published target.

Three things are not verified and can move these numbers:

- Whether the tool's collector counts releases that carry the pre-release flag (EXC-112). If it does not, the conditional target moves to about Q1 2030. The project keeps the pre-release flag either way, because it is the honest label.
- Whether the current tool really scores the three issue signals as 0, which is an inference from its source code (EXC-146).
- Which program sets the 0.4 threshold and whether it accepts self-run scores.

The project does not inflate signals: no empty releases, no pull requests split to raise counts, no target for the number of commits or pull requests.

### Other health targets

| Target | Level | When |
| --- | --- | --- |
| Monthly criticality and Scorecard measurement, published with raw signals | One new result file a month in `docs/metrics/` | From M0 |
| Quarterly report comparing targets with measurements | Published in the first week of the next quarter | First report: first week of April 2027 |
| First response on issues | Within 2 working days | Once the repository is public |
| Response to vulnerability reports | Within 14 days, through GitHub Private Vulnerability Reporting | Once the repository is public |
| Second owner of the GitHub organization | 1 person besides the lead | Before v0.1.0 |
| Maintainers with review rights | At least 2; branch rule raised to 1 approval | Before beta |
| Open `good first issue` items | 15 | At alpha |
| Build provenance | SLSA Build L2, with cosign signatures and attestations | From the first release |
| OpenSSF Best Practices badge | Passing | M3 |
| Public adopters | At least 3 | Before v1.0.0 |

Scorecard results are published per check, as measured. With one maintainer and 0 required approvals, the Code-Review check is expected to be low and the Maintained check is 0 for the first 90 days.

## Roadmap change log

Every change to a date, a scope or an exit criterion is recorded here, newest last.

| Date | Change | Reason |
| --- | --- | --- |
| 2026-12-24 | First publication | |

## Related documents

| Document | Contents |
| --- | --- |
| [README.md](README.md) | What the project is and its current status |
| [docs/backlog.md](docs/backlog.md) | The task list behind each milestone, with task IDs, estimates and dependencies |
| [docs/implementation-analysis.md](docs/implementation-analysis.md) | Requirements, technology choices, design corrections, risks and open decisions |
| [docs/openssf.md](docs/openssf.md) | How the criticality score and Scorecard are measured, and the plan for each signal |
| [CONTRIBUTING.md](CONTRIBUTING.md) | How to send a change |
