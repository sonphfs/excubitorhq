# Conventions for queries and transactions

Everything about business data goes through the package `internal/store`. It is the only place with SQL, apart from the migrations.

## Add or change a query

1. Write it in `internal/store/queries/<area>.sql`, with a line `-- name: DoSomething :one` above it ([sqlc query annotations](https://docs.sqlc.dev/en/stable/reference/query-annotations.html)).
2. Run `make generate`. It needs [sqlc](https://docs.sqlc.dev/en/stable/overview/install.html) 1.31.1 and writes `internal/store/gen`. Commit the result; never edit it.
3. Call it from a method in `internal/store`. The generated types do not leave this package.
4. Test the method on a real database with `dbtest` ([testing.md](testing.md)).

## Rules

| Rule | Checked by |
| --- | --- |
| `organization_id` is the first parameter of every query | `make check` |
| Every table in a query is limited to that organization, directly or by a join on `organization_id`. With several tables, each has an alias | `make check` |
| A query that must run before the organization is known has a line with its reason in `ALLOWED` in `tools/check/orgquery.py`. Today these are the three queries that find a session or a token | Review |
| No query reads the clock. The time is an argument | `make check` |
| No SQL in the Go files of `store` | `make check` |
| The generated code matches the queries and the migrations | `make generate-check` |
| Every table has a non-null `organization_id`; keys and foreign keys include it | A database test |

The first two come from [ADR-0009](adr/0009-multi-tenancy.md), the clock rule from [ADR-0012](adr/0012-time-source-and-simulated-time.md). The checks read the text of a query, and reject one where an `OR` stands beside the condition for the organization.

What they cannot see is a query that gets the wrong organization. `TestTwoOrganizations` in `internal/httpapi` covers that (EXC-377). It calls every operation of `api/openapi.yaml` as an admin of one organization, with the IDs of another one in the path and in the body. The answer must be the same as for an ID that nobody has, and no row of the other organization may change. A new operation is part of the test as soon as it is in the spec. If it takes a body, it needs an entry in `examples`.

Parameters are numbered in the order that sqlc finds them, and it reads `SET` and `FROM` before `WHERE`. When the organization does not come out first, number the parameters by hand: `$1` for the organization, `$2` and up for the rest.

## Transactions

- A request of the API that changes something runs in one transaction with its audit record ([ADR-0030](adr/0030-authentication-in-first-releases.md)). The middleware in `internal/httpapi/audit.go` starts it, and every method of the store that gets the context of the request takes part. An operation that waits for something else than the database, such as another server, goes into `ownTransaction` there and calls `change` around its writes.
- A method that writes more than one row in more than one statement uses `inTx`. It commits when the function returns nil, and rolls back on an error or a panic.
- Inside the function, use only the `*gen.Queries` it receives. `s.queries` runs outside of the transaction.
- No network call inside a transaction. The row stays locked for as long as the other side takes.
- A row that a worker takes is locked with `FOR UPDATE SKIP LOCKED`. Work that outlives the transaction needs a lease ([ADR-0003](adr/0003-hot-path-queue-on-domain-tables.md)).
- Change an alert group first and its timers after that, in the same transaction. The other order can end in a deadlock ([ADR-0005](adr/0005-leaderless-timers-and-periodic-work.md)).
