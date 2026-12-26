# ADR-0031: Database migrations

## Status

Proposed, 2026-12-24. The plan has no separate ADR task for this decision; the work is in tasks EXC-111 (M0), EXC-252, EXC-253 and EXC-271 (M1a) and EXC-411 (M1b). The `migrate` command (EXC-111), its lock, the version check and the automatic run (EXC-252) exist.

## Context

The original design said migrations run automatically at startup. It also described 2 replicas and a 99.95% availability target. Together these fail in three ways:

- **Race.** Two replicas starting at once both try to migrate.
- **Version skew.** During a rolling upgrade an old binary runs against a new schema.
- **Locking.** A DDL statement that waits for a lock on `alert_event` blocks ingest behind it.

The original design also named no migration tool. The stack review compared four on 2026-12-24:

| Tool | Latest | License | Note |
| --- | --- | --- | --- |
| goose | v3.30.2 (2026-11-25) | MIT | Usable as a Go library; SQL files embedded in the binary; Go migrations possible |
| golang-migrate | v4.20.1 (2026-09-09) | MIT | Most widely used; a failed migration leaves a "dirty" state to fix by hand |
| atlas | v1.4.0 (2026-11-17) | Apache-2.0 (repository) | Declarative; an extra external tool; terms of the released binary are not verified |
| tern | v2.4.3 (2026-08-23) | MIT | Small; smaller community |

River has its own migrations (`rivermigrate`) that must run alongside the project's.

## Decision

- **Tool.** goose, embedded in the binary, together with `rivermigrate`.
- **Separate command.** Migrations run with an explicit `migrate` command. `serve` does not migrate, except as the next point says.
- **Auto-run only for single-process installations.** It is off by default, and `EXCUBITOR_AUTO_MIGRATE=true` turns it on for a process with all roles. It does nothing if another server is connected to the database.
- **Lock.** `migrate` takes an advisory lock, so two processes starting together migrate exactly once. It asks for the lock once a second: a statement that waits would hold up `CREATE INDEX CONCURRENTLY`.
- **Short `lock_timeout`.** A DDL statement fails fast instead of queueing ingest behind it. The limit is 2 seconds, less than the 5 seconds that a statement of ingest may take, so that an alert which waits meanwhile is still accepted.
- **Expand and contract.** A release may add; removal comes in a later release. Binary N-1 must run correctly on schema N.
- **Schema version check.** The binary refuses to start when the schema is too new or too old, with a clear message. Too old means that a migration of the binary is missing. Too new is not the same as newer, or binary N-1 could not run on schema N: the function `schema_oldest_version()` in the database returns the number of the migration that a binary must have at least, and one without it refuses to start. A migration that removes something raises it to the last migration of the first release that does not use the thing any more.
- **DDL lint.** CI blocks a pull request with `DROP COLUMN` in the same release as its last use, or an index created without `CONCURRENTLY`. The rules are in the [migration policy](../migration-policy.md), and `tools/check/ddl.py` checks them (EXC-253, proposed).

Delivery by milestone: M0 has only a thin `migrate` command over goose (EXC-111). The lock, the version check and a minimal upgrade test land in M1a (EXC-252, EXC-271). The full upgrade test lands in M1b (EXC-411).

The flowchart shows what `migrate` and `serve` do at start, and how a release is rolled out.

```mermaid
flowchart TD
    subgraph m["migrate command"]
        m1(["migrate starts"]) --> m2{"Advisory lock<br/>acquired?"}
        m2 -->|"no, another process migrates"| m3["Wait, then verify<br/>the schema version"]
        m2 -->|"yes"| m4["Run goose and rivermigrate<br/>with a short lock_timeout"]
        m4 --> m5{"DDL blocked longer<br/>than lock_timeout?"}
        m5 -->|"yes"| m6(["Fail fast. Ingest is not queued<br/>behind the DDL. Retry later"])
        m5 -->|"no"| m7(["Schema at version N.<br/>Release the lock"])
    end
    subgraph s["serve command"]
        s1(["serve starts"]) --> s2{"Schema version within the<br/>range this binary supports?"}
        s2 -->|"too old or too new"| s3(["Refuse to start<br/>with a clear message"])
        s2 -->|"yes"| s4(["Serve"])
    end
    subgraph r["Rolling out release N"]
        r1["1. Expand: migrate to schema N.<br/>Additions only"] --> r2["2. Binary N-1 keeps running<br/>correctly on schema N"]
        r2 --> r3["3. Replace binaries with N,<br/>one replica at a time"]
        r3 --> r4["4. Contract: removals ship<br/>in a later release"]
    end
```

## Consequences

- Upgrading a multi-replica installation is two steps: run `migrate`, then roll the binaries.
- Rolling upgrades are possible because N-1 runs on schema N.
- A schema change that removes something takes two releases.
- From the alpha release candidate on, every pull request with a migration runs an upgrade test from the previous release.
- The M1b test starts two replicas together 50 times and sends alerts during the upgrade; none may be lost.
- Tests run migrations once into a template database, and each test gets its own database from that template.

## Alternatives considered

| Alternative | Why it was not chosen |
| --- | --- |
| Auto-migrate at every startup | Races between replicas; old binaries on a new schema |
| golang-migrate | The "dirty" state after a failed migration needs manual repair |
| atlas | Adds an external tool and a commercial model to the release path |
| tern | Smaller community; no advantage over goose here |
| No expand and contract rule | Rolling upgrades would break whenever a column is dropped |

Sources: [goose](https://github.com/pressly/goose), [golang-migrate](https://github.com/golang-migrate/migrate), [atlas](https://github.com/ariga/atlas), [tern](https://github.com/jackc/tern).
