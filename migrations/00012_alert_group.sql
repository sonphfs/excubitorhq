-- SPDX-License-Identifier: Apache-2.0
--
-- Alert groups and dedup (backlog task EXC-158, ADR-0007, ADR-0008). Taken
-- from docs/design/schema-v0.sql. The service arrives with EXC-193, and the
-- columns of acknowledgement and snooze with the tasks that set them.

-- +goose Up
-- The unit that gets paged. suppressed is a flag, not a state: a silenced
-- alert still creates a group, and the flag is read when a notification
-- would be created (ADR-0008).
CREATE TABLE alert_group (
    organization_id uuid        NOT NULL,
    id              uuid        NOT NULL,
    integration_id  uuid        NOT NULL,
    fingerprint     text        NOT NULL,
    status          text        NOT NULL,
    suppressed      boolean     NOT NULL DEFAULT false,
    title           text        NOT NULL,
    severity        text        NOT NULL,
    labels          jsonb       NOT NULL,
    event_count     bigint      NOT NULL,
    first_event_at  timestamptz NOT NULL,
    last_event_at   timestamptz NOT NULL,
    resolved_at     timestamptz,
    created_at      timestamptz NOT NULL,
    updated_at      timestamptz NOT NULL,
    PRIMARY KEY (organization_id, id),
    FOREIGN KEY (organization_id, integration_id) REFERENCES integration (organization_id, id),
    CONSTRAINT alert_group_status_check CHECK (status IN ('firing', 'acknowledged', 'snoozed', 'resolved')),
    CONSTRAINT alert_group_severity_check CHECK (severity IN ('critical', 'warning', 'info')),
    CONSTRAINT alert_group_event_count_check CHECK (event_count >= 1),
    CONSTRAINT alert_group_resolved_check CHECK ((status = 'resolved') = (resolved_at IS NOT NULL))
);

-- The guarantee of dedup: at most one group per fingerprint is open.
CREATE UNIQUE INDEX alert_group_open_fingerprint_key
    ON alert_group (organization_id, integration_id, fingerprint)
    WHERE status <> 'resolved';

-- Finds the last resolved group of a fingerprint, to reopen it.
CREATE INDEX alert_group_resolved_fingerprint_idx
    ON alert_group (organization_id, integration_id, fingerprint, resolved_at)
    WHERE status = 'resolved';

-- +goose Down
DROP TABLE alert_group;
