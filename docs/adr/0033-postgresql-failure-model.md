# ADR-0033: PostgreSQL failure model

## Status

Proposed, 2026-12-24. Acceptance is tracked by task EXC-099 (milestone M0) and happens only after the project owner approves decision Q7, due 2027-01-15. The project has no code yet and no fault has been injected; every time figure below is a design target.

## Context

PostgreSQL is the only required dependency and holds all state, including the three queues of the hot path (see [ADR-0003](0003-hot-path-queue-on-domain-tables.md)). When the database is down, nothing is paged. The risk register lists this as W5: the system fails in the situation it exists for.

The original design did not describe what happens when PostgreSQL is down, when it comes back, or when it is restored from a backup (design correction D21). The expected result was a silent failure followed by a storm of stale pages.

The original design also promised that no alert is ever lost, next to a recovery point objective of under 1 minute. The two cannot both hold: with an asynchronous standby, an alert that already received 202 can disappear in a failover (design correction D8).

Requirement N13 covers this behaviour and is a Must at beta (M1b).

## Decision

**Principles.**

1. PostgreSQL is the only place that holds state. There is no disk buffer and no in-memory queue that outlives a request.
2. Ingest answers 202 only after the transaction that writes `alert_event` has committed. When it cannot commit, it answers 503 with `Retry-After: 5` and the alert source retries.
3. No role keeps working from memory while the database is away. `engine` and `notifier` stop and resume from the tables.
4. The system says that it is down through a path that does not need the database.

**The conditional commitment (D8).** An alert that received 202 is not lost as long as PostgreSQL does not lose committed data. What PostgreSQL can lose depends on how it is run:

| Setup | What can be lost |
| --- | --- |
| HA profile with one synchronous standby (recommended) | Nothing that was committed: recovery point objective 0 |
| HA profile with only asynchronous standbys | Transactions committed within the replication lag at the moment of failover, including alerts that received 202 |
| Single profile | Everything committed after the last archived WAL segment, if the data directory is lost. The recovery point follows the WAL archive interval |

The project does not promise more than this. An alert that never received 202 was never accepted; keeping it is the job of the retry logic of the source.

**Break-glass channel.**

- The break-glass channel is configured statically, in the configuration file or the environment, together with its credential. It reads nothing from the database.
- When a replica has been unable to use the database for 60 seconds, it sends a warning through the break-glass channel. The target is that the message arrives within 90 seconds of the start of the outage (EXC-356).
- When the database is usable again, a second message says so.
- The message states that paging is down. It carries no alert content, because no alert is accepted during the outage.
- Replicas cannot coordinate without the database, so each replica sends its own message. Proposed: this duplication is accepted.
- Whether an installation must configure the break-glass channel is owner decision Q11. The recommendation is not to block startup, to warn in four places, and to fail the production-ready checklist without it.
- The break-glass channel is separate from the dead-man check of ADR-0022: the canary stops when the hot path stops, and an external service notices. Break-glass covers the database; the dead-man also covers a dead process.

**Storm protection on recovery.**

- After an outage, many timers are overdue at once. The engine does not replay each missed escalation step.
- Overdue steps of one alert group are merged. Each group that is still firing produces exactly one notification per person (EXC-360, tested with a 10-minute outage).
- A group that was acknowledged or resolved before the outage produces nothing. The notifier still checks that the group is firing just before it sends (see [ADR-0006](0006-notification-delivery-semantics-and-idempotency-key.md)).
- Proposed mechanism, built in EXC-360: the engine handles all overdue steps of a group in one transaction, continues from the latest one, and creates notifications for the union of their targets. That step gets its whole wait. The event log names the steps that were merged. A page of an earlier step that still waits is replaced, and one that the notifier has sent in the meantime counts, so it does not matter which role is back first (rows E38 and E39 of the [decision table](../specs/escalation-decision-table.md)).

**Start after a restore.**

- A database restored from a backup holds pending notifications and timers from the time of the backup. Sending them would page people about alerts that may be hours old.
- With the flag `--after-restore`, pending work older than 15 minutes is quarantined and not sent (EXC-360, tested with a 2-hour-old backup). Quarantined rows stay in the database for review.
- Proposed: the flag belongs to `serve` and applies once, at the first start after the restore.

**Failure and expected behaviour.**

| # | Failure | Expected behaviour | How the operator learns of it |
| --- | --- | --- | --- |
| 1 | PostgreSQL is unreachable (down, network cut, pooler down) | `ingest` answers 503 with `Retry-After: 5` and stores nothing. `api` answers 503 with a problem document (ADR-0014). `engine` and `notifier` do no work and keep no state in memory | Break-glass message after 60 seconds; the canary stops, so the external dead-man check alerts |
| 2 | PostgreSQL comes back after an outage | Roles reconnect without a restart. Overdue steps are merged: one notification per person for each group still firing. Notifications that were pending are sent once | Break-glass recovery message; the outbox age metric falls |
| 3 | The outage lasts longer than the alert source keeps retrying | Alerts the source gave up on never received 202 and are not in the system. This is outside the commitment | The source's own delivery errors; the ingest success SLI |
| 4 | The connection drops after the commit was sent and before the answer arrived | `ingest` cannot prove the commit and answers 503. The source retries. If the first write did commit, the event exists twice and the fingerprint rule folds it into one alert group (ADR-0007) | Nothing to do; visible as a 503 in the ingest metric |
| 5 | The database is lost between a provider call and the write of the result | The `sending` lease expires and the row is sent again after recovery. Duplicates do not exceed the requests in flight (ADR-0006) | Break-glass message as in row 1 |
| 6 | PostgreSQL is slow | Each role has its own `statement_timeout`. A write in `ingest` that exceeds it is rolled back and answered with 503. A slow `api` query cannot use up `ingest` connections ([ADR-0002](0002-process-topology-four-roles.md)) | The latency and escalation lateness SLIs; break-glass only when no statement succeeds for 60 seconds |
| 7 | The connection pool of one role is exhausted | Only that role degrades. `ingest` answers 503 instead of queueing without limit; other roles keep working | Pool metrics per role |
| 8 | Writes fail while reads work (disk full, read-only node) | Same as row 1 for every write path. `ingest` answers 503. Read-only API calls may still succeed | Break-glass message (proposed and built: the health check creates a temporary table and writes to it, which needs a new page on the disk); the disk alert rule (EXC-362) |
| 9 | A connection hangs without an error | TCP keepalive and `statement_timeout` end it. If a proxy or a pooler keeps the connection alive, the server gives up 5 seconds after the limit of the statement (EXC-356). Transaction-level advisory locks and row locks are released with the session, and another replica takes the work (see [ADR-0005](0005-leaderless-timers-and-periodic-work.md)) | A lease holder metric (EXC-361) |
| 10 | Failover to a synchronous standby | Rows 1 and 2 for the length of the failover. No alert that received 202 is lost. Proposed target from ADR-0005: timer error p99 under 15 seconds after a failover | Break-glass message if the failover takes more than 60 seconds |
| 11 | Failover to an asynchronous standby | Rows 1 and 2, and the commitment does not hold: the last committed transactions can be missing. A lost alert is not paged; a lost acknowledgement leads to a repeated page; a lost `sent` mark leads to a duplicate send | The installation guide states this for the setup; no automatic detection |
| 12 | The database is restored from a backup | The operator starts with `--after-restore`. Pending work older than 15 minutes is quarantined. Everything committed after the backup is gone, as the Single profile row above says | The operator did the restore; quarantined rows are listed for review |
| 13 | The schema found at start is too old or too new, for example after a restore | The binary refuses to start, with a clear message (see [ADR-0031](0031-database-migrations.md)) | Start-up error |
| 14 | PostgreSQL is unreachable when the process starts | Proposed and built in EXC-356: the process stays up, treats it as row 1, and keeps retrying. `ingest` and `api` listen from the start and answer 503. The sources do not decide this | Break-glass message after 60 seconds |

The diagram shows how one replica moves between the states of rows 1 and 2.

```mermaid
stateDiagram-v2
    [*] --> Healthy
    Healthy --> Unavailable: database cannot be used
    Unavailable --> Healthy: usable again within 60 seconds
    Unavailable --> Reported: 60 seconds without the database
    Reported --> Recovering: database usable again
    Recovering --> Healthy: overdue steps merged, recovery message sent
    note right of Unavailable
        ingest and api answer 503 with Retry-After
        engine and notifier do no work
    end note
    note right of Reported
        break-glass warning sent
    end note
```

**Delivery by milestone.** At alpha (M1a) only principle 2 is in place: the event is written before 202 is returned (EXC-113). The 503 behaviour and the break-glass channel (EXC-356), storm protection and `--after-restore` (EXC-360), the nightly fault injection suite (EXC-391) and the runbooks (EXC-417) arrive at beta (M1b).

**Open points.**

- Which kinds of channel can serve as break-glass, and whether the warning repeats while the outage lasts. Proposed and built in EXC-356: a Telegram chat, with a bot of its own if wanted, and one warning for each outage.
- Whether a restore can be detected when the operator forgets `--after-restore`.
- The value of `Retry-After` on `api` responses. The sources fix 5 seconds for ingest only. Proposed and built: 5 seconds too.

## Consequences

- During an outage the system accepts no alert and pages nobody. It reports this within a target of 90 seconds instead of failing silently.
- "No alert lost" becomes a statement an operator can check against their own PostgreSQL setup. The unconditional wording in the design documents must be replaced; that edit is task EXC-031.
- An alert source that retries for a shorter time than an outage lasts loses alerts. The installation guide must give the retry settings for Alertmanager and Grafana.
- A synchronous standby trades availability for durability: when the standby is away and PostgreSQL waits for it, commits block and ingest answers 503.
- After an outage a person gets one page per firing group, not one per missed step. Some escalation steps are skipped on purpose, and the event log of the group must record that.
- A late page is still sent after a short outage; only `--after-restore` holds work back.
- The break-glass credential lives in the configuration file, outside the envelope encryption of ADR-0020, because that encryption keeps its data in the database.
- Every row of the table needs an automated scenario with assertions on loss, duplicates and latency (EXC-391).

## Alternatives considered

| Alternative | Why it was not chosen |
| --- | --- |
| A disk buffer in `ingest` for use while the database is down | It creates a second place that holds state outside PostgreSQL; the roadmap rejects it |
| Answer 202 and hold the event in memory | A crash loses an alert that was acknowledged to the source |
| Keep the unconditional promise "never loses an alert" | Not true with an asynchronous standby or on the Single profile (D8) |
| Require a synchronous standby for every installation | Rules out the Single profile, the first profile to be labelled usable in production (v0.4.0) |
| Replay every overdue escalation step on recovery | A storm of stale pages, the failure D21 describes |
| Drop all overdue work on recovery | Groups that are still firing would never be paged |
| Break-glass settings stored in the database | They are unreadable exactly when they are needed |
| A second database or a broker as a fallback path | A second required dependency (ADR-0028) |
