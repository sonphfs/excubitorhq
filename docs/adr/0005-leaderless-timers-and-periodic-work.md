# ADR-0005: Leaderless timers and periodic work

## Status

Proposed, 2026-12-24. Acceptance is tracked by task EXC-093 (milestone M0) and depends on the spike EXC-091. The timer table, its scan and the lock for periodic work exist in code since EXC-190 (2026-12-25): `internal/app/engine/timers.go`, `internal/store/timer.go` and `internal/platform/db/lock.go`. Escalation steps use it since EXC-191, the end of a snooze and of an acknowledgement since EXC-192. The timing targets below are not measured.

## Context

Escalation depends on timers: wait N minutes, then page the next step. The original design named two mechanisms without choosing between them: scheduled jobs in River, and a leader elected with a PostgreSQL advisory lock.

The architecture review found:

- A session-level advisory lock does not work through PgBouncer in transaction mode.
- A hung leader keeps its lock until the TCP connection times out. During that time no escalation fires.
- River's scheduled jobs are promoted by a leader on a cycle. The default is believed to be about 5 seconds; this is not verified for v0.51.3.

## Decision

No leader is needed for correctness.

- Timers live in the table `alert_group_timer`, with the columns `alert_group_id`, `kind`, `due_at` and `executed_at`.
- Timer kinds: escalation step, snooze expiry, acknowledgement expiry, silence expiry, end of an out-of-hours hold.
- Every `engine` replica scans the table once per second and claims due rows with `SKIP LOCKED`. The scan is a loop of its own, so a full inbox does not make a timer late.
- Each timer has its own transaction. It holds the change that the timer makes and the mark `executed_at`, so both happen or neither.
- A claim locks the alert group together with the timer, and never waits. If somebody else holds the group, the timer is left for the next second. A change of the group locks it first and its timers after that, so the two cannot block each other.
- A timer that fails does not hold up the others. It is tried again in every scan, and logged once per minute.
- A replica scans only for the kinds that it knows. During an upgrade an old replica leaves the new kinds to the new ones.
- The first escalation step creates its notifications inside the transaction that opens the alert group. It does not wait for a timer.
- An acknowledgement cancels pending steps by deleting timer rows in the same transaction.
- Periodic work that must run once per tick uses `pg_try_advisory_xact_lock`, a transaction-level lock that works through PgBouncer in transaction mode. A replica that does not get it goes on without waiting. The lock only stops two replicas at the same moment, so the work must be safe to repeat.
- The Telegram long-polling consumer holds a lease stored in the database (see [ADR-0018](0018-chat-model-telegram-and-slack.md)).

Proposed timing targets, to be confirmed by measurement: timer error p99 under 2 seconds; under 15 seconds after a failover.

The sequence below shows two `engine` replicas scanning the same timer table without a leader.

```mermaid
sequenceDiagram
    participant A as engine replica A
    participant DB as PostgreSQL
    participant B as engine replica B
    participant R as Responder via api

    Note over A,B: Both replicas scan once per second
    A->>DB: SELECT due timers FOR UPDATE SKIP LOCKED
    DB-->>A: timer row T (escalation step 2)
    B->>DB: SELECT due timers FOR UPDATE SKIP LOCKED
    DB-->>B: no rows, T is locked and skipped
    A->>DB: INSERT notifications of step 2, set executed_at on T, INSERT timer for step 3
    A->>DB: COMMIT
    Note over A,DB: If A dies before COMMIT, the lock is released and B claims T on its next scan

    R->>DB: acknowledge: update alert_group, DELETE pending timers, COMMIT
    A->>DB: SELECT due timers FOR UPDATE SKIP LOCKED
    DB-->>A: no rows, step 3 never runs
```

## Consequences

- If a replica dies in the middle of a tick, another replica handles the timer in the next cycle. Task EXC-190 tests this.
- Works behind PgBouncer in transaction mode and on managed PostgreSQL.
- Timers are ordinary rows, so tests can advance a fake clock and check each escalation step (see [ADR-0012](0012-time-source-and-simulated-time.md) for the clock source).
- The 1-second scan is a constant load on the database, even when nothing is due. With 1,000 pending timers and none of them due, the query itself took under 0.1 ms on a laptop, with a database in memory. The load on a real installation is not measured.
- One replica executed 1,000 timers that fell due together in 0.8 seconds, on the same laptop. They run one after the other, and a second replica shares the work.
- A replica whose machine disappears from the network, or that hangs, keeps its locks until PostgreSQL ends its transaction. That happens after 5 seconds without a statement, or when TCP keepalive finds the other side gone, after about 10 seconds (EXC-361, [ADR-0011](0011-listen-notify-pgbouncer-and-connection-budget.md)). What the replica had not committed is undone, and another one does it.
- The project owns the timer code and its tests.

## Alternatives considered

| Alternative | Why it was not chosen |
| --- | --- |
| River scheduled jobs | Depends on River's leader and promotion cycle; cancelling on acknowledgement is not a single-row delete |
| In-memory timers (`time.AfterFunc`) | Lost on restart; replicas cannot share them |
| Leader election with a session-level advisory lock | Breaks through PgBouncer; a hung leader blocks escalation |
| Raft or etcd | A second required dependency |
