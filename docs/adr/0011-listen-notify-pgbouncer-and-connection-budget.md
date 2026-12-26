# ADR-0011: LISTEN/NOTIFY, PgBouncer and connection budget

## Status

Proposed, 2026-12-25. Written with task EXC-196 (milestone M1a), which built the budget. The hints and the poll-only mode exist since EXC-150. No benchmark has confirmed the numbers.

## Context

The hot path uses tables of PostgreSQL as queues ([ADR-0003](0003-hot-path-queue-on-domain-tables.md)). Three questions follow:

- How does a role learn of new work quickly without asking all the time?
- What still works behind PgBouncer in transaction mode, where each transaction can get another connection? `LISTEN`, session locks and named prepared statements do not.
- How many connections does a replica take? Each one is a process of PostgreSQL, and the default limit is 100. With one shared pool, slow queries of one role can take all of them ([ADR-0002](0002-process-topology-four-roles.md)).

## Decision

**`NOTIFY` is only a hint.** A statement that inserts work also calls `pg_notify`. A lost hint costs at most one poll interval, because every loop also polls once a second. No code may rely on a hint for correctness.

**Poll-only mode.** `EXCUBITOR_DATABASE_POLL_ONLY=true` turns off `LISTEN`, named prepared statements and the parameter `statement_timeout`. Locks belong to a transaction, never to a session, so they work in both modes.

**Budget.** Each role has its own pool. A process with all roles takes up to 25 connections:

| Role | Pool | For `LISTEN` | Limit for a statement | Why |
| --- | ---: | ---: | --- | --- |
| `ingest` | 8 | 0 | 5 s | Two writers and one short query for each request. An early 503 makes the source try again |
| `engine` | 5 | 1 | 10 s | A few loops. Dropping a partition can take longer |
| `notifier` | 3 | 1 | 5 s | Up to 10 sends at once, but no connection is held while a provider answers |
| `api` | 6 | 0 | 10 s | Queries of people, the least predictable ones |
| `main` | 1 | 0 | 4 s | In every process: the check of the break-glass channel ([ADR-0033](0033-postgresql-failure-model.md)), which must not wait for a pool that is used up |

- The numbers are constants in `cmd/excubitor/pools.go`, not settings. A test compares them with the table for operators in [running](../running.md).
- A role that runs in a process of its own takes only its own part.
- A benchmark tunes the numbers. Until then they are a proposal.

**Connections that are dead (EXC-361).** The numbers are proposed.

- A transaction that does nothing for 5 seconds is ended (`idle_in_transaction_session_timeout`), so a replica that hangs or is cut off does not keep its locks.
- Both sides use TCP keepalive: a probe after 5 quiet seconds, then every 2, and the end after 2 without an answer. Data that nobody confirms ends the connection after 10 seconds (`TCP_USER_TIMEOUT`, on Linux only).
- Connecting to a host takes at most 5 seconds, unless the URL sets `connect_timeout`.
- In poll-only mode the server sets only its own side of this. PostgreSQL then talks to PgBouncer.

## Consequences

- A slow query in the role `api` cannot use up the connections of `ingest`. A test holds every `api` connection with a query of 60 seconds and sends alerts meanwhile.
- Separate pools do not separate the load on the database itself. Heavy queries still share its CPU and disk.
- The default of 100 connections is enough for 2 replicas, with room for an upgrade. More replicas need a higher `max_connections` or PgBouncer.
- In poll-only mode the operator has to set the limit for statements with `ALTER ROLE`, one value for all roles.
- In poll-only mode an alert can reach a person up to about 2 seconds later.

## Alternatives considered

| Alternative | Why it was not chosen |
| --- | --- |
| One pool for all roles | A slow query on any path can stop paging |
| `NOTIFY` as the queue | A notification is lost if nobody listens, and it does not pass PgBouncer in transaction mode |
| Poll only, without hints | Simpler, but each stage adds up to a second |
| A setting for each pool size | Eight more settings before anyone has a number to put in. They can come with the benchmark |
