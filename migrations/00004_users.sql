-- SPDX-License-Identifier: Apache-2.0
--
-- People and the ways to reach them (backlog task EXC-176). Taken from
-- docs/design/schema-v0.sql, with name and type for display_name and kind,
-- the words of the API and of the YAML file. The password arrives with
-- sign-in (EXC-225).

-- +goose Up
CREATE TABLE users (
    organization_id uuid        NOT NULL,
    id              uuid        NOT NULL,
    email           text        NOT NULL, -- in lower case, so that the key ignores case
    name            text        NOT NULL,
    role            text        NOT NULL,
    time_zone       text        NOT NULL, -- IANA name, checked by the application
    created_at      timestamptz NOT NULL,
    updated_at      timestamptz NOT NULL,
    PRIMARY KEY (organization_id, id),
    FOREIGN KEY (organization_id) REFERENCES organization (id),
    CONSTRAINT users_role_check CHECK (role IN ('admin', 'user')),
    CONSTRAINT users_email_key UNIQUE (organization_id, email)
);

-- A chat account that belongs to a user. Only linking (EXC-214) adds rows.
CREATE TABLE chat_identity (
    organization_id   uuid        NOT NULL,
    id                uuid        NOT NULL,
    user_id           uuid        NOT NULL,
    provider          text        NOT NULL,
    external_user_id  text        NOT NULL, -- for Telegram, the value of from.id
    external_username text,                 -- for display only, never for matching
    linked_at         timestamptz NOT NULL,
    unlinked_at       timestamptz,
    PRIMARY KEY (organization_id, id),
    FOREIGN KEY (organization_id, user_id) REFERENCES users (organization_id, id) ON DELETE CASCADE,
    CONSTRAINT chat_identity_owner_key UNIQUE (organization_id, user_id, id),
    CONSTRAINT chat_identity_provider_check CHECK (provider IN ('telegram', 'slack'))
);

-- One active link per chat account.
CREATE UNIQUE INDEX chat_identity_active_key
    ON chat_identity (organization_id, provider, external_user_id) WHERE unlinked_at IS NULL;

-- Only a verified method is used for paging.
CREATE TABLE contact_method (
    organization_id  uuid        NOT NULL,
    id               uuid        NOT NULL,
    user_id          uuid        NOT NULL,
    type             text        NOT NULL,
    address          text,       -- email address, in lower case
    chat_identity_id uuid,       -- of the same user
    verified_at      timestamptz,
    created_at       timestamptz NOT NULL,
    PRIMARY KEY (organization_id, id),
    FOREIGN KEY (organization_id, user_id) REFERENCES users (organization_id, id) ON DELETE CASCADE,
    FOREIGN KEY (organization_id, user_id, chat_identity_id)
        REFERENCES chat_identity (organization_id, user_id, id) ON DELETE CASCADE,
    CONSTRAINT contact_method_target_check CHECK (
        (type = 'email' AND address IS NOT NULL AND chat_identity_id IS NULL)
        OR (type = 'telegram' AND address IS NULL AND chat_identity_id IS NOT NULL)
    ),
    CONSTRAINT contact_method_address_key UNIQUE (organization_id, user_id, address),
    CONSTRAINT contact_method_chat_identity_key UNIQUE (organization_id, user_id, chat_identity_id)
);

-- +goose Down
DROP TABLE contact_method;
DROP TABLE chat_identity;
DROP TABLE users;
