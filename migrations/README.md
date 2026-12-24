# Migrations

The database schema as goose SQL files. They are embedded in the binary, and `excubitor migrate` applies the ones that a database does not have yet, together with the tables of River:

```sh
EXCUBITOR_DATABASE_URL='postgres://user:password@localhost:5432/excubitor' excubitor migrate
```

It also creates the `alert_event` partitions for today and the next 7 days. `serve` never changes the schema.

Rules, from [ADR-0031](../docs/adr/0031-database-migrations.md), [ADR-0009](../docs/adr/0009-multi-tenancy.md) and [ADR-0012](../docs/adr/0012-time-source-and-simulated-time.md):

- A file that was released is never changed. Add a new one.
- Every primary key starts with `organization_id`. A test checks this.
- No statement or default reads the clock of the database. A test checks this.

Not done yet (EXC-252): two `migrate` commands at the same time do not wait for each other, and `serve` does not check the schema version.
