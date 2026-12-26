-- SPDX-License-Identifier: Apache-2.0
--
-- A message that was sent is changed when the state of its alert group
-- changes (backlog task EXC-215, docs/specs/messages.md).

-- +goose Up
ALTER TABLE notification
    -- When the message has to be changed; it is moved ahead while a process
    -- is at it. Empty if the message shows what is true.
    ADD COLUMN edit_due_at timestamptz,
    -- The message has no buttons any more, and later changes leave it alone.
    ADD COLUMN closed boolean NOT NULL DEFAULT false;

CREATE INDEX notification_edit_idx ON notification (organization_id, edit_due_at) WHERE edit_due_at IS NOT NULL;
CREATE INDEX notification_open_group_idx ON notification (organization_id, alert_group_id) WHERE NOT closed;
CREATE INDEX notification_open_run_idx ON notification (organization_id, escalation_run_id) WHERE NOT closed;

-- +goose Down
DROP INDEX notification_open_run_idx;
DROP INDEX notification_open_group_idx;
ALTER TABLE notification DROP COLUMN closed, DROP COLUMN edit_due_at;
