-- SPDX-License-Identifier: Apache-2.0
--
-- Integrations that people manage (backlog task EXC-153). The integration
-- of the environment has no service. The escalation policy arrives with
-- EXC-193.

-- +goose Up
-- A deleted integration stays as a row: events that it has received may
-- still wait for the engine, which takes them by integration.
ALTER TABLE integration
    ADD COLUMN service_id uuid,
    ADD COLUMN deleted_at timestamptz,
    ADD FOREIGN KEY (organization_id, service_id) REFERENCES service (organization_id, id),
    ADD CONSTRAINT integration_deleted_check CHECK (deleted_at IS NULL OR service_id IS NULL),
    DROP CONSTRAINT integration_name_key;
CREATE UNIQUE INDEX integration_name_key ON integration (organization_id, name) WHERE deleted_at IS NULL;
CREATE INDEX integration_service_idx ON integration (organization_id, service_id);

-- +goose Down
-- Deleted integrations come back, under names that are not taken.
UPDATE integration SET name = id::text WHERE deleted_at IS NOT NULL;
DROP INDEX integration_name_key;
ALTER TABLE integration DROP COLUMN service_id, DROP COLUMN deleted_at, ADD CONSTRAINT integration_name_key UNIQUE (organization_id, name);
