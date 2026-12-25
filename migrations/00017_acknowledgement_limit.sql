-- SPDX-License-Identifier: Apache-2.0
--
-- Snooze, the time limit of an acknowledgement, and groups that nobody took
-- (backlog task EXC-192, ADR-0008).

-- +goose Up
-- How long an acknowledgement holds before the group fires again. It cannot
-- be turned off, so that no alert is forgotten.
ALTER TABLE escalation_policy
    ADD COLUMN ack_timeout_seconds integer NOT NULL DEFAULT 1800,
    ADD CONSTRAINT escalation_policy_ack_timeout_check CHECK (ack_timeout_seconds BETWEEN 300 AND 86400);

-- unclaimed_at is when the last run ended without an acknowledgement, until
-- somebody takes the group.
ALTER TABLE alert_group
    ADD COLUMN snoozed_until timestamptz,
    ADD COLUMN unclaimed_at timestamptz,
    ADD CONSTRAINT alert_group_snoozed_check CHECK (snoozed_until IS NULL OR status = 'snoozed'),
    ADD CONSTRAINT alert_group_unclaimed_check CHECK (unclaimed_at IS NULL OR status = 'firing');

-- +goose Down
ALTER TABLE alert_group DROP COLUMN snoozed_until, DROP COLUMN unclaimed_at;
ALTER TABLE escalation_policy DROP COLUMN ack_timeout_seconds;
