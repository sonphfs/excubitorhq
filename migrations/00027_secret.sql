-- SPDX-License-Identifier: Apache-2.0
--
-- Values that the server must read back, encrypted (backlog task EXC-227,
-- ADR-0020). All of them are in this one table, so that a change of the
-- master key cannot miss any. The first one is "key_check", which lets the
-- server notice at start that it has the wrong master key.

-- +goose Up
CREATE TABLE secret (
    organization_id uuid        NOT NULL,
    name            text        NOT NULL, -- part of what is authenticated, so it cannot change
    key_id          text        NOT NULL, -- the master key that data_key is encrypted under
    data_key        bytea       NOT NULL, -- encrypted; its own for every value
    ciphertext      bytea       NOT NULL,
    created_at      timestamptz NOT NULL,
    updated_at      timestamptz NOT NULL,
    PRIMARY KEY (organization_id, name),
    FOREIGN KEY (organization_id) REFERENCES organization (id),
    CONSTRAINT secret_data_key_check CHECK (octet_length(data_key) = 60), -- nonce 12, key 32, tag 16
    CONSTRAINT secret_ciphertext_check CHECK (octet_length(ciphertext) >= 28)
);

-- +goose Down
DROP TABLE secret;
