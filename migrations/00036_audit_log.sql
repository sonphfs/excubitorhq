-- SPDX-License-Identifier: Apache-2.0
--
-- Who changed what and when (backlog task EXC-375, requirement N25). The
-- hash chain follows with EXC-730.

-- +goose Up
-- The IDs are plain values: a user or a token can be deleted, and the record
-- stays.
CREATE TABLE audit_log (
    organization_id uuid        NOT NULL,
    id              uuid        NOT NULL,
    occurred_at     timestamptz NOT NULL,
    actor           text        NOT NULL,
    user_id         uuid,                 -- who, unless the actor is another
    api_token_id    uuid,                 -- NULL for a session or a command
    address         text,                 -- where the request came from
    action          text        NOT NULL, -- the operationId of the API, or a command
    resource        text        NOT NULL, -- the path in the API, with the ID of what was created
    outcome         text        NOT NULL,
    detail          jsonb       NOT NULL, -- never holds a secret
    PRIMARY KEY (organization_id, id),
    FOREIGN KEY (organization_id) REFERENCES organization (id),
    CONSTRAINT audit_log_actor_check CHECK (actor IN ('user', 'command', 'anonymous')),
    CONSTRAINT audit_log_user_check CHECK ((actor = 'user') = (user_id IS NOT NULL)),
    CONSTRAINT audit_log_outcome_check CHECK (outcome IN ('done', 'refused'))
);

CREATE INDEX audit_log_time_idx ON audit_log (organization_id, occurred_at);

-- As for oncall_shift_log: this also stops the owner of the table.
CREATE TRIGGER audit_log_append_only
    BEFORE UPDATE OR DELETE OR TRUNCATE ON audit_log
    FOR EACH STATEMENT EXECUTE FUNCTION refuse_change();

-- +goose Down
DROP TABLE audit_log;
