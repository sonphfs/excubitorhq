-- SPDX-License-Identifier: Apache-2.0
--
-- A page that an alert causes keeps when the alert was received, so that the
-- time from there to the page can be measured (backlog task EXC-267,
-- docs/observability.md). Pages of later steps and those after a snooze or an
-- acknowledgement have none: a timer causes them.

-- +goose Up
ALTER TABLE notification
    DROP CONSTRAINT notification_origin_check,
    ADD CONSTRAINT notification_origin_check CHECK (
        CASE WHEN escalation_run_id IS NULL THEN num_nonnulls(alert_event_id, alert_event_received_at) = 2 ELSE alert_event_id IS NULL END
        AND num_nonnulls(escalation_run_id, loop_number, step_position) IN (0, 3));

-- +goose Down
UPDATE notification SET alert_event_received_at = NULL WHERE escalation_run_id IS NOT NULL;
ALTER TABLE notification
    DROP CONSTRAINT notification_origin_check,
    ADD CONSTRAINT notification_origin_check CHECK (
        num_nonnulls(alert_event_id, alert_event_received_at) = CASE WHEN escalation_run_id IS NULL THEN 2 ELSE 0 END
        AND num_nonnulls(escalation_run_id, loop_number, step_position) IN (0, 3));
