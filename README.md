# Excubitor

An open-source, self-hosted platform covering the full lifecycle of a production incident: detection, paging the on-call responder, coordinating the response, and learning from it. One Go binary, with PostgreSQL as the only required dependency.

> **Status: design phase.** There is no code and no release yet. The repository holds design documents, the [roadmap](ROADMAP.md) and the [backlog](docs/backlog.md). The first planned release is v0.1.0, an Opsgenie raw capture tool, target date 2027-03-03; it has no paging feature. Excubitor is a working name.

> **Note on design and technology.** The architecture, technology choices and milestone scope on this page follow [docs/implementation-analysis.md](docs/implementation-analysis.md) and the [architecture decision records](docs/adr/README.md). Every ADR has status Proposed, and the analysis is pending the project owner's confirmation. Only the license terms are decided: Apache-2.0 for code, CC BY 4.0 for documentation, DCO 1.1 for contributions, no CLA.

## Why this project exists

Anyone who wants to self-host an on-call system today has to pick two of three: full-featured, light to operate, and truly open.

- **Grafana OnCall OSS** was archived on 24 March 2026; **Netflix Dispatch** was archived in September 2025.
- **Opsgenie** shuts down for good on 5 April 2027.
- **GoAlert** is light (one binary, PostgreSQL) but only does paging.
- **OneUptime** is full-featured but needs PostgreSQL, ClickHouse and Valkey, and recommends 16 GB of RAM.
- Commercial services (PagerDuty, incident.io, Rootly, Better Stack) are SaaS only, with list prices of USD 20–45 per user per month.

Excubitor aims at the intersection of all three. The full argument: [Why Excubitor](why-excubitor.md).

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

## Architecture

One binary that starts in a given role. A small deployment runs all four roles in one process; a large deployment splits the roles and scales them horizontally.

```mermaid
flowchart LR
    src[Alert sources<br/>Alertmanager, Grafana, webhook] --> ingest
    subgraph bin[Excubitor: one binary, four roles]
        ingest[ingest<br/>writes the event, replies 202 after commit]
        engine[engine<br/>dedup, alert group state, escalation, timers]
        notifier[notifier<br/>sends from the outbox to each channel]
        api[api<br/>REST API, web UI, inbound chat gateway]
        ingest -->|inbox| engine
        engine -->|outbox| notifier
    end
    notifier --> ch[Notification channels<br/>Telegram, Slack, email, voice, SMS, ntfy]
    ch -->|ack, resolve, snooze| api
    bin <--> pg[(PostgreSQL<br/>data, inbox, timer table, outbox)]
    pg --> off[Off the hot path<br/>background jobs on River, analytics, status page, AI]
```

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

- There is no code yet; every comparison above sets a plan against real products.
- The performance figures (512 MB of RAM, p99 under 10 seconds, 500 alerts per second) are design targets and have not been benchmarked.
- Undecided: the project name and how the project will be sustained. Proposed in [docs/implementation-analysis.md](docs/implementation-analysis.md), pending the project owner's confirmation: one organization per installation until 1.0.
- An OpenSSF criticality score of 0.4 is a target, not the current state; the project has no score today. See [docs/openssf.md](docs/openssf.md).

## Contributing

At this stage the project needs design critique more than pull requests. What helps right now:

1. Read the [system analysis](system-analysis.md) and point out what is wrong or missing.
2. If you use Opsgenie or Grafana OnCall OSS, share what a real configuration looks like so the importer is written correctly.
3. Weigh in on the open decisions at the end of the analysis.

Once there is code, the easiest entry points will be: a template for an alert source, a UI translation, a notifier for a new channel.

How to send a change: [CONTRIBUTING.md](CONTRIBUTING.md).

## Documentation

| Document | Contents |
| --- | --- |
| [System analysis](system-analysis.md) | Requirements, feature descriptions, architecture, data model, roadmap, risks |
| [Clarified requirements and differentiators](requirements-and-differentiators.md) | Comparison with 16 existing systems, acceptance criteria, sources |
| [Why Excubitor](why-excubitor.md) | The case for investors and contributors |
| [Roadmap](ROADMAP.md) | Milestones with scope, exit criteria, target dates and confidence; staffing scenarios |
| [Backlog](docs/backlog.md) | The task list behind each milestone, with task IDs, estimates and dependencies |
| [Implementation analysis](docs/implementation-analysis.md) | Requirements by release, design corrections, technology choices, risks, decisions needed from the project owner |
| [OpenSSF criticality score and Scorecard](docs/openssf.md) | How the two are measured, and the plan for each signal |
| [Threat model](docs/threat-model.md) | Threats on each attack surface and the control planned for each |
| [Architecture decision records](docs/adr/README.md) | One decision per file; all have status Proposed |
| [Security policy](SECURITY.md) | How to report a vulnerability |
| [Governance](GOVERNANCE.md) | Who decides what, and how decisions are made |

## License

Excubitor is licensed under the [Apache License 2.0](LICENSE). Its documentation is licensed under [Creative Commons Attribution 4.0 International (CC BY 4.0)](https://creativecommons.org/licenses/by/4.0/). See [NOTICE](NOTICE).
