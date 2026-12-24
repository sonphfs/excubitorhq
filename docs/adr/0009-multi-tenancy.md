# ADR-0009: Multi-tenancy

## Status

Proposed, 2026-12-24. This ADR prepares backlog task EXC-095 (milestone M0). Acceptance needs the project owner's approval of decision Q7, due 2027-01-15, because "one organization per installation until 1.0" is part of that package. The checks are built in EXC-114 (M0) and EXC-377 (M1b). The query check and the schema check for S1, S2 and S4 exist; [store.md](../store.md) describes them.

## Context

The original design put `organization_id` on every table and said that multi-tenancy could be added later with no migration. The architecture and security reviews called this an overstatement (design correction D24). A column alone does not isolate anything:

- A foreign key on `id` alone lets a row of organization A point to a row of organization B.
- A unique key on `name` alone stops two organizations from using the same name, and tells one organization that the other has taken it.
- One query without the filter returns another organization's rows. The threat model lists this as IDOR across organizations.

No milestone in the roadmap delivers multi-tenancy. The risk register records the cost of that as W9: service providers and companies with several units cannot share one installation.

## Decision

**One organization per installation until 1.0.**

- An installation has exactly one row in `organization`. It is created during installation.
- No API, CLI command or web screen creates a second organization.
- The database does not forbid a second row. The isolation test of EXC-377 needs two organizations and inserts the second one directly.
- The organization of a request comes from the authenticated principal: session, API token, integration token or linked chat identity. It is never taken from a request parameter.

**Schema rules.** A "domain table" is every table created by the project's own migrations, except `organization`. Tables that belong to goose and to River are exempt and are named in an allowlist file.

| Rule | Statement |
| --- | --- |
| S1 | Every domain table has a column `organization_id` that is `NOT NULL` and references `organization` |
| S2 | Every primary key, unique constraint and unique index on a domain table has `organization_id` as its first column. This includes partial indexes such as the one in [ADR-0007](0007-deduplication-fingerprint-and-event-ordering.md) |
| S3 | Every domain table has a key on exactly (`organization_id`, `id`), so that other tables can reference it. A partitioned table adds its partition key ([ADR-0010](0010-partitioning-and-retention-of-alert-event.md)) |
| S4 | Every foreign key between two domain tables is composite and uses the child's own `organization_id` on the child side and the parent's `organization_id` on the parent side |
| S5 | A nullable reference keeps `organization_id` non-null. `ON DELETE SET NULL` names only the reference column, which PostgreSQL 15 and later allow |

The shape, with names that schema v0 (EXC-103) may change:

```sql
CREATE TABLE service (
    organization_id uuid NOT NULL REFERENCES organization (id),
    id              uuid NOT NULL,
    team_id         uuid NOT NULL,
    name            text NOT NULL,
    PRIMARY KEY (organization_id, id),
    UNIQUE (organization_id, name),
    FOREIGN KEY (organization_id, team_id) REFERENCES team (organization_id, id)
);
```

With S4 a service of organization A cannot reference a team of organization B: the database rejects the row.

**Query rules.**

| Rule | Statement |
| --- | --- |
| Q1 | `organization_id` is the first parameter of every sqlc query (EXC-114) |
| Q2 | Every domain table named in a query is filtered by that parameter, or joined on `organization_id` to a table that is |
| Q3 | Dynamic filters written by hand go through one helper that adds the organization predicate |
| Q4 | A query that cannot take the parameter carries an annotation and appears in an allowlist. It must return `organization_id`, and the code that follows must use it |

Q4 is a proposal. The backlog says "every query", but some queries run before the organization is known or across all organizations: finding an integration by its token hash, finding a session, and the scans that claim due timers, inbox batches and outbox rows ([ADR-0003](0003-hot-path-queue-on-domain-tables.md)). The allowlist is expected to stay short and is protected by `CODEOWNERS`.

**How a machine checks the rules.**

| Check | What it does | Task |
| --- | --- | --- |
| Schema check | A test applies all migrations to an empty database and reads the PostgreSQL catalogs. It fails on any table, key or foreign key that breaks S1 to S5. It runs on every PostgreSQL version of the CI matrix | EXC-095, EXC-114 |
| Query check | CI fails on a sqlc query that breaks Q1 or Q2 and is not in the allowlist. The tool is chosen in EXC-114 | EXC-114 |
| Isolation test | Data for two organizations; every endpoint is scanned; organization A cannot read or change a resource of B | EXC-377 |

Each check keeps one sample that must fail, so that a check that stops working is noticed.

**Row-level security is deferred.** No `CREATE POLICY` statement is written before a later ADR decides it. The reasons:

- With one organization, a policy protects nothing and still costs on every query.
- Each transaction would have to set the organization with `SET LOCAL`, on every pool and behind PgBouncer in transaction mode.
- The worker scans read across organizations and would need a role that bypasses the policies.
- S1 to S5 keep the way open: policies can be added on the existing `organization_id` columns without changing keys.

**What is not promised.** This ADR does not promise that several organizations can be switched on without further work. At least these would still be needed: row-level security or an equivalent second barrier, limits and rate limits per organization, key separation per organization ([ADR-0020](0020-secret-and-token-management.md)), chat bots and tokens per organization, and protection against one organization using up shared capacity.

### Open points

- **S1 against schema v0.** In the draft [schema v0](../design/schema-v0.md) only 5 tables reference `organization` directly. The others reach it through a composite foreign key to a parent, and `alert_event` has no foreign key at all ([ADR-0010](0010-partitioning-and-retention-of-alert-event.md)). Either the schema adds the direct reference, or S1 accepts a reference through a parent.
- **S3 against schema v0.** `team_member`, `schedule_layer_member`, `idempotency_key` and `chat_consumer_lease` have no `id` column and use a natural key that starts with `organization_id`. Either they get an `id`, or S3 applies only to tables that other tables reference.
- **Lookup by token hash.** S2 puts `organization_id` first in the unique index on a token hash, so the lookup before the organization is known (Q4) uses a second, non-unique index on the hash alone. [ADR-0020](0020-secret-and-token-management.md) speaks of a lookup through a unique index.

## Consequences

- A reference across organizations is a database error instead of a bug waiting for a code review to find it.
- The CI checks exist from M0, before most queries are written. The quality gate "lint blocks any query without `organization_id`" depends on them.
- Every unique index is wider by one column. With one organization that column holds a single value. The cost in index size and write time is not measured.
- Every foreign key has two columns, and every join names `organization_id`. This is more to write and is easy to get wrong without the checks.
- Renaming or re-keying an organization is not supported.
- Users who need several organizations before 1.0 must run several installations (risk W9).
- Background jobs carry `organization_id` in their arguments, because River's tables are outside the rules ([ADR-0004](0004-scope-of-river.md)).

## Alternatives considered

| Alternative | Why it was not chosen |
| --- | --- |
| `organization_id` column only, no rules on keys (original design) | Does not isolate: references and unique keys cross organizations (D24) |
| No `organization_id` until multi-tenancy is needed | Adding it later rewrites every table, key and query |
| Row-level security now | Cost and complexity with nothing to protect while there is one organization; see the reasons above |
| A constraint that allows only one row in `organization` | The isolation test needs two organizations (EXC-377) |
| One database or one PostgreSQL schema per organization | Multiplies migrations and connection pools; no benefit with one organization |
| Full multi-tenancy before 1.0 | Not in any milestone; it would take time from the paging core |
