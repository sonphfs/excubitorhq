# Design highlights

This page shows, in pictures, what the Excubitor design does differently and how each claim can be checked. It is the short version of [system-analysis.md](../system-analysis.md) and the [architecture decision records](adr/README.md).

> **Status: design phase.** No code exists yet. Every figure on this page is a design target with a task and a milestone attached, not a measured result. The architecture decision records have status Proposed.

![Excubitor at a glance](diagrams/overview.svg)

## Contents

- [The idea in one paragraph](#the-idea-in-one-paragraph)
- [Seven design choices](#seven-design-choices)
- [The journey of one alert](#the-journey-of-one-alert)
- [One model for every alert source](#one-model-for-every-alert-source)
- [What happens when something fails](#what-happens-when-something-fails)
- [What this page does not claim](#what-this-page-does-not-claim)
- [Where to help](#where-to-help)

## The idea in one paragraph

An on-call system is the one tool that has to work when everything else is broken. Excubitor is designed around that sentence: the path from an alert to a page needs one Go binary and PostgreSQL, nothing else; every guarantee on that path comes with a test that anyone can rerun; and the system checks itself from the outside every 30 seconds. The features people expect (schedules, escalation, chat actions, incidents, status page, postmortems) sit on top of that path and can fail without stopping a page.

## Seven design choices

Each choice names the problem, the design answer, and the task that will prove it.

| # | Design choice | What it means for you | How it will be checked | Milestone |
| --- | --- | --- | --- | --- |
| 1 | Proof, not promises | Reliability figures are published with the command that reproduces them | One-command benchmark at 500 alerts per second for 10 minutes (EXC-521, EXC-526); `kill -9` chaos test (EXC-390); database chaos test (EXC-524) | M1b, M1c |
| 2 | A pager that watches itself | You learn that paging is broken from the system, not from a missed incident | A synthetic alert crosses the whole hot path every 30 seconds and pings an external dead-man check (N10) | M1b |
| 3 | One binary, one database | Nothing to operate besides PostgreSQL; installation is two commands, `init` then `up` | Four roles in one process ([ADR-0002](adr/0002-process-topology-four-roles.md)); queues are PostgreSQL tables ([ADR-0003](adr/0003-hot-path-queue-on-domain-tables.md)) | M1a |
| 4 | Know before it pages | You can ask who an alert would page, and who is on call at any instant in the next 90 days, before anything fires | Preview API for routing (EXC-302); on-call API (EXC-178); `apply` preview mode (EXC-241); importer dry run (EXC-342); 40 hand-checked daylight saving and time zone cases (EXC-179) | M1a, M1b |
| 5 | Chat is a first-class surface | Ack, resolve and snooze where the page arrives; Telegram gets the same actions as Slack | Chat model with linked accounts ([ADR-0018](adr/0018-chat-model-telegram-and-slack.md)); a ChatOps parity test suite on both adapters (EXC-624) | M1a, M2 |
| 6 | Configuration as code | Schedules, policies and routes live in version control and are applied idempotently | `apply` from YAML (EXC-241); hand-written Terraform provider ([ADR-0025](adr/0025-terraform-provider.md)) | M1a, M3 |
| 7 | Nothing gated | Sign-in with OIDC, access control, the audit log and Terraform stay in the open-source project | Apache-2.0, DCO 1.1 and no CLA ([ADR-0029](adr/0029-license-and-contribution-terms.md)); the commitment is written in [GOVERNANCE.md](../GOVERNANCE.md) | Now |

How these compare with existing systems, with sources, is in [requirements-and-differentiators.md](../requirements-and-differentiators.md).

## The journey of one alert

Each hop on the hot path has one guarantee and one way to check it.

![The journey of one alert, and the guarantee at each hop](diagrams/alert-journey.svg)

The detailed view, with the PostgreSQL tables that act as queues and the eleven steps in order:

![Architecture diagram: four roles and the PostgreSQL queues](diagrams/architecture.svg)

## One model for every alert source

Every alert, from any tool, becomes the same normalized alert and takes the same path. A source is added as data or reached through a protocol that tools already speak. The catalog and its status are in [integrations.md](integrations.md); the decision is [ADR-0032](adr/0032-alert-source-integration-model.md).

![Integration model: four ways in, one normalized alert](diagrams/integration-model.svg)

## What happens when something fails

The design is easiest to judge by its failure behavior. Each row is a design decision recorded in an ADR and becomes a measured result at the milestone shown in the diagram.

![What happens when something fails](diagrams/failure-modes.svg)

Two deployment profiles use the same binary and schema. The Single profile has no redundancy and a reference target of 99.5% per month, which is not a commitment. The HA profile runs two or more replicas with a PostgreSQL standby and has a reference target of 99.95% per month.

![Deployment profiles: Single and HA](diagrams/deployment-profiles.svg)

## What this page does not claim

- **No measured numbers.** Latency, throughput and minimum resources are design targets until the public benchmark runs at M1c.
- **No comparison of reliability with other systems.** How well other systems isolate paging could not be verified, so the isolation of the hot path is a commitment of this design, not a proven advantage.
- **No replacement for Opsgenie before its shutdown on 2027-04-05.** Under the proposed roadmap, only a tool that saves Opsgenie data is targeted before that date. See [ROADMAP.md](../ROADMAP.md).
- **No exactly-once delivery.** A notification is created exactly once and sent at least once; a crash can produce a bounded number of duplicates ([ADR-0006](adr/0006-notification-delivery-semantics-and-idempotency-key.md)).

## Where to help

The design is open for review before code is written. The most useful contributions now:

- **Challenge an ADR.** Open a design feedback issue against any record in [docs/adr](adr/README.md); every one except the license has status Proposed.
- **Break the failure table.** Describe a failure that the table above does not cover.
- **Pick a first task.** The [backlog](backlog.md) marks tasks that suit newcomers.

All diagrams on this page are generated from [tools/diagrams](../tools/diagrams/README.md); the editable draw.io sources are in [docs/diagrams](diagrams/).
