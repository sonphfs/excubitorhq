-- SPDX-License-Identifier: Apache-2.0
--
-- Working hours of a team, and alerts that wait for them (backlog task
-- EXC-301, docs/specs/routing.md).

-- +goose Up
-- The time zone and the windows, as in schedule_layer.windows.
ALTER TABLE team ADD COLUMN working_hours jsonb;

-- Until when a firing group of low severity pages nobody. The timer
-- hold_end belongs to it.
ALTER TABLE alert_group ADD COLUMN held_until timestamptz;

ALTER TABLE alert_group_event
    DROP CONSTRAINT alert_group_event_kind_check,
    ADD CONSTRAINT alert_group_event_kind_check CHECK (kind IN (
        'created', 'notified', 'acknowledged', 'acknowledgement_expired',
        'snoozed', 'snooze_expired', 'resolved', 'reopened',
        'suppressed', 'unsuppressed', 'escalated', 'escalation_exhausted', 'held')) NOT VALID;

-- +goose Down
ALTER TABLE alert_group_event
    DROP CONSTRAINT alert_group_event_kind_check,
    ADD CONSTRAINT alert_group_event_kind_check CHECK (kind IN (
        'created', 'notified', 'acknowledged', 'acknowledgement_expired',
        'snoozed', 'snooze_expired', 'resolved', 'reopened',
        'suppressed', 'unsuppressed', 'escalated', 'escalation_exhausted')) NOT VALID;
DELETE FROM alert_group_timer WHERE kind = 'hold_end';
ALTER TABLE alert_group DROP COLUMN held_until;
ALTER TABLE team DROP COLUMN working_hours;
