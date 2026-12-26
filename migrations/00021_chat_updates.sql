-- SPDX-License-Identifier: Apache-2.0
--
-- Who reads the messages that people send to a bot, and how far (backlog
-- task EXC-213, ADR-0018). Telegram allows one reader at a time.

-- +goose Up
CREATE TABLE chat_update_lease (
    organization_id  uuid        NOT NULL,
    provider         text        NOT NULL,
    bot_id           text        NOT NULL, -- another bot counts its updates anew
    holder           uuid        NOT NULL, -- made up by a process when it starts
    lease_expires_at timestamptz NOT NULL,
    next_update_id   bigint      NOT NULL, -- every update below it is done
    last_update_at   timestamptz NOT NULL,
    PRIMARY KEY (organization_id, provider, bot_id),
    FOREIGN KEY (organization_id) REFERENCES organization (id),
    CONSTRAINT chat_update_lease_provider_check CHECK (provider IN ('telegram'))
);

-- +goose Down
DROP TABLE chat_update_lease;
