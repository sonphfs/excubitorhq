# Migration policy

What a change of the database schema may do, so that an upgrade does not stop the server or break the release before it. The decision is [ADR-0031](adr/0031-database-migrations.md), and this is the document of backlog task EXC-253.

> **Status: Proposed, 2026-12-26.** There is no release yet. Migrations up to `00024` are older than these rules and stay as they are: no installation has data that they could harm.

## Expand and contract

During an upgrade the binaries of the last release (N-1) run on the schema of the new one (N). After a rollback they do so for longer. So a release may add things, and a later one takes them away:

| Release | Schema | Code |
| --- | --- | --- |
| N, expand | Adds the new column, table or index | Writes the new and the old, reads whichever is filled |
| N, or a later one | Fills the new column for old rows, in small parts | Reads only the new |
| N+1, still nothing removed | | Does not touch the old any more |
| N+2, contract | Removes the old | |

Steps can share a release as long as this holds: **the last release that needs something is older than the last release before its removal.**

## Rules

`make check` runs [ddl.py](../tools/check/ddl.py), and CI fails if a migration breaks one of the rules marked "Checked". It reads only the part `Up`, and not the body of a function or a `DO` block.

| Rule | Why | |
| --- | --- | --- |
| Do not drop or rename a table or a column, or change the type of a column, while the last release needs it | Its queries fail | Checked |
| Do not make a column `NOT NULL`, drop its default, or add one that is `NOT NULL` without a default | The last release inserts rows without it | Checked |
| Build an index on an existing table with `CONCURRENTLY` | A normal build stops all writes to the table until it is done, and with them the ingest of alerts | Checked |
| A file with `CONCURRENTLY` starts with `-- +goose NO TRANSACTION` and has nothing else in it | PostgreSQL refuses it in a transaction. Without one, a file that fails in the middle stays half done | Checked |
| Never change a file that was released | Installations that have it do not run it again | Review |
| Narrow a `CHECK` or add `UNIQUE` only when the last release keeps to it | Its writes fail | Review |
| On a large table, add a constraint as `NOT VALID`, and validate it in a later file | The check of all rows holds a lock | Review |
| Change many rows in small parts, from the server and not in a migration | One large `UPDATE` holds its locks until the end | Review |

Widening a `CHECK`, dropping a constraint and `DROP NOT NULL` are additions: the last release does not notice them.

`excubitor migrate` waits at most 2 seconds for a lock and then fails, so a migration cannot hold up the server for long by waiting. Run it again later.

## Remove something

Name the first release whose code does not need it any more:

```sql
-- +goose Up
-- contract: not needed since v0.3.0
ALTER TABLE users DROP COLUMN nickname;
CREATE OR REPLACE FUNCTION schema_oldest_version() RETURNS bigint LANGUAGE sql IMMUTABLE AS 'SELECT 31::bigint';
```

The function tells older binaries to refuse to start. Here `31` is the last migration of v0.3.0: binaries from v0.3.0 on have it and go on, and those before it stop. The number of the file itself would also stop the last release, in the middle of a rolling upgrade.

The check passes only if the tag `v0.3.0` exists and the number fits it. A later file never lowers the number: if the last one names v0.3.0, the next one names v0.3.0 or a later release. So a removal cannot be in the same release as the last use. Whether the release really does not need the column is for the review: look at the queries in `internal/store/queries` at that tag, also those with `SELECT *`.

## Add an index

```sql
-- +goose NO TRANSACTION
-- +goose Up
DROP INDEX CONCURRENTLY IF EXISTS notification_user_idx;
CREATE INDEX CONCURRENTLY notification_user_idx ON notification (organization_id, user_id);

-- +goose Down
DROP INDEX CONCURRENTLY notification_user_idx;
```

The first line helps the second try: a build that fails leaves an invalid index with that name.

An index on a table that the same file creates needs none of this. PostgreSQL cannot build an index of the partitioned table `alert_event` with `CONCURRENTLY`. Create it with `ON ONLY alert_event`, build it `CONCURRENTLY` on each partition in another file, and attach those.

## Why a check of our own

Tools compared on 2026-12-26 against the two checks that EXC-253 asks for:

| Tool | Result |
| --- | --- |
| [squawk](https://github.com/sbdchd/squawk) v2.77.0, Apache-2.0 or MIT | Tried on the first 26 migrations. Finds both cases, and knows that a new table needs no `CONCURRENTLY`. But it does not know the format of goose: 72 of its 188 findings were in the part `Down`. It cannot tell a removal that is due from one that is too early |
| [atlas](https://atlasgo.io/versioned/lint) v1.4.0 | Not tried. Since v0.38 `atlas migrate lint` needs a paid plan, according to its documentation |
| [eugene](https://github.com/kaaveland/eugene) 0.8.5, MIT | Not tried. Small project with few users |
| `tools/check/ddl.py` | Chosen. About 130 lines in the style of the other checks. Knows goose, new tables and releases, and adds no dependency |

The own check reads SQL with patterns, not with a parser, so unusual SQL can get past it. If that happens, or if more rules are wanted, run squawk on the parts `Up` in addition: it has rules for locks and constraints that are only reviewed here.
