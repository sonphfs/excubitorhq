# ADR-0002: Process topology: one binary, four roles

## Status

Proposed, 2026-12-24. Acceptance is tracked by task EXC-090 (milestone M0). The skeleton in `internal/app` starts the roles; they do no work yet.

## Context

The product ships as one Go binary. The original design split it into four roles: `api`, `worker`, `scheduler` and `notifier`. The architecture review found two problems with that split:

- Inbound chat traffic (a button press in Telegram or Slack) had no owner, although it sits on the hot path of an acknowledgement.
- `worker` and `scheduler` were separated along the wrong line. Both act on the same alert group state and the same timers.

The review also found that one shared connection pool lets a heavy analytics query starve paging.

## Decision

The binary has four roles, selected with the `--roles` flag. The default runs all of them in one process.

| Role | Owns |
| --- | --- |
| `ingest` | Receiving alert webhooks, writing `alert_event`, replying only after commit |
| `engine` | Deduplication, alert group state, escalation, timers (the former worker and scheduler) |
| `notifier` | Sending notifications from the outbox to each channel |
| `api` | REST API, web UI and the inbound chat gateway |

Each role has:

- its own `pgx` connection pool,
- its own `statement_timeout`,
- a `recover` boundary, so a panic in one role does not take down the others.

A role that panics, or returns before the server stops, is logged and started again after a wait that doubles from 1 to 30 seconds. This restart rule is proposed; the sources ask only for the boundary.

Connection budgets per role are a separate decision ([ADR-0011](0011-listen-notify-pgbouncer-and-connection-budget.md)). The proposal is 25 connections per replica; it will be tuned by benchmark.

## Consequences

- The hot path is isolated inside a single process: a slow query on the `api` pool cannot use up `ingest` connections. Task EXC-196 tests this with a 60-second query on the `api` pool.
- A small installation still runs one process. A larger one can run roles separately without a different build.
- The Helm chart waits until the split roles are stable; it is scheduled for M2.
- Every new feature must name the role that owns it. Hot path packages may not import incident, analytics or AI packages; CI enforces this (ADR-0015, planned).
- Total connections grow with the number of replicas and must be published in the installation guide.

## Alternatives considered

| Alternative | Why it was not chosen |
| --- | --- |
| The original four roles (`api`, `worker`, `scheduler`, `notifier`) | No place for the inbound chat gateway; worker and scheduler split the same state |
| Separate microservices | Breaks the promise of one binary with PostgreSQL as the only required dependency |
| One process with one shared pool | A heavy query on any path can starve paging |
