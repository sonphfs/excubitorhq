-- SPDX-License-Identifier: Apache-2.0
--
-- Finds the groups of a policy that is deleted (backlog task EXC-301).

-- +goose NO TRANSACTION
-- +goose Up
DROP INDEX CONCURRENTLY IF EXISTS alert_group_policy_idx;
CREATE INDEX CONCURRENTLY alert_group_policy_idx ON alert_group (organization_id, escalation_policy_id)
    WHERE escalation_policy_id IS NOT NULL;

-- +goose Down
DROP INDEX CONCURRENTLY alert_group_policy_idx;
