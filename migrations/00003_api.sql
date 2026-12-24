-- SPDX-License-Identifier: Apache-2.0
--
-- Teams, the first resource of the API, and the stored answers of requests
-- with an Idempotency-Key (backlog task EXC-115, ADR-0014). Taken from
-- docs/design/schema-v0.sql. team has no shared chat channel yet, and
-- user_id has no foreign key: those tables arrive in M1a.

-- +goose Up
CREATE TABLE team (
    organization_id uuid        NOT NULL,
    id              uuid        NOT NULL,
    name            text        NOT NULL,
    created_at      timestamptz NOT NULL,
    updated_at      timestamptz NOT NULL,
    PRIMARY KEY (organization_id, id),
    FOREIGN KEY (organization_id) REFERENCES organization (id),
    CONSTRAINT team_name_key UNIQUE (organization_id, name)
);

-- A row exists only for a request that succeeded: it is written in the
-- transaction of the change itself.
CREATE TABLE idempotency_key (
    organization_id uuid        NOT NULL,
    user_id         uuid        NOT NULL,
    key             text        NOT NULL,
    request_hash    bytea       NOT NULL, -- finds a key used for another request
    response_body   jsonb       NOT NULL,
    created_at      timestamptz NOT NULL,
    expires_at      timestamptz NOT NULL,
    PRIMARY KEY (organization_id, user_id, key),
    FOREIGN KEY (organization_id) REFERENCES organization (id),
    CONSTRAINT idempotency_key_length_check CHECK (char_length(key) BETWEEN 1 AND 255),
    CONSTRAINT idempotency_key_hash_check CHECK (octet_length(request_hash) = 32)
);

CREATE INDEX idempotency_key_expiry_idx ON idempotency_key (organization_id, expires_at);

-- +goose Down
DROP TABLE idempotency_key;
DROP TABLE team;
