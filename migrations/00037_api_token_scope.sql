-- SPDX-License-Identifier: Apache-2.0
--
-- Scope, end and last use of API tokens, and tokens that belong to no user
-- (backlog task EXC-376, ADR-0030). Tokens from before keep the full scope
-- and have no end.

-- +goose Up
ALTER TABLE api_token
    ADD COLUMN scope        text NOT NULL DEFAULT 'write',
    ADD COLUMN role         text,        -- of a service token; NULL takes that of the user
    ADD COLUMN expires_at   timestamptz, -- NULL has no end
    ADD COLUMN last_used_at timestamptz, -- NULL was never used; to the minute
    ALTER COLUMN user_id DROP NOT NULL,  -- NULL for a service token
    ADD CONSTRAINT api_token_scope_check CHECK (scope IN ('read', 'write')),
    ADD CONSTRAINT api_token_role_check CHECK (role IN ('admin', 'user')),
    ADD CONSTRAINT api_token_owner_check CHECK ((user_id IS NULL) = (role IS NOT NULL));

ALTER TABLE audit_log
    DROP CONSTRAINT audit_log_actor_check,
    ADD CONSTRAINT audit_log_actor_check CHECK (actor IN ('user', 'service', 'command', 'anonymous'));

-- +goose Down
ALTER TABLE audit_log
    DROP CONSTRAINT audit_log_actor_check,
    ADD CONSTRAINT audit_log_actor_check CHECK (actor IN ('user', 'command', 'anonymous')) NOT VALID;
DELETE FROM api_token WHERE user_id IS NULL;
ALTER TABLE api_token
    DROP COLUMN scope, DROP COLUMN role, DROP COLUMN expires_at, DROP COLUMN last_used_at, ALTER COLUMN user_id SET NOT NULL;
