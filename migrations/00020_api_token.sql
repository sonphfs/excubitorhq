-- SPDX-License-Identifier: Apache-2.0
--
-- API tokens of users (backlog task EXC-226, ADR-0020). Scopes and an end
-- come with EXC-376.

-- +goose Up
CREATE TABLE api_token (
    organization_id uuid        NOT NULL,
    id              uuid        NOT NULL,
    user_id         uuid        NOT NULL,
    name            text        NOT NULL,
    token_prefix    text        NOT NULL, -- not secret, tells tokens apart
    token_hash      bytea       NOT NULL, -- SHA-256
    created_at      timestamptz NOT NULL,
    PRIMARY KEY (organization_id, id),
    FOREIGN KEY (organization_id, user_id) REFERENCES users (organization_id, id) ON DELETE CASCADE,
    CONSTRAINT api_token_hash_key UNIQUE (organization_id, token_hash),
    CONSTRAINT api_token_hash_check CHECK (octet_length(token_hash) = 32)
);

-- The token tells the organization, so the lookup starts without one.
CREATE INDEX api_token_lookup_idx ON api_token (token_hash);
CREATE INDEX api_token_user_idx ON api_token (organization_id, user_id);

-- +goose Down
DROP TABLE api_token;
