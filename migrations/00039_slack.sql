-- SPDX-License-Identifier: Apache-2.0
--
-- Slack as a second chat platform (backlog task EXC-317, ADR-0018).

-- +goose Up
ALTER TABLE notification
    DROP CONSTRAINT notification_channel_check,
    ADD CONSTRAINT notification_channel_check CHECK (channel IN ('telegram', 'slack', 'email'));
ALTER TABLE notification_attempt
    DROP CONSTRAINT notification_attempt_channel_check,
    ADD CONSTRAINT notification_attempt_channel_check CHECK (channel IN ('telegram', 'slack', 'email'));
ALTER TABLE contact_method
    DROP CONSTRAINT contact_method_target_check,
    ADD CONSTRAINT contact_method_target_check CHECK (
        (type = 'email' AND address IS NOT NULL AND chat_identity_id IS NULL)
        OR (type IN ('telegram', 'slack') AND address IS NULL AND chat_identity_id IS NOT NULL)
    );
ALTER TABLE chat_channel
    DROP CONSTRAINT chat_channel_provider_check,
    ADD CONSTRAINT chat_channel_provider_check CHECK (provider IN ('telegram', 'slack'));
ALTER TABLE chat_link_code
    DROP CONSTRAINT chat_link_code_provider_check,
    ADD CONSTRAINT chat_link_code_provider_check CHECK (provider IN ('telegram', 'slack'));

-- +goose Down
DELETE FROM chat_link_code WHERE provider = 'slack';
ALTER TABLE chat_link_code
    DROP CONSTRAINT chat_link_code_provider_check,
    ADD CONSTRAINT chat_link_code_provider_check CHECK (provider IN ('telegram'));
DELETE FROM notification_attempt WHERE channel = 'slack';
ALTER TABLE notification_attempt
    DROP CONSTRAINT notification_attempt_channel_check,
    ADD CONSTRAINT notification_attempt_channel_check CHECK (channel IN ('telegram', 'email'));
DELETE FROM notification WHERE channel = 'slack';
ALTER TABLE notification
    DROP CONSTRAINT notification_channel_check,
    ADD CONSTRAINT notification_channel_check CHECK (channel IN ('telegram', 'email'));
DELETE FROM contact_method WHERE type = 'slack';
ALTER TABLE contact_method
    DROP CONSTRAINT contact_method_target_check,
    ADD CONSTRAINT contact_method_target_check CHECK (
        (type = 'email' AND address IS NOT NULL AND chat_identity_id IS NULL)
        OR (type = 'telegram' AND address IS NULL AND chat_identity_id IS NOT NULL)
    );
-- Fails while a team or a policy still uses a channel of Slack.
DELETE FROM chat_channel WHERE provider = 'slack';
ALTER TABLE chat_channel
    DROP CONSTRAINT chat_channel_provider_check,
    ADD CONSTRAINT chat_channel_provider_check CHECK (provider IN ('telegram'));
