-- SPDX-License-Identifier: Apache-2.0
--
-- Tokens of integrations (backlog task EXC-153, ADR-0020). An integration
-- can have several at a time: while one is replaced, the old one works
-- until its expires_at.

-- +goose Up
CREATE TABLE integration_token (
    organization_id uuid        NOT NULL,
    id              uuid        NOT NULL,
    integration_id  uuid        NOT NULL,
    token_prefix    text        NOT NULL, -- not secret, tells tokens apart
    token_hash      bytea       NOT NULL, -- SHA-256
    created_at      timestamptz NOT NULL,
    expires_at      timestamptz,
    PRIMARY KEY (organization_id, id),
    FOREIGN KEY (organization_id, integration_id)
        REFERENCES integration (organization_id, id) ON DELETE CASCADE,
    CONSTRAINT integration_token_hash_key UNIQUE (organization_id, token_hash),
    CONSTRAINT integration_token_hash_check CHECK (octet_length(token_hash) = 32)
);

-- The token tells the organization, so the lookup starts without one.
CREATE INDEX integration_token_lookup_idx ON integration_token (token_hash);
CREATE INDEX integration_token_integration_idx ON integration_token (organization_id, integration_id);

-- +goose Down
DROP TABLE integration_token;
