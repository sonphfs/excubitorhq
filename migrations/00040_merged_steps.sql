-- SPDX-License-Identifier: Apache-2.0
--
-- Steps of an escalation that fell due while nothing ran, for example
-- because PostgreSQL was down (backlog task EXC-360, ADR-0033).

-- +goose Up
-- A step that was merged into a later one, which pages its people too. The
-- two numbers name the step; they are NULL for every other kind.
ALTER TABLE alert_group_event
    ADD COLUMN loop_number   integer,
    ADD COLUMN step_position integer,
    DROP CONSTRAINT alert_group_event_kind_check,
    ADD CONSTRAINT alert_group_event_kind_check CHECK (kind IN (
        'created', 'notified', 'acknowledged', 'acknowledgement_expired',
        'snoozed', 'snooze_expired', 'resolved', 'reopened',
        'suppressed', 'unsuppressed', 'escalated', 'escalation_exhausted', 'held',
        'step_merged')) NOT VALID;

-- +goose Down
ALTER TABLE alert_group_event
    DROP CONSTRAINT alert_group_event_kind_check,
    ADD CONSTRAINT alert_group_event_kind_check CHECK (kind IN (
        'created', 'notified', 'acknowledged', 'acknowledgement_expired',
        'snoozed', 'snooze_expired', 'resolved', 'reopened',
        'suppressed', 'unsuppressed', 'escalated', 'escalation_exhausted', 'held')) NOT VALID;
ALTER TABLE alert_group_event DROP COLUMN loop_number, DROP COLUMN step_position;
