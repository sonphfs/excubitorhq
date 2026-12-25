-- SPDX-License-Identifier: Apache-2.0
--
-- A page that nobody needs any more, because its group has left the state
-- firing before the send (backlog task EXC-195, ADR-0006).

-- +goose Up
ALTER TABLE notification
    DROP CONSTRAINT notification_status_check,
    ADD CONSTRAINT notification_status_check CHECK (status IN ('pending', 'sending', 'sent', 'failed', 'cancelled'));

-- +goose Down
DELETE FROM notification WHERE status = 'cancelled';
ALTER TABLE notification
    DROP CONSTRAINT notification_status_check,
    ADD CONSTRAINT notification_status_check CHECK (status IN ('pending', 'sending', 'sent', 'failed'));
