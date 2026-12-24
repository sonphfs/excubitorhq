# Migrations

This directory will hold the goose SQL files of the database schema, embedded in the binary. It is empty until backlog task EXC-111 adds the first migration, and until then `excubitor migrate` fails with a message.

The rules for migrations are in [ADR-0031](../docs/adr/0031-database-migrations.md).
