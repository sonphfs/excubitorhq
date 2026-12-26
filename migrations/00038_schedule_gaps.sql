-- SPDX-License-Identifier: Apache-2.0
--
-- Warnings about times when nobody is on call (backlog task EXC-304).

-- +goose Up
-- When the engine has last looked for gaps. NULL for never.
ALTER TABLE schedule ADD COLUMN gaps_checked_at timestamptz;

-- The gaps that somebody was warned about, as the last check has seen them.
-- One that is filled leaves the table, so that it warns again if it comes
-- back.
CREATE TABLE schedule_gap (
    organization_id uuid        NOT NULL,
    schedule_id     uuid        NOT NULL,
    starts_at       timestamptz NOT NULL,
    ends_at         timestamptz NOT NULL,
    warned_at       timestamptz NOT NULL,
    PRIMARY KEY (organization_id, schedule_id, starts_at),
    FOREIGN KEY (organization_id, schedule_id) REFERENCES schedule (organization_id, id) ON DELETE CASCADE,
    CONSTRAINT schedule_gap_order_check CHECK (starts_at < ends_at)
);

-- A notification can now come from a schedule too. schedule_id is a plain
-- value, like alert_event_id.
ALTER TABLE notification
    ADD COLUMN schedule_id uuid,
    DROP CONSTRAINT notification_origin_check,
    ADD CONSTRAINT notification_origin_check CHECK (
        CASE
            WHEN schedule_id IS NOT NULL THEN num_nonnulls(alert_event_id, alert_event_received_at, alert_group_id, escalation_run_id) = 0
            WHEN escalation_run_id IS NULL THEN num_nonnulls(alert_event_id, alert_event_received_at) = 2
            ELSE alert_event_id IS NULL
        END
        AND num_nonnulls(escalation_run_id, loop_number, step_position) IN (0, 3)) NOT VALID;

-- +goose Down
DELETE FROM notification WHERE schedule_id IS NOT NULL;
ALTER TABLE notification
    DROP CONSTRAINT notification_origin_check,
    ADD CONSTRAINT notification_origin_check CHECK (
        CASE WHEN escalation_run_id IS NULL THEN num_nonnulls(alert_event_id, alert_event_received_at) = 2 ELSE alert_event_id IS NULL END
        AND num_nonnulls(escalation_run_id, loop_number, step_position) IN (0, 3)),
    DROP COLUMN schedule_id;
DROP TABLE schedule_gap;
ALTER TABLE schedule DROP COLUMN gaps_checked_at;
