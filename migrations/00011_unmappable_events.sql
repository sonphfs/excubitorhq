-- SPDX-License-Identifier: Apache-2.0
--
-- Finds the payloads that a mapping could not read (backlog task EXC-155).
-- They are few, so the index costs the ingest of other alerts nothing.

-- +goose Up
CREATE INDEX alert_event_unmappable_idx
    ON alert_event (organization_id, integration_id, id)
    WHERE outcome = 'unmappable';

-- +goose Down
DROP INDEX alert_event_unmappable_idx;
