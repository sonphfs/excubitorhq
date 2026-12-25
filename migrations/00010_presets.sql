-- SPDX-License-Identifier: Apache-2.0
--
-- The presets are files in the binary (backlog task EXC-157). A new one must
-- not need a migration, so the API checks source_type instead.

-- +goose Up
ALTER TABLE integration DROP CONSTRAINT integration_source_type_check;

-- +goose Down
-- Fails while an integration uses another preset, which the older server
-- could not read.
ALTER TABLE integration ADD CONSTRAINT integration_source_type_check
    CHECK (source_type IN ('generic', 'alertmanager', 'grafana'));
