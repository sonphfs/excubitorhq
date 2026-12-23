# Excubitor

An open-source, self-hosted platform covering the full lifecycle of a production incident: detection, paging the on-call responder, coordinating the response, and learning from it. One Go binary, with PostgreSQL as the only required dependency.

> **Status: design phase.** There is no code and no release yet. The repository currently holds the system analysis, the comparison document and the roadmap. Excubitor is a working name.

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
| Configuration | API-first; the Terraform provider and CLI are generated from one OpenAPI spec | GoAlert only has a community provider; Keep has none |
| Migration | Import configuration from PagerDuty, Opsgenie and Grafana OnCall | Regen has this too; the other systems do not mention it |

The cells in the middle column are design targets, not yet built or benchmarked. The detailed comparison with sources: [Excubitor: clarified requirements and differentiators](requirements-and-differentiators.md).

## Features

Six feature groups following the incident lifecycle. The number in parentheses is the planned roadmap phase.

**Signals.** Receive alerts by webhook from Alertmanager, Grafana or any other source (1). Each source is a mapping template, with no rebuild needed (1). Dedup by fingerprint, grouping, silences, maintenance windows, heartbeats for jobs that die silently (1). Alert storm protection (2).

**Dispatch.** Multi-layer rotating on-call schedules with time zones, overrides and shift swaps (1). Multi-step escalation with repeats; routing by label, severity and working hours (1). Notifications by Slack, Telegram, email, SMS and voice call (1); mobile app (4).

**Incident coordination.** Declare an incident from an alert, from chat or from the web; assign the incident commander, comms lead and scribe roles (2). Automatically created Slack channel or Telegram topic, automatically recorded timeline (2). Runbooks, workflows, periodic update reminders (2). Public and internal status pages (5).

**Learning.** Postmortems generated from the timeline; action items synced with Jira, GitHub and Linear (5). MTTA, MTTR, on-call load per person, on-call compensation reports (5). SLOs and burn-rate alerts (6).

**AI.** Incident summaries, similar-incident suggestions, postmortem drafts (6). Off by default; the operator chooses the model.

**Platform.** REST API described with OpenAPI (1). OIDC sign-in, team-based RBAC, audit log, Terraform provider, migration tools (3).

A description of each feature: [system analysis](system-analysis.md#detailed-feature-descriptions).

## Architecture

One binary that starts in a given role. A small deployment runs all four roles in one process; a large deployment splits the roles and scales them horizontally.

```mermaid
flowchart LR
    src[Alert sources<br/>Alertmanager, Grafana, webhook] --> ingest
    subgraph bin[Excubitor: one binary, four roles]
        ingest[api / ingest<br/>writes to DB before returning 202] --> worker[worker<br/>normalize, dedup, routing]
        worker --> scheduler[scheduler<br/>resolves who is on call, times escalations]
        scheduler --> notifier[notifier<br/>send, retry, fall back to another channel]
    end
    notifier --> ch[Notification channels<br/>Slack, Telegram, email, SMS, push]
    bin <--> pg[(PostgreSQL<br/>data, queue, leader lock)]
    pg --> off[Off the hot path<br/>web UI, analytics, status page, AI]
```

- **Write first, process later.** Ingest only authenticates and writes, so it keeps up during an alert storm.
- **The queue lives in Postgres.** Jobs are enqueued in the same transaction as the data, so none are lost when a process crashes.
- **The scheduler has a single leader**, held by an advisory lock; another replica takes over when the leader is lost.
- **Everything off the hot path is read-only**, so a failure there does not block paging.

## Tech stack

| Component | Choice |
| --- | --- |
| Backend | Go |
| Database | PostgreSQL 15 or later |
| Job queue | River |
| Database access | pgx and sqlc |
| API | chi and oapi-codegen, OpenAPI 3.1 |
| Mapping templates | CEL (not final; the alternative is Go templates) |
| Web | React, TypeScript, Vite, TanStack Query, shadcn/ui |
| Mobile | Flutter (not final) |
| Packaging | Docker image, Compose, Helm chart |

## Roadmap

The full scope is estimated at 46–58 person-weeks, give or take about 30%. Each phase ships a release that is usable in production.

| Phase | Scope | Effort (person-weeks) | Done when |
| --- | --- | --- | --- |
| 1. Paging core | Alert intake, on-call schedules, escalation, Slack and Telegram | 10–12 | An alert from Alertmanager reaches chat in under 10 seconds; two replicas never send duplicates |
| 2. Incident coordination | Incidents, roles, dedicated channels, workflows | 8–10 | A simulated incident runs end to end without leaving chat |
| 3. Platform | OIDC, RBAC, audit log, Terraform, migration | 6–8 | The entire configuration can be rebuilt with Terraform |
| 4. Mobile | Mobile app, push relay | 8–10 | Critical push breaks through silent mode on iOS and Android |
| 5. Learning | Status page, postmortems, analytics | 6–8 | A postmortem is generated from the timeline with no manual entry |
| 6. Extensions | Synthetic checks, SLOs, AI | 8–10 | Burn-rate alerts run on a real SLO |

## What does not exist yet

- There is no code yet; every comparison above sets a plan against real products.
- The performance figures (512 MB of RAM, p99 under 10 seconds, 500 alerts per second) are design targets and have not been benchmarked.
- Undecided: the project name, multi-tenancy, and how the project will be sustained.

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

## License

Excubitor is licensed under the [Apache License 2.0](LICENSE). Its documentation is licensed under [Creative Commons Attribution 4.0 International (CC BY 4.0)](https://creativecommons.org/licenses/by/4.0/). See [NOTICE](NOTICE).
