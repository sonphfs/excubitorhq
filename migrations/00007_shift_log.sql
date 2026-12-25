-- SPDX-License-Identifier: Apache-2.0
--
-- The shifts that have taken place (backlog task EXC-180, ADR-0013). At any
-- instant a schedule has at most one person on call, so the schedule and the
-- start of the shift identify a row.

-- +goose Up
-- The IDs are plain values: a schedule or a user can be deleted, and the
-- history stays.
CREATE TABLE oncall_shift_log (
    organization_id uuid        NOT NULL,
    schedule_id     uuid        NOT NULL,
    starts_at       timestamptz NOT NULL,
    ends_at         timestamptz NOT NULL,
    user_id         uuid        NOT NULL,
    override_id     uuid,                 -- NULL for a shift of the rotation
    recorded_at     timestamptz NOT NULL,
    PRIMARY KEY (organization_id, schedule_id, starts_at),
    FOREIGN KEY (organization_id) REFERENCES organization (id),
    CONSTRAINT oncall_shift_log_range_check CHECK (ends_at > starts_at)
);

-- The trigger also stops the owner of the table, which the server is as long
-- as it uses the same database role as "excubitor migrate".
-- +goose StatementBegin
CREATE FUNCTION refuse_change() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION '% is append-only: % is not allowed', TG_TABLE_NAME, TG_OP USING ERRCODE = 'insufficient_privilege';
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER oncall_shift_log_append_only
    BEFORE UPDATE OR DELETE OR TRUNCATE ON oncall_shift_log
    FOR EACH STATEMENT EXECUTE FUNCTION refuse_change();

-- recorded_until: the log is complete up to this instant, and the rules of
-- the schedule count from it on. record_at: when the engine looks again.
ALTER TABLE schedule ADD COLUMN recorded_until timestamptz, ADD COLUMN record_at timestamptz;
UPDATE schedule SET recorded_until = created_at, record_at = created_at;
ALTER TABLE schedule ALTER COLUMN recorded_until SET NOT NULL, ALTER COLUMN record_at SET NOT NULL;
CREATE INDEX schedule_record_idx ON schedule (organization_id, record_at);

-- +goose Down
ALTER TABLE schedule DROP COLUMN recorded_until, DROP COLUMN record_at;
DROP TABLE oncall_shift_log;
DROP FUNCTION refuse_change();
