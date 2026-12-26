-- SPDX-License-Identifier: Apache-2.0
--
-- The log of every try to send a message, test pages included (backlog task
-- EXC-218, requirement N11). Taken from docs/design/schema-v0.sql.

-- +goose Up
-- The row of the outbox knows only the last error. A number that is missing
-- here is a try whose process disappeared before it knew the result. user_id
-- and chat_channel_id are plain values, as in notification.
CREATE TABLE notification_attempt (
    organization_id uuid        NOT NULL,
    id              bigint      GENERATED ALWAYS AS IDENTITY,
    notification_id uuid,       -- NULL for a test page
    user_id         uuid,
    chat_channel_id uuid,
    channel         text        NOT NULL,
    attempt_number  integer     NOT NULL,
    is_test         boolean     NOT NULL,
    outcome         text        NOT NULL,
    error           text,
    started_at      timestamptz NOT NULL,
    finished_at     timestamptz NOT NULL,
    PRIMARY KEY (organization_id, id),
    FOREIGN KEY (organization_id) REFERENCES organization (id),
    FOREIGN KEY (organization_id, notification_id) REFERENCES notification (organization_id, id),
    CONSTRAINT notification_attempt_channel_check CHECK (channel IN ('telegram', 'email')),
    CONSTRAINT notification_attempt_outcome_check CHECK (outcome IN ('accepted', 'rate_limited', 'timeout', 'temporary_failure', 'permanent_failure')),
    CONSTRAINT notification_attempt_error_check CHECK ((outcome = 'accepted') = (error IS NULL)),
    CONSTRAINT notification_attempt_number_check CHECK (attempt_number >= 1),
    CONSTRAINT notification_attempt_test_check CHECK (is_test = (notification_id IS NULL))
);

CREATE INDEX notification_attempt_notification_idx
    ON notification_attempt (organization_id, notification_id, attempt_number);

CREATE TRIGGER notification_attempt_append_only
    BEFORE UPDATE OR DELETE OR TRUNCATE ON notification_attempt
    FOR EACH STATEMENT EXECUTE FUNCTION refuse_change();

-- +goose Down
DROP TABLE notification_attempt;
