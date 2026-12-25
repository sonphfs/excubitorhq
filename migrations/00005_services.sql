-- SPDX-License-Identifier: Apache-2.0
--
-- Team members and services (backlog task EXC-176). Taken from
-- docs/design/schema-v0.sql. A service gets its default escalation policy
-- when policies exist (EXC-191).

-- +goose Up
CREATE TABLE team_member (
    organization_id uuid        NOT NULL,
    team_id         uuid        NOT NULL,
    user_id         uuid        NOT NULL,
    role            text        NOT NULL,
    created_at      timestamptz NOT NULL,
    PRIMARY KEY (organization_id, team_id, user_id),
    FOREIGN KEY (organization_id, team_id) REFERENCES team (organization_id, id) ON DELETE CASCADE,
    FOREIGN KEY (organization_id, user_id) REFERENCES users (organization_id, id) ON DELETE CASCADE,
    CONSTRAINT team_member_role_check CHECK (role IN ('manager', 'member'))
);

CREATE INDEX team_member_user_idx ON team_member (organization_id, user_id);

CREATE TABLE service (
    organization_id uuid        NOT NULL,
    id              uuid        NOT NULL,
    team_id         uuid        NOT NULL,
    name            text        NOT NULL,
    tier            text,
    runbook_url     text,
    created_at      timestamptz NOT NULL,
    updated_at      timestamptz NOT NULL,
    PRIMARY KEY (organization_id, id),
    FOREIGN KEY (organization_id, team_id) REFERENCES team (organization_id, id),
    CONSTRAINT service_name_key UNIQUE (organization_id, name)
);

CREATE INDEX service_team_idx ON service (organization_id, team_id);

-- +goose Down
DROP TABLE service;
DROP TABLE team_member;
