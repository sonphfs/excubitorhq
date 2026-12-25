# ADR-0003: Hot path queue on domain tables

## Status

Proposed, 2026-12-24. Acceptance is tracked by task EXC-092 (milestone M0) and depends on the write-load spike EXC-091. No measurement exists yet; the reasoning below is from design, not from numbers.

## Context

The hot path runs from an incoming alert to a page: receive the event, update the alert group, wait for escalation steps, send notifications. The original design put one River job on this path for every event and every notification.

The architecture review found three problems at the target load of 500 events per second:

- **Write load.** 500 jobs per second produce dead tuples continuously on one job table.
- **Duplicated state.** The delivery state lives in the `notification` row and again in the job row. The two can disagree.
- **Ordering.** Independent jobs do not keep the order of events from one integration, so a `resolved` event can be processed before its `firing` event.

River is also not yet 1.0 (v0.51.3), and several of its features exist only in the paid edition ([River](https://github.com/riverqueue/river)).

## Decision

The three stages of the hot path use the project's own domain tables as queues.

| Stage | Table | Role |
| --- | --- | --- |
| Inbox | `alert_event` | Written by `ingest`; read in ordered batches by `engine`, in arrival order within each integration |
| Timers | `alert_group_timer` | Escalation steps and expiries, scanned by `engine` (see [ADR-0005](0005-leaderless-timers-and-periodic-work.md)) |
| Outbox | `notification` | Created by `engine`; claimed and sent by `notifier` (see [ADR-0006](0006-notification-delivery-semantics-and-idempotency-key.md)) |

- Rows are claimed with `SELECT ... FOR UPDATE SKIP LOCKED`.
- `LISTEN/NOTIFY` is only a wake-up hint. A 1-second poll is the fallback, and a poll-only mode exists for PgBouncer and managed PostgreSQL ([ADR-0011](0011-listen-notify-pgbouncer-and-connection-budget.md)).
- As built (EXC-150): the statement that inserts an event or a notification also calls `pg_notify`. The engine and the notifier each keep one connection for `LISTEN`, outside of their pool limit. `EXCUBITOR_DATABASE_POLL_ONLY` turns this and named prepared statements off. The cost of `NOTIFY` at the target load is part of the measurement below, not measured alone.
- As built (EXC-152): two writers in the role `ingest` store what is waiting as one batch, of at most 100 events or about 4 MiB. There is no flush interval: an event that comes alone is written at once, and batches grow only while commits are running. Batch size and writers are constants, not settings.
- Measured on 2026-12-25 with `TestMeasureIngest`, 2 KB payloads, PostgreSQL 16 on disk in Docker on a laptop (Apple M1 Pro, 5 CPUs for Docker), with the load generator on the same machine. At 500 alerts a second, p99 is about 3 ms with and without batches. With 64 senders that do not pause, batches raise the rate from about 4,400 to between 15,000 and 17,000 alerts a second, and p99 falls from 22 to 27 ms to 8 to 15 ms. The runs last 20 and 5 seconds, so they say nothing about long load. This is not the reference machine of quality gate 8.
- River stays for background work only: outbound webhooks, workflow actions, importers, cleanup and periodic jobs. It sits behind the `platform/queue` interface and no River Pro feature is used ([ADR-0004](0004-scope-of-river.md)).
- The spike EXC-091 measures both designs (one job per event, and the batched inbox) at 500 events per second for 10 minutes on 2 vCPU, recording dead tuples and p99 latency. The ADR is accepted only with those numbers attached, including the payload size used. The spike also measures at the default body limit of 1 MiB.

The diagram shows the three stages and which role writes and reads each table.

```mermaid
flowchart LR
    ingest["ingest"] -->|"INSERT, then 202"| inbox[("alert_event<br/>inbox")]
    inbox -->|"ordered batches<br/>per integration"| engine["engine"]
    engine -->|"INSERT timers"| timers[("alert_group_timer<br/>timers")]
    timers -->|"due rows<br/>FOR UPDATE SKIP LOCKED"| engine
    engine -->|"INSERT notifications"| outbox[("notification<br/>outbox")]
    outbox -->|"claim with lease<br/>FOR UPDATE SKIP LOCKED"| notifier["notifier"]
    notifier --> channels["Channels"]
    inbox -.->|"NOTIFY: wake-up hint"| engine
    outbox -.->|"NOTIFY: wake-up hint"| notifier
    poll["1-second poll<br/>fallback, and poll-only mode"] -.-> engine
    poll -.-> notifier
    subgraph background["Not on the hot path"]
        river[("River")] --> jobs["Outbound webhooks, workflow actions,<br/>importers, cleanup, periodic jobs"]
    end
```

## Consequences

- One source of truth for delivery state: the `notification` row.
- Event order within an integration is preserved, which the deduplication rule needs ([ADR-0007](0007-deduplication-fingerprint-and-event-ordering.md)).
- The project owns the claim, retry and lease logic of the hot path and must test it, including crash and two-replica cases.
- Priority and stuck-row recovery become properties of the outbox instead of features of a library.
- If the spike contradicts the reasoning, this ADR is revised before any hot path code is written.
- Replacing River later touches only background work.

## Alternatives considered

| Alternative | Why it was not chosen |
| --- | --- |
| One River job per event and per notification | 500 jobs per second, constant dead tuples, state stored twice, no ordering |
| River for job delivery plus a separate `escalation_run` table | Still duplicates delivery state between job and domain row |
| `vgarvardt/gue` instead of River | Considered for the job library. River is kept for background work because it has transactional enqueue, unique jobs and periodic jobs |
| An external broker such as NATS JetStream | Adds a second required dependency; removed from the published roadmap and reconsidered only on benchmark evidence (ADR-0028, planned) |
