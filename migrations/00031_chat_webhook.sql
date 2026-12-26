-- SPDX-License-Identifier: Apache-2.0
--
-- Updates that Telegram has delivered to the webhook (backlog task EXC-213,
-- ADR-0018). They can come twice and in any order, so a position such as
-- that of chat_update_lease does not do.

-- +goose Up
CREATE TABLE chat_update_done (
    organization_id uuid        NOT NULL,
    provider        text        NOT NULL,
    bot_id          text        NOT NULL,
    update_id       bigint      NOT NULL,
    received_at     timestamptz NOT NULL,
    PRIMARY KEY (organization_id, provider, bot_id, update_id),
    FOREIGN KEY (organization_id) REFERENCES organization (id),
    CONSTRAINT chat_update_done_provider_check CHECK (provider IN ('telegram'))
);

-- +goose Down
DROP TABLE chat_update_done;
