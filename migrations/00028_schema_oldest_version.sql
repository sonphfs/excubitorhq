-- SPDX-License-Identifier: Apache-2.0
--
-- Which programs can work with the schema (backlog task EXC-252, ADR-0031).

-- +goose Up
-- The number of the newest migration that takes away or changes something an
-- older program uses. A program without that migration refuses to start. Such
-- a migration replaces this function and returns its own number. One that only
-- adds something leaves it alone, so that older programs keep running.
CREATE FUNCTION schema_oldest_version() RETURNS bigint LANGUAGE sql IMMUTABLE AS 'SELECT 0::bigint';

-- +goose Down
DROP FUNCTION schema_oldest_version();
