-- SPDX-License-Identifier: Apache-2.0
--
-- What the events of each integration use on each UTC day (backlog task EXC-357), so
-- that all replicas keep to one quota. A row is small, and there is one for
-- each integration and day, so nothing deletes them.

-- +goose Up
CREATE TABLE ingest_usage (
    organization_id uuid   NOT NULL,
    integration_id  uuid   NOT NULL,
    day             date   NOT NULL,
    used_bytes      bigint NOT NULL, -- about the most that the events take in alert_event
    PRIMARY KEY (organization_id, integration_id, day),
    FOREIGN KEY (organization_id, integration_id) REFERENCES integration (organization_id, id),
    CONSTRAINT ingest_usage_bytes_check CHECK (used_bytes >= 0)
);

-- +goose Down
DROP TABLE ingest_usage;
