# Migrations

The database schema as goose SQL files. They are embedded in the binary, and `excubitor migrate` applies the ones that a database does not have yet, together with the tables of River:

```sh
EXCUBITOR_DATABASE_URL='postgres://user:password@localhost:5432/excubitor' excubitor migrate
```

It also creates the `alert_event` partitions for today and the next 7 days. `serve` does not change the schema, unless `EXCUBITOR_AUTO_MIGRATE` is set for an installation with one process ([running.md](../docs/running.md#upgrade)).

Rules, from [ADR-0031](../docs/adr/0031-database-migrations.md), [ADR-0009](../docs/adr/0009-multi-tenancy.md) and [ADR-0012](../docs/adr/0012-time-source-and-simulated-time.md):

- A file that was released is never changed. Add a new one.
- Nothing goes away while the last release needs it, and an index on an existing table is built with `CONCURRENTLY`. The [migration policy](../docs/migration-policy.md) shows how, and `make check` checks it.
- Every primary key starts with `organization_id`. A test checks this.
- No statement or default reads the clock of the database. A test checks this.
- A file that takes away or changes something that an older program uses also replaces the function `schema_oldest_version()`, so that it returns the last migration of the first release that does not use it any more. Older programs then refuse to start. A file that only adds something leaves the function alone.
