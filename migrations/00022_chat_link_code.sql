-- SPDX-License-Identifier: Apache-2.0
--
-- One-time codes that link a chat account to a user (backlog task EXC-214,
-- ADR-0018). A user has one code at a time, and using it deletes it.

-- +goose Up
CREATE TABLE chat_link_code (
    organization_id uuid        NOT NULL,
    user_id         uuid        NOT NULL,
    provider        text        NOT NULL,
    code_hash       bytea       NOT NULL, -- SHA-256
    created_at      timestamptz NOT NULL,
    expires_at      timestamptz NOT NULL,
    PRIMARY KEY (organization_id, user_id, provider),
    FOREIGN KEY (organization_id, user_id) REFERENCES users (organization_id, id) ON DELETE CASCADE,
    CONSTRAINT chat_link_code_provider_check CHECK (provider IN ('telegram')),
    CONSTRAINT chat_link_code_hash_check CHECK (octet_length(code_hash) = 32),
    CONSTRAINT chat_link_code_hash_key UNIQUE (organization_id, code_hash)
);

-- +goose Down
DROP TABLE chat_link_code;
