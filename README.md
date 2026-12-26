# Excubitor

An open-source, self-hosted platform covering the full lifecycle of a production incident: detection, paging the on-call responder, coordinating the response, and learning from it. One Go binary, with PostgreSQL as the only required dependency.

![Excubitor at a glance](docs/diagrams/overview.svg)

> **Status: design phase.** There is no release yet, and nothing that can page a person reliably. Two things exist in code: the Opsgenie export tool ([capture](docs/opsgenie/capture.md), [convert](docs/opsgenie/convert.md)), and a first server that forwards every alert to one Telegram chat ([run it](docs/running.md)). The repository holds design documents, the [roadmap](ROADMAP.md) and the [backlog](docs/backlog.md). The first planned release is v0.1.0, an Opsgenie raw capture tool, target date 2027-03-03; it has no paging feature. Excubitor is a working name.

> **Note on design and technology.** The architecture, technology choices and milestone scope on this page follow [docs/implementation-analysis.md](docs/implementation-analysis.md) and the [architecture decision records](docs/adr/README.md). Every ADR except the license has status Proposed, and the analysis is pending the project owner's confirmation. Only the license terms are decided: Apache-2.0 for code, CC BY 4.0 for documentation, DCO 1.1 for contributions, no CLA.

## Vision

The tool that wakes people up should be the most dependable and the most boring piece of infrastructure a team runs. It should be small enough to understand, open enough to trust, and honest enough to prove its own claims.

- **Paging that anyone can verify.** Every reliability figure is published with the command that reproduces it. A claim without a test is treated as a bug.
- **A pager that needs almost nothing.** One Go binary and PostgreSQL. No message broker, no cache, no second database.
- **One place for the whole incident.** The same system receives the alert, pages the responder, coordinates the response and helps the team learn from it.
- **Open for good.** Apache-2.0, no CLA, and no feature held back for a paid edition. Sign-in with OIDC, access control, the audit log and Terraform are part of the open-source project.
- **Works with what you already run.** Alerts come in through presets and protocols that tools already speak, so the system fits into an existing monitoring stack instead of replacing it.

This is the direction, not the current state. The [roadmap](ROADMAP.md) says what is planned and when; [design highlights](docs/design-highlights.md) shows how each claim will be checked.

## Why this project exists

Anyone who wants to self-host an on-call system today has to pick two of three: full-featured, light to operate, and truly open.

- **Grafana OnCall OSS** was archived on 24 March 2026; **Netflix Dispatch** was archived in September 2025.
- **Opsgenie** shuts down for good on 5 April 2027.
- **GoAlert** is light (one binary, PostgreSQL) but only does paging.
- **OneUptime** is full-featured but needs PostgreSQL, ClickHouse and Valkey, and recommends 16 GB of RAM.
- Commercial services (PagerDuty, incident.io, Rootly, Better Stack) are SaaS only, with list prices of USD 20–45 per user per month.

Excubitor aims at the intersection of all three. The full argument: [Why Excubitor](why-excubitor.md). The design in pictures: [Design highlights](docs/design-highlights.md).

## Problems it is designed to solve

Each row is a pain that teams report with on-call today, the answer in this design, and the milestone where it is first planned. Nothing here is built yet.

**For the on-call engineer**

| Pain | Design answer | Milestone |
| --- | --- | --- |
| Woken by the same problem many times | Dedup by fingerprint; grouping, silences and maintenance windows; storm protection that folds a flood into one page | M1a, M1b, M2 |
| Has to open a laptop to acknowledge | Ack, resolve and snooze in the chat message where the page arrives: Telegram first, then Slack | M1a, M1b |
| Not sure who is on call, especially around daylight saving changes | An API that answers who is on call at any instant in the next 90 days, tested against 40 hand-checked time zone cases | M1a |
| Swapping a shift means messaging people and editing a calendar by hand | Overrides, then shift swaps requested and accepted in chat; iCal feed for personal calendars | M1a, M1c |
| The page says something is wrong but not where to look | Runbook attached to the service and pinned in the incident channel; label-based context links are proposed | M2 |

**For the people who operate it**

| Pain | Design answer | Milestone |
| --- | --- | --- |
| The on-call tool is itself a distributed system to keep alive | One binary, PostgreSQL as the only required dependency, installed with two commands | M1a |
| Nobody notices that paging is broken until an incident is missed | A synthetic alert crosses the whole path every 30 seconds and pings an external dead-man check | M1b |
| A cron job or backup dies silently | Heartbeats: a job that stops reporting raises an alert | M1c |
| Configuration drifts because it lives in a web form | Configuration applied from YAML with a preview; Terraform provider | M1a, M3 |
| Upgrades are risky | Migrations run as a separate step and follow expand and contract, so a rolling upgrade keeps paging | M1a |

**For monitoring and observability teams**

| Pain | Design answer | Milestone |
| --- | --- | --- |
| Many tools, each with its own alert format | One normalized alert and four ways in: presets, a PagerDuty-compatible endpoint, built-in transports, external adapters | M1a, M1c |
| A new source means waiting for a vendor release | A source is one CEL file and one recorded payload; a user can also define a mapping per integration | M1a |
| A routing change might silently stop pages | A preview that says who a given alert would page before the rule is saved | M1b |
| A payload that does not match is lost without a trace | It is stored and reported to the integration owner; every alert has a route | M1a |

**For the business and engineering leadership**

| Pain | Design answer | Milestone |
| --- | --- | --- |
| Per-user pricing, and administration features only in a higher tier | Apache-2.0; OIDC, access control, audit log and Terraform in the open-source project | M1c, M3 |
| A vendor shuts a product down or archives a project | Self-hosted, data in your own PostgreSQL, importers from Grafana OnCall, Opsgenie and PagerDuty | M1b, M3 |
| No view of how much on-call load each person carries | MTTA, MTTR, pages per person, and an on-call hours report for compensation | M5 |
| Customers learn about an outage from social media | Public and internal status pages updated from the incident | M5 |
| The same incident happens again | Postmortem drafted from the timeline; action items synced with Jira, GitHub and Linear | M5 |

## Differentiators

| | What Excubitor aims for | Existing systems |
| --- | --- | --- |
| Scope and footprint | Paging, coordination, status page and postmortems on 1 vCPU and 512 MB of RAM | GoAlert only does paging; OneUptime needs at least 8 GB of RAM |
| Telegram | Ack, resolve, snooze, shift swap, declare an incident; one topic per incident | Most only send one-way messages or have no support |
| Paging reliability | The alert-to-page path is isolated; if web, analytics or AI fail, people still get paged | A design commitment of Excubitor; no comparison with others is possible yet |
| Administration features | OIDC, RBAC, audit log and Terraform in the open-source edition | Usually in a higher tier or the Enterprise edition |
| Configuration | API-first; the Terraform provider and CLI are hand-written on a Go client generated from the OpenAPI spec | GoAlert only has a community provider; Keep has none |
| Migration | Grafana OnCall importer at beta (Must); import from saved Opsgenie JSON (Should); PagerDuty importer at M3 (Should) | Regen has this too; the other systems do not mention it |

The cells in the middle column are design targets, not yet built or benchmarked. The detailed comparison with sources: [Excubitor: clarified requirements and differentiators](requirements-and-differentiators.md).

## Features

Six feature groups following the incident lifecycle. The tag in parentheses is the milestone where the feature is first planned; scope and target dates are in the [roadmap](ROADMAP.md).

**Signals.** Receive alerts by webhook from Alertmanager, Grafana or any other source (M1a). Each source is a mapping template, with no rebuild needed (M1a). Dedup by fingerprint (M1a); grouping, silences and maintenance windows (M1b); heartbeats for jobs that die silently (M1c). Alert storm protection (M2).

**Dispatch.** Rotating on-call schedules with time zones and overrides: one layer (M1a), multiple layers (M1b), shift swaps (M1c). Multi-step escalation with repeats (M1a); routing by label, severity and working hours (M1b). Notifications by Telegram and email (M1a), Slack and ntfy (M1b), voice call and SMS (M1c); mobile app (M4).

**Incident coordination.** Declare an incident from an alert, from chat or from the web; assign the incident commander, comms lead and scribe roles (M2). Automatically created Slack channel or Telegram topic, automatically recorded timeline (M2). Runbooks, workflows, periodic update reminders (M2). Public and internal status pages (M5).

**Learning.** Postmortems generated from the timeline; action items synced with Jira, GitHub and Linear (M5). MTTA, MTTR, on-call load per person, on-call compensation reports (M5). SLOs and burn-rate alerts (M6).

**AI.** Incident summaries, similar-incident suggestions, postmortem drafts (M6). Off by default; the operator chooses the model.

**Platform.** REST API described with OpenAPI, local accounts and configuration from YAML (M1a). Audit records and the Grafana OnCall importer (M1b). OIDC sign-in and web configuration (M1c). Helm chart (M2). Team-based RBAC, full audit log, Terraform provider, PagerDuty importer (M3).

A description of each feature: [system analysis](system-analysis.md#detailed-feature-descriptions).

## Integrations

Excubitor does not ship one connector per tool. Every alert becomes the same normalized alert and takes the same path, and a source is added as data or reached through a protocol that tools already speak.

![Integration model: four ways in, one normalized alert](docs/diagrams/integration-model.svg)

- **Presets over the webhook.** One CEL file and one recorded payload per source. Generic webhook, Alertmanager and Grafana come first (M1a).
- **Compatibility endpoint.** Tools that can send to PagerDuty Events API v2 are repointed by changing a URL and a key (M1c).
- **Built-in transports.** Heartbeats (M1c), email (M3), synthetic checks (M6).
- **External adapters.** For sources that need polling or a cloud SDK; proposed, not yet planned.

The catalog with the status of every source, channel and data target: [docs/integrations.md](docs/integrations.md). The decision behind it: [ADR-0032](docs/adr/0032-alert-source-integration-model.md).

## Architecture

One binary that starts in a given role. A small deployment runs all four roles in one process; a large deployment splits the roles and scales them horizontally.

![Architecture diagram: four roles and the PostgreSQL queues](docs/diagrams/architecture.svg)

- **Write first, process later.** Ingest only authenticates and writes, so it keeps up during an alert storm.
- **The queue lives in Postgres.** The hot path queues are domain tables in PostgreSQL (inbox, timer, outbox); River handles background work only.
- **No leader is needed for correctness.** A timer table is scanned every second and rows are claimed with `FOR UPDATE SKIP LOCKED`; if a replica dies, another one picks up the timer on the next scan.
- **Everything off the hot path is kept away from paging.** Each role has its own connection pool and statement timeout, so a slow query or a failure there does not block paging.

## Tech stack

| Component | Choice |
| --- | --- |
| Backend | Go |
| Database | PostgreSQL 16 or later |
| Queues | Hot path: domain tables; background jobs: River |
| Database access | pgx and sqlc |
| API | chi and oapi-codegen, OpenAPI 3.1 |
| Mapping templates | CEL (`cel.dev/cel-go`) |
| Web | React, TypeScript, Vite, TanStack Query, shadcn/ui |
| Mobile | Flutter (not final) |
| Packaging | Docker image and Compose (M1a); Helm chart (M2) |

## Roadmap

The backlog holds 407 tasks and 1,144.5 person-days; M0 and M1 are 535.5 person-days. With 1 full-time engineer from 2027-01-04 the target dates are v0.1.0 on 2027-03-03 with medium confidence, and alpha (v0.2.0) on 2028-08-15 and beta (v0.3.0) on 2029-10-09, both with low confidence. These are target dates, not commitments. Proposed in [docs/implementation-analysis.md](docs/implementation-analysis.md), pending the project owner's confirmation: the project does not aim to replace Opsgenie before its shutdown on 2027-04-05; only the raw capture tool is targeted before that date.

The table is a summary of the base scenario (1 engineer). Scope, exit criteria, no-later-than dates and the 2-engineer and 3-engineer scenarios are in [ROADMAP.md](ROADMAP.md#milestone-table-base-scenario-1-engineer); the tasks behind each milestone are in [docs/backlog.md](docs/backlog.md).

| Milestone | Name | Version | Target date | Confidence |
| --- | --- | --- | --- | --- |
| M0x | Opsgenie raw capture tool (inside M0) | v0.1.0 | 2027-03-03 | Medium |
| M0 | Foundation | v0.1.x | 2027-10-26 | Medium |
| M1a | Alpha | v0.2.0 | 2028-08-15 | Low |
| M1b | Beta | v0.3.0 | 2029-10-09 | Low |
| M1c | Full paging core | v0.4.0 | 2030-07-30 | Very low |
| M2 | Incident coordination | v0.5.0 | 2031-11-04 | Very low |
| M3 | Platform | v0.6.0, then v1.0.0 | 2033-01-25 | Very low |
| M4 | Mobile | next MINOR | 2034-02-27 | Very low; has prerequisites |
| M5 | Learning | next MINOR | 2035-01-09 | Very low |
| M6 | Extensions | next MINOR | 2036-01-08 | Very low |

M2 to M6 have no independent estimate; their dates are for ordering only and will be recalculated.

## What does not exist yet

- There is no paging product yet, only a first server that forwards alerts to one Telegram chat; every comparison above sets a plan against real products.
- The performance figures (512 MB of RAM, p99 under 10 seconds, 500 alerts per second) are design targets and have not been benchmarked.
- Undecided: the project name and how the project will be sustained. Proposed in [docs/implementation-analysis.md](docs/implementation-analysis.md), pending the project owner's confirmation: one organization per installation until 1.0.
- An OpenSSF criticality score of 0.4 is a target, not the current state; the first measurement, of December 2026, is 0.127. See [docs/openssf.md](docs/openssf.md).

## Contributing

The project is at the stage where one good comment changes more than a thousand lines of code will later. Nothing is built, every architecture decision except the license has status Proposed, and the people who show up now shape what gets built.

**What helps today, with no code needed**

| If you are | You can |
| --- | --- |
| An on-call engineer or SRE | Read [design highlights](docs/design-highlights.md) and describe a failure that the failure table does not cover |
| Running Opsgenie or Grafana OnCall | Share what a real configuration looks like, with private data removed, so the importers are written against reality |
| Running any monitoring tool | Post one anonymized alert payload with the alert source request form; it becomes the golden test of a preset |
| A Go or PostgreSQL engineer | Challenge an [architecture decision record](docs/adr/README.md): the queue on PostgreSQL tables, the leaderless timers, the delivery semantics |
| A security engineer | Review the [threat model](docs/threat-model.md) and its trust boundaries |
| A technical writer or translator | Point out what is unclear; documents are maintained in English and Vietnamese |

**What opens when code starts (M0, M1a)**

- A preset for an alert source: one CEL file and one golden test.
- A notifier for a new channel.
- A translation of the web UI.
- Tasks marked for newcomers in the [backlog](docs/backlog.md).

**How decisions are made.** In the open: design feedback goes through issues, and larger changes through ADRs. Contributions are accepted under the DCO, with no CLA. See [GOVERNANCE.md](GOVERNANCE.md) and [CONTRIBUTING.md](CONTRIBUTING.md).

## Documentation

![Documentation map](docs/diagrams/documentation-map.svg)

| Document | Contents |
| --- | --- |
| [Design highlights](docs/design-highlights.md) | The design in pictures: seven design choices, the journey of one alert, failure behavior, and how each claim is checked |
| [Integrations](docs/integrations.md) | Alert sources, context and data sources, channels and targets, with the status of each |
| [System analysis](system-analysis.md) | Requirements, feature descriptions, architecture, data model, roadmap, risks |
| [Clarified requirements and differentiators](requirements-and-differentiators.md) | Comparison with 16 existing systems, acceptance criteria, sources |
| [Why Excubitor](why-excubitor.md) | The case for investors and contributors |
| [Roadmap](ROADMAP.md) | Milestones with scope, exit criteria, target dates and confidence; staffing scenarios |
| [Backlog](docs/backlog.md) | The task list behind each milestone, with task IDs, estimates and dependencies |
| [Work breakdown](docs/work-breakdown.md) | Every M0 task broken into subtasks of half a day or less; M1a is in [work-breakdown-m1a.md](docs/work-breakdown-m1a.md) |
| [Implementation analysis](docs/implementation-analysis.md) | Requirements by release, design corrections, technology choices, risks, decisions needed from the project owner |
| [OpenSSF criticality score and Scorecard](docs/openssf.md) | How the two are measured, and the plan for each signal |
| [Measured scores](docs/metrics/README.md) | The OpenSSF scores of this repository, measured every month |
| [Threat model](docs/threat-model.md) | Threats on each attack surface and the control planned for each |
| [Weaknesses and risks](docs/risks.md) | Known weaknesses of the project, the design and the product plan, with severity and what to address first |
| [Architecture decision records](docs/adr/README.md) | One decision per file; all have status Proposed except the license |
| [Core schema draft](docs/design/schema-v0.md) | Draft DDL for the M1 tables ([schema-v0.sql](docs/design/schema-v0.sql)), with the rules it obeys and its open points |
| [API contract](docs/design/api-contract.md) | API conventions and the skeleton [OpenAPI document](api/openapi.yaml) |
| [Specifications](docs/specs/m1a-scope.md) | Alpha scope, [personas](docs/specs/personas.md), [acceptance criteria](docs/specs/acceptance-criteria.md), [N8 to N25](docs/specs/requirements-n8-n25.md), [schedules and DST](docs/specs/schedule-dst.md), [routing](docs/specs/routing.md), [silences and maintenance](docs/specs/silences.md), [escalation decision table](docs/specs/escalation-decision-table.md), [messages](docs/specs/messages.md), [ChatOps actions and Slack messages](docs/specs/chatops.md), [YAML configuration](docs/specs/yaml-config.md), [import](docs/specs/import.md) |
| [Opsgenie raw capture](docs/opsgenie/capture.md) | How to save the configuration of an Opsgenie account to disk |
| [Opsgenie conversion](docs/opsgenie/convert.md) | How to convert a raw capture to neutral JSON, the report, and the acceptance criteria |
| [Opsgenie export format](docs/opsgenie/neutral-schema.md) | The neutral export schema and the [threat model of the export tool](docs/opsgenie/export-threat-model.md) |
| [Write-load spike](docs/spikes/exc-091-postgres-write-load.md) | A preliminary comparison of two hot path queue designs on PostgreSQL, with the code to rerun it |
| [Dependency policy](docs/dependencies.md) | When a new dependency is accepted, and which licenses are allowed |
| [Queries and transactions](docs/store.md) | How to add a query, and the rules that CI checks |
| [Observability](docs/observability.md) | Metric and log conventions |
| [Test strategy](docs/testing.md) | What is tested, how, and the quality gates |
| [Notification channels](docs/notification-channels.md) | How to write a channel, and the tests it has to pass |
| [Versioning](docs/versioning.md) | Version numbers, maturity labels and the release train; the runbook is [RELEASING.md](RELEASING.md) |
| [Development environment](docs/development.md) | From a clone to a running server and a first alert |
| [Migration policy](docs/migration-policy.md) | What a change of the database schema may do in one release |
| [Install Excubitor](docs/install.md) | Docker Compose or systemd, up to a first test alert; upgrades with Renovate |
| [Run the server](docs/running.md) | Settings, start, and how to send a first alert |
| [Verify a release](docs/verify-release.md) | How to check the signature, checksum and provenance of a download |
| [Security policy](SECURITY.md) | How to report a vulnerability |
| [Governance](GOVERNANCE.md) | Who decides what, and how decisions are made |

## License

Excubitor is licensed under the [Apache License 2.0](LICENSE). Its documentation is licensed under [Creative Commons Attribution 4.0 International (CC BY 4.0)](https://creativecommons.org/licenses/by/4.0/). See [NOTICE](NOTICE).
