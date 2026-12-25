-- SPDX-License-Identifier: Apache-2.0
--
-- On-call schedules and their overrides (backlog task EXC-178, ADR-0013).
-- Taken from docs/design/schema-v0.sql, with the names of
-- docs/specs/schedule-dst.md. A schedule stores rules, never shifts.

-- +goose Up
CREATE TABLE schedule (
    organization_id uuid        NOT NULL,
    id              uuid        NOT NULL,
    team_id         uuid        NOT NULL,
    name            text        NOT NULL,
    time_zone       text        NOT NULL, -- IANA name; the rules are local to it
    created_at      timestamptz NOT NULL,
    updated_at      timestamptz NOT NULL,
    PRIMARY KEY (organization_id, id),
    FOREIGN KEY (organization_id, team_id) REFERENCES team (organization_id, id),
    CONSTRAINT schedule_name_key UNIQUE (organization_id, team_id, name)
);

-- One rotation. Every schedule has exactly one, at position 0, until
-- schedules get several layers (EXC-303).
CREATE TABLE schedule_layer (
    organization_id uuid    NOT NULL,
    schedule_id     uuid    NOT NULL,
    position        integer NOT NULL,
    frequency       text    NOT NULL,
    start_date      date    NOT NULL, -- local date of the first handover
    handover_time   time    NOT NULL, -- local time of every handover
    PRIMARY KEY (organization_id, schedule_id, position),
    FOREIGN KEY (organization_id, schedule_id) REFERENCES schedule (organization_id, id) ON DELETE CASCADE,
    CONSTRAINT schedule_layer_frequency_check CHECK (frequency IN ('daily', 'weekly'))
);

-- The people of a rotation, in order. A person may appear more than once.
CREATE TABLE schedule_participant (
    organization_id uuid    NOT NULL,
    schedule_id     uuid    NOT NULL,
    layer_position  integer NOT NULL,
    position        integer NOT NULL,
    user_id         uuid    NOT NULL,
    PRIMARY KEY (organization_id, schedule_id, layer_position, position),
    FOREIGN KEY (organization_id, schedule_id, layer_position)
        REFERENCES schedule_layer (organization_id, schedule_id, position) ON DELETE CASCADE,
    FOREIGN KEY (organization_id, user_id) REFERENCES users (organization_id, id)
);

CREATE INDEX schedule_participant_user_idx ON schedule_participant (organization_id, user_id);

-- One person covers a schedule from starts_at up to, but not including,
-- ends_at. Two overrides of a schedule never overlap: the application checks
-- it while it holds the row of the schedule.
CREATE TABLE schedule_override (
    organization_id uuid        NOT NULL,
    id              uuid        NOT NULL,
    schedule_id     uuid        NOT NULL,
    user_id         uuid        NOT NULL,
    starts_at       timestamptz NOT NULL,
    ends_at         timestamptz NOT NULL,
    created_at      timestamptz NOT NULL,
    PRIMARY KEY (organization_id, id),
    FOREIGN KEY (organization_id, schedule_id) REFERENCES schedule (organization_id, id) ON DELETE CASCADE,
    FOREIGN KEY (organization_id, user_id) REFERENCES users (organization_id, id),
    CONSTRAINT schedule_override_range_check CHECK (ends_at > starts_at)
);

CREATE INDEX schedule_override_range_idx ON schedule_override (organization_id, schedule_id, ends_at);
CREATE INDEX schedule_override_user_idx ON schedule_override (organization_id, user_id);

-- +goose Down
DROP TABLE schedule_override;
DROP TABLE schedule_participant;
DROP TABLE schedule_layer;
DROP TABLE schedule;
