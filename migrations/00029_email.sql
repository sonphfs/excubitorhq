-- SPDX-License-Identifier: Apache-2.0
--
-- Copies of pages by email (backlog task EXC-217).

-- +goose Up
ALTER TABLE notification
    DROP CONSTRAINT notification_channel_check,
    ADD CONSTRAINT notification_channel_check CHECK (channel IN ('telegram', 'email'));

-- +goose Down
DELETE FROM notification WHERE channel = 'email';
ALTER TABLE notification
    DROP CONSTRAINT notification_channel_check,
    ADD CONSTRAINT notification_channel_check CHECK (channel IN ('telegram'));
