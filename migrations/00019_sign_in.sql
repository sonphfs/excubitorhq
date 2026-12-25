-- SPDX-License-Identifier: Apache-2.0
--
-- Passwords and sessions (backlog task EXC-225, ADR-0030).

-- +goose Up
-- NULL: the user cannot sign in.
ALTER TABLE users
    ADD COLUMN password_hash text,
    ADD CONSTRAINT users_password_hash_check CHECK (password_hash LIKE '$argon2id$%');

-- The value of the cookie is not stored, only its SHA-256 (ADR-0020).
CREATE TABLE user_session (
    organization_id uuid        NOT NULL,
    id              uuid        NOT NULL,
    user_id         uuid        NOT NULL,
    session_hash    bytea       NOT NULL,
    created_at      timestamptz NOT NULL,
    expires_at      timestamptz NOT NULL,
    PRIMARY KEY (organization_id, id),
    FOREIGN KEY (organization_id, user_id) REFERENCES users (organization_id, id) ON DELETE CASCADE,
    CONSTRAINT user_session_hash_check CHECK (octet_length(session_hash) = 32),
    CONSTRAINT user_session_hash_key UNIQUE (organization_id, session_hash)
);

-- A request brings its session and no organization.
CREATE INDEX user_session_lookup_idx ON user_session (session_hash);
CREATE INDEX user_session_user_idx ON user_session (organization_id, user_id);

-- +goose Down
DROP TABLE user_session;
ALTER TABLE users DROP COLUMN password_hash;
