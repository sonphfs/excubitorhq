-- SPDX-License-Identifier: Apache-2.0
--
-- The tenant, its integrations and the inbox (backlog task EXC-111). Taken
-- from docs/design/schema-v0.sql, where the reasons are written down.
-- integration has no service and no escalation policy yet: those tables
-- arrive in M1a.

-- +goose Up
CREATE TABLE organization (
    id         uuid        NOT NULL,
    name       text        NOT NULL,
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL,
    PRIMARY KEY (id)
);

CREATE TABLE integration (
    organization_id    uuid        NOT NULL,
    id                 uuid        NOT NULL,
    name               text        NOT NULL,
    source_type        text        NOT NULL,
    mapping_expression text,
    disabled_at        timestamptz,
    created_at         timestamptz NOT NULL,
    updated_at         timestamptz NOT NULL,
    PRIMARY KEY (organization_id, id),
    FOREIGN KEY (organization_id) REFERENCES organization (id),
    CONSTRAINT integration_name_key UNIQUE (organization_id, name),
    CONSTRAINT integration_source_type_check
        CHECK (source_type IN ('generic', 'alertmanager', 'grafana'))
);

-- The inbox and the record of every received payload, partitioned by UTC day
-- (ADR-0010). No foreign key points in or out.
CREATE TABLE alert_event (
    organization_id uuid        NOT NULL,
    id              bigint      GENERATED ALWAYS AS IDENTITY,
    integration_id  uuid        NOT NULL,
    received_at     timestamptz NOT NULL,
    content_type    text,
    payload_size    integer     NOT NULL,
    payload_hash    bytea       NOT NULL,
    raw_payload     bytea,
    body_event_id   bigint,
    processed_at    timestamptz,
    outcome         text,
    normalized      jsonb,
    mapping_error   text,
    alert_group_id  uuid,
    PRIMARY KEY (organization_id, id, received_at),
    CONSTRAINT alert_event_hash_check CHECK (octet_length(payload_hash) = 32),
    CONSTRAINT alert_event_size_check CHECK (payload_size >= 0),
    CONSTRAINT alert_event_body_check CHECK (num_nonnulls(raw_payload, body_event_id) = 1),
    CONSTRAINT alert_event_outcome_check CHECK (outcome IN ('applied', 'unmappable')),
    CONSTRAINT alert_event_processed_check
        CHECK ((processed_at IS NULL) = (outcome IS NULL))
) PARTITION BY RANGE (received_at);

CREATE INDEX alert_event_inbox_idx
    ON alert_event (organization_id, integration_id, id)
    WHERE processed_at IS NULL;

CREATE INDEX alert_event_group_idx
    ON alert_event (organization_id, alert_group_id, received_at)
    WHERE alert_group_id IS NOT NULL;

-- Creates the partition of one UTC day if it is missing. The caller passes
-- the day, so the function does not read the clock.
-- +goose StatementBegin
CREATE FUNCTION alert_event_create_partition(day date) RETURNS text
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

-- +goose Down
DROP FUNCTION alert_event_create_partition(date);
DROP TABLE alert_event;
DROP TABLE integration;
DROP TABLE organization;
