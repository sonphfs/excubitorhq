# ADR-0005: Leaderless timers and periodic work

## Status

Proposed, 2026-12-24. Acceptance is tracked by task EXC-093 (milestone M0) and depends on the spike EXC-091. Timing targets below are not measured.

## Context

Escalation depends on timers: wait N minutes, then page the next step. The original design named two mechanisms without choosing between them: scheduled jobs in River, and a leader elected with a PostgreSQL advisory lock.

The architecture review found:

- A session-level advisory lock does not work through PgBouncer in transaction mode.
- A hung leader keeps its lock until the TCP connection times out. During that time no escalation fires.
- River's scheduled jobs are promoted by a leader on a cycle. The default is believed to be about 5 seconds; this is not verified for v0.51.3.

## Decision

No leader is needed for correctness.

- Timers live in the table `alert_group_timer`, with the columns `group_id`, `kind`, `due_at` and `executed_at`.
- Timer kinds: escalation step, snooze expiry, acknowledgement expiry, silence expiry, end of an out-of-hours hold.
- Every `engine` replica scans the table once per second and claims due rows with `FOR UPDATE SKIP LOCKED`.
- The first escalation step creates its notifications inside the transaction that opens the alert group. It does not wait for a timer.
- An acknowledgement cancels pending steps by deleting timer rows in the same transaction.
- Periodic work that must run once per tick uses `pg_try_advisory_xact_lock`, a transaction-level lock that works through PgBouncer in transaction mode.
- The Telegram long-polling consumer holds a lease stored in the database (see [ADR-0018](0018-chat-model-telegram-and-slack.md)).

Proposed timing targets, to be confirmed by measurement: timer error p99 under 2 seconds; under 15 seconds after a failover.

## Consequences

- If a replica dies in the middle of a tick, another replica handles the timer in the next cycle. Task EXC-190 tests this.
- Works behind PgBouncer in transaction mode and on managed PostgreSQL.
- Timers are ordinary rows, so tests can advance a fake clock and check each escalation step (see ADR-0012, planned, for the clock source).
- The 1-second scan is a constant load on the database, even when nothing is due. Its cost is not measured yet.
- The project owns the timer code and its tests.

## Alternatives considered

| Alternative | Why it was not chosen |
| --- | --- |
| River scheduled jobs | Depends on River's leader and promotion cycle; cancelling on acknowledgement is not a single-row delete |
| In-memory timers (`time.AfterFunc`) | Lost on restart; replicas cannot share them |
| Leader election with a session-level advisory lock | Breaks through PgBouncer; a hung leader blocks escalation |
| Raft or etcd | A second required dependency |
