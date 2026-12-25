# ADR-0004: Scope of River

## Status

Proposed, 2026-12-24. This ADR prepares backlog task EXC-092 (milestone M0), which accepts it together with [ADR-0003](0003-hot-path-queue-on-domain-tables.md) and requires both to cite the measurements of the write-load spike EXC-091. Those measurements do not exist yet. The project has no code.

## Context

[ADR-0003](0003-hot-path-queue-on-domain-tables.md) takes River off the hot path: alert events, escalation timers and notifications are queued on the project's own tables (design correction D9). River is kept, and this ADR says for what.

Facts about River that the stack review recorded on 2026-12-24:

- The latest release is v0.51.3. River has not reached 1.0, so its Go API and its tables may still change.
- It is licensed under MPL-2.0, which is compatible with Apache-2.0 when the library is used unmodified.
- Some features exist only in a paid edition, River Pro. The project commits to having no locked features ([implementation analysis](../implementation-analysis.md), section 5; license terms in [ADR-0029](0029-license-and-contribution-terms.md)).
- River commits to testing only the three newest PostgreSQL majors. The project's minimum is PostgreSQL 16, so the project tests 16 itself ([ADR-0001](0001-adr-process-and-baseline-versions.md)).
- River has its own tables and its own migrations, `rivermigrate` ([ADR-0031](0031-database-migrations.md)).

Two points about River are listed as unverified in the implementation analysis (section 10) and in [ADR-0005](0005-leaderless-timers-and-periodic-work.md): the default time after which a stuck job is rescued, and the cycle on which its leader promotes scheduled jobs (believed to be about 5 seconds). Nothing below may depend on either value.

## Decision

**What River is used for.** Background work only: outbound webhooks, workflow actions, importers, cleanup and periodic jobs. This is the list of [ADR-0003](0003-hot-path-queue-on-domain-tables.md). A new kind of job is allowed when it passes this test: if every River worker stops for 10 minutes, no page is late and no alert is lost.

**What River is never used for.**

| Not through River | Where it lives instead |
| --- | --- |
| Processing an alert event | Inbox on `alert_event` ([ADR-0003](0003-hot-path-queue-on-domain-tables.md)) |
| Escalation steps and the expiry of snooze, acknowledgement and silence | `alert_group_timer` ([ADR-0005](0005-leaderless-timers-and-periodic-work.md)) |
| Sending a notification, and its retries | Outbox on `notification` ([ADR-0006](0006-notification-delivery-semantics-and-idempotency-key.md)) |
| Creating the partitions of `alert_event` | Periodic work of the `engine` role ([ADR-0010](0010-partitioning-and-retention-of-alert-event.md)); a missing partition stops ingest, so it fails the test above |
| The self-monitoring canary | The hot path itself (ADR-0022, planned) |

**Behind an interface.** All code enqueues and handles jobs through the package `platform/queue`. The sketch below is the starting point that EXC-092 asks for. It is a proposal, not an accepted API.

```go
package queue

// Job is one unit of background work.
type Job struct {
	Kind      string    // stable name, for example "webhook.deliver"
	Args      []byte    // JSON; always carries organization_id
	UniqueKey string    // optional; a second job with the same key is not enqueued
	RunAt     time.Time // zero means as soon as possible; taken from the Clock
}

// Enqueuer inserts a job inside the caller's transaction.
type Enqueuer interface {
	EnqueueTx(ctx context.Context, tx pgx.Tx, job Job) error
}

// Handler runs jobs of one kind. It must be idempotent: a job can run twice.
type Handler interface {
	Kind() string
	Timeout() time.Duration
	Handle(ctx context.Context, args []byte) error
}

// Registry is filled once at startup.
type Registry interface {
	Register(h Handler)
	RegisterPeriodic(name string, every time.Duration, job Job)
}
```

**Rules that a machine can check.**

1. Only the adapter package under `platform/queue` imports `github.com/riverqueue/river` and `rivermigrate`. Every other package uses the interface. The import lint of EXC-064 enforces this.
2. The hot path packages do not import `platform/queue`. The package list is fixed in [ADR-0015](0015-package-structure-and-dependency-rules.md).
3. `go.mod` contains no River Pro module. A CI check fails when one appears.
4. Every handler declares its own timeout and is idempotent. No handler relies on River's default rescue time, which is unverified.
5. Every job carries `organization_id` in its arguments ([ADR-0009](0009-multi-tenancy.md)). River's own tables are exempt from the schema rules of that ADR.

**Features used.** Transactional enqueue, unique jobs, periodic jobs, delayed jobs and retry with backoff. [ADR-0003](0003-hot-path-queue-on-domain-tables.md) names the first three as the reason River was kept.

**Features not used.** Nothing from River Pro. The exact list of Pro features at v0.51.3 has not been verified here, and the rule does not depend on that list: the Pro module is not imported. The "workflow actions" in the list above are the product's own feature (ADR-0023, planned), built from ordinary jobs. They are not River Pro workflows.

**Migrations.** `rivermigrate` runs inside the `migrate` command next to goose, as [ADR-0031](0031-database-migrations.md) decides. `serve` never migrates River's tables.

**Measurements.** EXC-091 measures River as one of two candidates for the hot path, at 500 events per second for 10 minutes on 2 vCPU. Those numbers do not exist yet. This ADR is accepted only after it cites them.

### Open points

- Which role runs the River workers and which connection pool they use. [ADR-0002](0002-process-topology-four-roles.md) gives each role its own pool and does not place River. To be settled with [ADR-0011](0011-listen-notify-pgbouncer-and-connection-budget.md) (planned).
- Whether River v0.51.3 runs correctly without `LISTEN/NOTIFY`, behind PgBouncer in transaction mode. Not verified. The hot path does not depend on the answer; background work does.
- Rule 2 against [ADR-0015](0015-package-structure-and-dependency-rules.md). That ADR lets every package use the `platform/queue` interface and does not forbid it for the hot path role packages. Whether `engine` may enqueue a background job in its own transaction, for example an outbound webhook, decides which of the two rules changes.
- `pgx.Tx` in `EnqueueTx`. Rule 4 of ADR-0015 forbids importing pgx outside `store`, `platform/db` and `platform/queue`, so a caller could not name the transaction type. The sketch may have to take a transaction type owned by `store`.
- The upper bound on background load. No figure exists until EXC-091 has run.

## Consequences

- If River stops, is slow or loses its leader, paging continues. Outbound webhooks, imports and cleanup are delayed.
- River's leader and its promotion cycle affect only background work, where a delay of seconds is acceptable.
- Replacing River, or pinning an old version after a breaking release, changes one adapter package.
- The project keeps a second queue mechanism next to the hot path tables. Contributors must learn which one to use; the test in the Decision section is the rule.
- Features that River sells in the paid edition must be written by hand if the project ever needs them.
- River's tables add write load and dead tuples of their own. The amount is not measured.
- The project runs its own CI on PostgreSQL 16 for the River adapter, because River does not test that version.

## Alternatives considered

| Alternative | Why it was not chosen |
| --- | --- |
| River on the hot path | Rejected in [ADR-0003](0003-hot-path-queue-on-domain-tables.md): one job per event, state stored twice, no ordering |
| No job library: background work on the project's own row-claim library (EXC-150) | Unique jobs, periodic jobs and retry would be rewritten and tested by the project. The interface keeps this open as a fallback |
| River used directly, with no interface | River is below 1.0. A breaking change would touch every caller instead of one adapter |
| River Pro | Paid. Conflicts with the commitment to have no locked features |
| `vgarvardt/gue` | Compared in [ADR-0003](0003-hot-path-queue-on-domain-tables.md). River has transactional enqueue, unique jobs and periodic jobs today |
| `pg_cron` for periodic work | An extension that managed PostgreSQL services may not offer |
| An external broker | A second required dependency (design correction D26; ADR-0028, planned) |
