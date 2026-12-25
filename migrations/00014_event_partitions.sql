-- SPDX-License-Identifier: Apache-2.0
--
-- Creates a partition without stopping ingest (backlog task EXC-159,
-- ADR-0010). CREATE TABLE ... PARTITION OF locks out every insert into
-- alert_event for as long as it waits for a transaction to end. Attaching a
-- finished table does not.

-- +goose Up
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION alert_event_create_partition(day date) RETURNS text
LANGUAGE plpgsql AS $$
DECLARE
    partition_name text := 'alert_event_p' || to_char(day, 'YYYYMMDD');
    lower_bound    timestamptz := day::timestamp AT TIME ZONE 'UTC';
    upper_bound    timestamptz := (day + 1)::timestamp AT TIME ZONE 'UTC';
BEGIN
    -- Two replicas can do this at once. After the wait only a query sees what
    -- the other one did: to_regclass can answer from an old cache.
    PERFORM pg_advisory_xact_lock(hashtext('alert_event_partitions'));
    IF NOT EXISTS (SELECT FROM pg_inherits AS i JOIN pg_class AS c ON c.oid = i.inhrelid
               WHERE i.inhparent = 'alert_event'::regclass AND c.relname = partition_name) THEN
        EXECUTE format('CREATE TABLE %I (LIKE alert_event INCLUDING DEFAULTS INCLUDING CONSTRAINTS)', partition_name);
        EXECUTE format('ALTER TABLE alert_event ATTACH PARTITION %I FOR VALUES FROM (%L) TO (%L)',
            partition_name, lower_bound, upper_bound);
    END IF;
    RETURN partition_name;
END;
$$;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION alert_event_create_partition(day date) RETURNS text
LANGUAGE plpgsql AS $$
DECLARE
    partition_name text := 'alert_event_p' || to_char(day, 'YYYYMMDD');
    lower_bound    timestamptz := day::timestamp AT TIME ZONE 'UTC';
    upper_bound    timestamptz := (day + 1)::timestamp AT TIME ZONE 'UTC';
BEGIN
    EXECUTE format(
        'CREATE TABLE IF NOT EXISTS %I PARTITION OF alert_event FOR VALUES FROM (%L) TO (%L)',
        partition_name, lower_bound, upper_bound);
    RETURN partition_name;
END;
$$;
-- +goose StatementEnd
