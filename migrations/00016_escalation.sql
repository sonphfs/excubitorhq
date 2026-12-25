-- SPDX-License-Identifier: Apache-2.0
--
-- Escalation (backlog task EXC-191, ADR-0005, ADR-0006). Taken from
-- docs/design/schema-v0.sql.

-- +goose Up
-- A chat that can receive messages for a team.
CREATE TABLE chat_channel (
    organization_id  uuid        NOT NULL,
    id               uuid        NOT NULL,
    provider         text        NOT NULL,
    external_chat_id text        NOT NULL,
    title            text        NOT NULL,
    created_at       timestamptz NOT NULL,
    updated_at       timestamptz NOT NULL,
    PRIMARY KEY (organization_id, id),
    FOREIGN KEY (organization_id) REFERENCES organization (id),
    CONSTRAINT chat_channel_provider_check CHECK (provider IN ('telegram')),
    CONSTRAINT chat_channel_external_key UNIQUE (organization_id, provider, external_chat_id)
);

-- Told when a step pages nobody and when a policy runs out of repeats.
ALTER TABLE team
    ADD COLUMN shared_chat_channel_id uuid,
    ADD FOREIGN KEY (organization_id, shared_chat_channel_id) REFERENCES chat_channel (organization_id, id);

CREATE TABLE escalation_policy (
    organization_id uuid        NOT NULL,
    id              uuid        NOT NULL,
    team_id         uuid        NOT NULL,
    name            text        NOT NULL,
    repeat_count    integer     NOT NULL, -- extra loops after the first pass
    created_at      timestamptz NOT NULL,
    updated_at      timestamptz NOT NULL,
    PRIMARY KEY (organization_id, id),
    FOREIGN KEY (organization_id, team_id) REFERENCES team (organization_id, id),
    CONSTRAINT escalation_policy_name_key UNIQUE (organization_id, name),
    CONSTRAINT escalation_policy_repeat_check CHECK (repeat_count BETWEEN 0 AND 5)
);

CREATE INDEX escalation_policy_team_idx ON escalation_policy (organization_id, team_id);

-- A step targets exactly one of a schedule, a person, a team and a chat
-- channel. A target that a step points to cannot be deleted.
CREATE TABLE escalation_step (
    organization_id        uuid    NOT NULL,
    escalation_policy_id   uuid    NOT NULL,
    position               integer NOT NULL, -- 1 is the first
    wait_seconds           integer NOT NULL,
    target_kind            text    NOT NULL,
    target_schedule_id     uuid,
    target_user_id         uuid,
    target_team_id         uuid,
    target_chat_channel_id uuid,
    PRIMARY KEY (organization_id, escalation_policy_id, position),
    FOREIGN KEY (organization_id, escalation_policy_id) REFERENCES escalation_policy (organization_id, id) ON DELETE CASCADE,
    FOREIGN KEY (organization_id, target_schedule_id) REFERENCES schedule (organization_id, id),
    FOREIGN KEY (organization_id, target_user_id) REFERENCES users (organization_id, id),
    FOREIGN KEY (organization_id, target_team_id) REFERENCES team (organization_id, id),
    FOREIGN KEY (organization_id, target_chat_channel_id) REFERENCES chat_channel (organization_id, id),
    CONSTRAINT escalation_step_position_check CHECK (position >= 1),
    CONSTRAINT escalation_step_wait_check CHECK (wait_seconds BETWEEN 60 AND 3600),
    CONSTRAINT escalation_step_target_check CHECK (
        num_nonnulls(target_schedule_id, target_user_id, target_team_id, target_chat_channel_id) = 1
        AND CASE target_kind
            WHEN 'schedule' THEN target_schedule_id IS NOT NULL
            WHEN 'user' THEN target_user_id IS NOT NULL
            WHEN 'team' THEN target_team_id IS NOT NULL
            WHEN 'chat_channel' THEN target_chat_channel_id IS NOT NULL
            ELSE false
        END)
);

-- The route of an integration. Without one its alerts go to the chat of the
-- server (EXC-193).
ALTER TABLE integration
    ADD COLUMN escalation_policy_id uuid,
    ADD FOREIGN KEY (organization_id, escalation_policy_id) REFERENCES escalation_policy (organization_id, id);

CREATE INDEX integration_escalation_policy_idx ON integration (organization_id, escalation_policy_id);

-- One pass of a group through a policy, with its repeats. A group gets a new
-- run each time it returns to firing, so the same step can page the same
-- person again. A policy can be deleted, and the history stays.
CREATE TABLE escalation_run (
    organization_id      uuid        NOT NULL,
    id                   uuid        NOT NULL,
    alert_group_id       uuid        NOT NULL,
    escalation_policy_id uuid,
    started_at           timestamptz NOT NULL,
    ended_at             timestamptz,
    end_reason           text,
    PRIMARY KEY (organization_id, id),
    FOREIGN KEY (organization_id, alert_group_id) REFERENCES alert_group (organization_id, id),
    FOREIGN KEY (organization_id, escalation_policy_id)
        REFERENCES escalation_policy (organization_id, id) ON DELETE SET NULL (escalation_policy_id),
    CONSTRAINT escalation_run_end_reason_check
        CHECK (end_reason IN ('acknowledged', 'snoozed', 'resolved', 'suppressed', 'exhausted')),
    CONSTRAINT escalation_run_ended_check CHECK ((ended_at IS NULL) = (end_reason IS NULL))
);

-- At most one running escalation per group.
CREATE UNIQUE INDEX escalation_run_active_key ON escalation_run (organization_id, alert_group_id) WHERE ended_at IS NULL;
CREATE INDEX escalation_run_policy_idx ON escalation_run (organization_id, escalation_policy_id);

-- The step that falls due. It can be one after the last: the end of a loop.
ALTER TABLE alert_group_timer
    ADD COLUMN escalation_run_id uuid,
    ADD COLUMN loop_number       integer,
    ADD COLUMN step_position     integer,
    ADD FOREIGN KEY (organization_id, escalation_run_id) REFERENCES escalation_run (organization_id, id),
    ADD CONSTRAINT alert_group_timer_step_check
        CHECK (num_nonnulls(escalation_run_id, loop_number, step_position) = CASE kind WHEN 'escalation_step' THEN 3 ELSE 0 END);

CREATE UNIQUE INDEX alert_group_timer_step_key
    ON alert_group_timer (organization_id, escalation_run_id, loop_number, step_position)
    WHERE kind = 'escalation_step';

-- Who has acknowledged. A plain value: a user can be deleted.
ALTER TABLE alert_group
    ADD COLUMN acknowledged_by_user_id uuid,
    ADD COLUMN acknowledged_at timestamptz,
    ADD CONSTRAINT alert_group_acknowledged_check CHECK ((acknowledged_by_user_id IS NULL) = (acknowledged_at IS NULL));

-- A notification comes from an event or from a step of a run. alert_group_id
-- is NULL for a notice of a run: it pages nobody. user_id and
-- chat_channel_id say who the recipient is; both are NULL for the chat of
-- the server. They are plain values, like alert_event_id.
ALTER TABLE notification
    ALTER COLUMN alert_event_id DROP NOT NULL,
    ALTER COLUMN alert_event_received_at DROP NOT NULL,
    ADD COLUMN escalation_run_id uuid,
    ADD COLUMN loop_number       integer,
    ADD COLUMN step_position     integer,
    ADD COLUMN user_id           uuid,
    ADD COLUMN chat_channel_id   uuid,
    ADD COLUMN rule_position     integer NOT NULL DEFAULT 0, -- of the contact method of a person
    ADD FOREIGN KEY (organization_id, escalation_run_id) REFERENCES escalation_run (organization_id, id),
    ADD CONSTRAINT notification_origin_check CHECK (
        num_nonnulls(alert_event_id, alert_event_received_at) = CASE WHEN escalation_run_id IS NULL THEN 2 ELSE 0 END
        AND num_nonnulls(escalation_run_id, loop_number, step_position) IN (0, 3));

-- The key of ADR-0006: a step pages a person once per loop and channel.
CREATE UNIQUE INDEX notification_idempotency_key
    ON notification (organization_id, alert_group_id, escalation_run_id, loop_number, step_position,
        user_id, chat_channel_id, channel, rule_position) NULLS NOT DISTINCT
    WHERE escalation_run_id IS NOT NULL;

-- +goose Down
DELETE FROM notification WHERE escalation_run_id IS NOT NULL;
ALTER TABLE notification
    DROP COLUMN escalation_run_id, DROP COLUMN loop_number, DROP COLUMN step_position,
    DROP COLUMN user_id, DROP COLUMN chat_channel_id, DROP COLUMN rule_position,
    ALTER COLUMN alert_event_id SET NOT NULL, ALTER COLUMN alert_event_received_at SET NOT NULL;
ALTER TABLE alert_group DROP COLUMN acknowledged_by_user_id, DROP COLUMN acknowledged_at;
DELETE FROM alert_group_timer WHERE kind = 'escalation_step';
ALTER TABLE alert_group_timer DROP COLUMN escalation_run_id, DROP COLUMN loop_number, DROP COLUMN step_position;
DROP TABLE escalation_run;
ALTER TABLE integration DROP COLUMN escalation_policy_id;
DROP TABLE escalation_step;
DROP TABLE escalation_policy;
ALTER TABLE team DROP COLUMN shared_chat_channel_id;
DROP TABLE chat_channel;
