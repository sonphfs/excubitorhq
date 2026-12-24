# ADR-0010: Partitioning and retention of `alert_event`

## Status

Proposed, 2026-12-24. This ADR prepares backlog task EXC-098 (milestone M0), which depends on the write-load spike EXC-091. The spike has not run, so no measurement exists yet. The table is created in EXC-111 (M0) and the maintenance is built in EXC-159 (M1a). The project has no code.

## Context

`alert_event` holds every event an alert source sends: the raw payload and its normalized form. It is also the inbox of the hot path ([ADR-0003](0003-hot-path-queue-on-domain-tables.md)), so `ingest` inserts into it before replying 202.

Raw payloads are kept for 90 days by default, and the period is configurable (non-functional requirements in the [system analysis](../../system-analysis.md)). The original design had one unpartitioned table and removed old rows with `DELETE`. The reviews found that this leads to table bloat and rising latency (design correction D13): each deleted row is a dead tuple that vacuum must clean, on the table that ingest writes to.

The size of the problem can only be estimated. The capacity profiles assume a 2 KB average payload, which is an assumption and not a measurement. With that assumption, profile L (50 events per second) writes about 4.3 million rows and about 8.6 GB of payload per day, and profile S (0.1 per second) about 8,640 rows per day. These are arithmetic on assumed figures.

## Decision

**Daily partitions.**

- `alert_event` is partitioned by range on `received_at`, from the first migration (EXC-111).
- One partition covers one UTC day, from 00:00 inclusive to the next 00:00 exclusive. The time zone of the organization plays no part.
- `received_at` is PostgreSQL time, as [ADR-0012](0012-time-source-and-simulated-time.md) defines.
- Partitions are named by their day, for example `alert_event_p20270301` (proposed).
- There is no `DEFAULT` partition (proposed). An insert for a day with no partition fails, ingest returns an error instead of 202, and the source retries.

**Created 7 days ahead.**

- At any moment partitions exist for today and for each of the next 7 UTC days.
- One idempotent routine, "ensure partitions", creates the missing ones. It runs in the `migrate` command, at the start of `serve` before ingest reports ready, and then as periodic work of the `engine` role under `pg_try_advisory_xact_lock` ([ADR-0005](0005-leaderless-timers-and-periodic-work.md)). Proposed period: once per hour.
- It does not run through River ([ADR-0004](0004-scope-of-river.md)): a missing partition stops ingest.
- It takes the date from the `Clock`, so a test can advance 100 days (EXC-159).
- A metric reports how many future days have a partition. A missing partition for tomorrow raises a warning (EXC-159). With 7 days of lead, an operator has days to react.

**Removed by dropping the partition.**

- A partition is removed when its whole day is older than the retention period. A row therefore lives between 90 and 91 days with the default setting.
- Retention never uses `DELETE` on `alert_event`.
- The routine refuses to drop a partition that still holds an unprocessed event, and reports it with a metric (proposed).
- Proposed procedure, to keep ingest from waiting on a lock: detach the partition with `DETACH PARTITION ... CONCURRENTLY`, then drop the detached table. New partitions are created as a standalone table and then attached. Every step uses a short `lock_timeout` and is retried on the next run ([ADR-0031](0031-database-migrations.md)).

The lock behaviour of these statements is taken from the PostgreSQL documentation. It has not been tried under ingest load. That trial is the partition drop spike, which the backlog moves to M1a (EXC-098, EXC-159).

**No foreign key points in.**

- No table has a foreign key that references `alert_event`. A partition can then be dropped without checking or changing any other table.
- A table that needs to name an event stores the event id and its `received_at` as plain columns. Readers must accept that the event may be gone.
- `alert_group` keeps in its own row what it needs to be shown after its events are dropped: title, severity, labels, counter and times.
- Every key of `alert_event` contains `received_at`, because PostgreSQL requires the partition key in a unique key. The primary key is (`organization_id`, `id`, `received_at`), which follows rule S3 of [ADR-0009](0009-multi-tenancy.md).
- A read of one event always gives `received_at`, so that only one partition is searched.

**Repeated content stores only a hash.** The sources state this in one sentence (D13, EXC-159). The detail below is proposed.

| Point | Rule |
| --- | --- |
| Hash | Every event row stores the SHA-256 of the raw body as received, and the body size |
| Same content | Same organization, same integration, byte-identical body |
| Full row | The first event with a given hash in a partition stores the body |
| Hash-only row | A later event with that hash in the same partition stores no body. It stores the id of the full row |
| Same partition only | A hash-only row never points into another partition. The body and every row that depends on it are dropped together |
| Safe direction | Detection is best effort. A missed repeat stores the body again. A row never points to a body that is not committed |

The saving depends on how often sources repeat an identical body. It is not measured.

**What `serve` may change.** Creating, detaching and dropping partitions of `alert_event` is the only DDL that `serve` runs. It does not change the schema version of [ADR-0031](0031-database-migrations.md). The database role used by `engine` needs the right to do it.

### Open points

- **Outgoing foreign keys.** Rules S1 and S4 of [ADR-0009](0009-multi-tenancy.md) give `alert_event` foreign keys to `organization` and `integration`. Each insert then pays for the lookups. EXC-091 should measure the insert with and without them. If they are removed, the table goes into the allowlist of ADR-0009.
- **`serve` and DDL.** [ADR-0031](0031-database-migrations.md) says that `serve` never migrates, and the draft [schema v0](../design/schema-v0.md) gives the application role no ownership of `alert_event`, which PostgreSQL requires for creating, attaching, detaching and dropping a partition. This ADR lets `serve` do exactly that. To be settled before EXC-159: the role of `serve` owns the table, or the work goes through a function or a second role that has the right, or only the `migrate` command and a scheduled job do it.
- **`DETACH PARTITION ... CONCURRENTLY` and the advisory lock.** PostgreSQL refuses this statement inside a transaction block (checked on 16.16 and 18.7). `pg_try_advisory_xact_lock` lives only inside a transaction. The routine therefore cannot hold the per-tick lock of [ADR-0005](0005-leaderless-timers-and-periodic-work.md) on the connection that detaches. The drop procedure must name another guard, or use a plain `DETACH` with a short `lock_timeout`.
- **How a partition is created.** The helper in schema v0 uses `CREATE TABLE ... PARTITION OF`. This ADR proposes a standalone table that is then attached. The lock each form takes on the parent is to be compared in the partition spike.
- **Deleting an integration** that still has events inside the retention period.
- **Retention of `alert_group`.** The sources give 90 days for raw payloads and "indefinitely" for incidents, timelines and audit logs. They do not state a period for alert groups.
- **How ingest detects a repeat** cheaply: a lookup in the partition or a memory of recent hashes. To be chosen in EXC-159.
- **Masking of sensitive fields** (EXC-667, M2) changes what "raw body" means for the hash. Not covered here.

## Consequences

- Removing a day of data costs the same whatever the number of rows, and leaves no dead tuples from retention.
- With the default settings there are about 98 partitions at any time: 90 or 91 kept days, today, and 7 future days. The effect on planning time is not measured.
- Updates that the engine makes to events (the processed marker of [ADR-0007](0007-deduplication-fingerprint-and-event-ordering.md)) still create dead tuples inside a partition. They disappear with the partition at the latest.
- Retention has a granularity of one day.
- If the maintenance stops, ingest keeps working for 7 days and the metric warns from the first day. After a stop longer than 7 days, `serve` creates the missing partitions before it accepts alerts.
- An event cannot be protected by a foreign key. Code that follows a stored event id must handle "not found".
- A DDL change on the parent table touches every partition. The rules of [ADR-0031](0031-database-migrations.md) apply to it: short `lock_timeout`, expand and contract.
- The test of EXC-159 advances time by 100 days and checks that no partition older than the retention period remains and that no future partition is missing.

## Alternatives considered

| Alternative | Why it was not chosen |
| --- | --- |
| One table, retention by `DELETE` (original design) | Dead tuples and vacuum load on the table that ingest writes to (D13) |
| Weekly or monthly partitions | Retention would overshoot by up to a week or a month, and each drop frees a large block at once |
| Hourly partitions | About 2,200 partitions for 90 days; more to plan and to maintain, with no need for hourly retention |
| A `DEFAULT` partition as a safety net | Rows in it are not removed by retention, and they block the later creation of the right partition |
| `pg_partman` or `pg_cron` | Extensions that managed PostgreSQL services may not offer; PostgreSQL alone must be enough |
| TimescaleDB | An extension with its own license; a second thing to install |
| Partition by organization or integration | Does not help retention by time |
| A foreign key from `alert_group` to its first event | Blocks a plain partition drop; removed by rule |
| A separate content table keyed by hash, shared across days | Needs its own cleanup by `DELETE`, which is the problem this ADR removes |
| Create partitions with a River periodic job | Puts River on a path that stops ingest when it fails ([ADR-0004](0004-scope-of-river.md)) |
