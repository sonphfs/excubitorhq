-- SPDX-License-Identifier: Apache-2.0
--
-- What has to happen to an alert group at a later time (backlog task
-- EXC-190, ADR-0005). Taken from docs/design/schema-v0.sql. The columns of
-- an escalation step arrive with EXC-191.

-- +goose Up
-- A timer that is pending has no executed_at. To cancel it is to delete it.
-- due_at never changes, so executed_at - due_at is how late it was.
CREATE TABLE alert_group_timer (
    organization_id uuid        NOT NULL,
    id              uuid        NOT NULL,
    alert_group_id  uuid        NOT NULL,
    kind            text        NOT NULL,
    due_at          timestamptz NOT NULL,
    executed_at     timestamptz,
    created_at      timestamptz NOT NULL,
    PRIMARY KEY (organization_id, id),
    FOREIGN KEY (organization_id, alert_group_id) REFERENCES alert_group (organization_id, id),
    CONSTRAINT alert_group_timer_kind_check CHECK (kind IN (
        'escalation_step', 'snooze_expiry', 'acknowledgement_expiry',
        'silence_expiry', 'hold_end'))
);

-- The scan of every second: pending timers in the order in which they fall
-- due.
CREATE INDEX alert_group_timer_due_idx
    ON alert_group_timer (organization_id, due_at, id)
    WHERE executed_at IS NULL;

-- Cancels the pending timers of a group.
CREATE INDEX alert_group_timer_group_idx
    ON alert_group_timer (organization_id, alert_group_id)
    WHERE executed_at IS NULL;

-- +goose Down
DROP TABLE alert_group_timer;
