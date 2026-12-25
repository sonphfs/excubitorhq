-- SPDX-License-Identifier: Apache-2.0
--
-- The event log of an alert group (backlog task EXC-160, ADR-0008). Taken
-- from docs/design/schema-v0.sql.

-- +goose Up
-- Every change of the state of a group, with the actor and the time, and the
-- first page of each time it fires. The changes of one group are written one
-- after the other, so the IDs give their order; occurred_at can be equal.
-- actor_user_id is a plain value: a user can be deleted, and the history
-- stays.
CREATE TABLE alert_group_event (
    organization_id uuid        NOT NULL,
    id              bigint      GENERATED ALWAYS AS IDENTITY,
    alert_group_id  uuid        NOT NULL,
    kind            text        NOT NULL,
    from_status     text,
    to_status       text,
    actor_kind      text        NOT NULL,
    actor_user_id   uuid,
    occurred_at     timestamptz NOT NULL,
    PRIMARY KEY (organization_id, id),
    FOREIGN KEY (organization_id, alert_group_id) REFERENCES alert_group (organization_id, id),
    CONSTRAINT alert_group_event_kind_check CHECK (kind IN (
        'created', 'notified', 'acknowledged', 'acknowledgement_expired',
        'snoozed', 'snooze_expired', 'resolved', 'reopened',
        'suppressed', 'unsuppressed', 'escalated', 'escalation_exhausted')),
    CONSTRAINT alert_group_event_actor_check CHECK (actor_kind IN ('user', 'source', 'system')),
    CONSTRAINT alert_group_event_actor_user_check CHECK ((actor_kind = 'user') = (actor_user_id IS NOT NULL))
);

CREATE INDEX alert_group_event_group_idx ON alert_group_event (organization_id, alert_group_id, id);

CREATE TRIGGER alert_group_event_append_only
    BEFORE UPDATE OR DELETE OR TRUNCATE ON alert_group_event
    FOR EACH STATEMENT EXECUTE FUNCTION refuse_change();

-- The group that a message pages for. NULL for any other message: that an
-- alert is over, or that a payload could not be read.
ALTER TABLE notification
    ADD COLUMN alert_group_id uuid,
    ADD FOREIGN KEY (organization_id, alert_group_id) REFERENCES alert_group (organization_id, id);

-- +goose Down
ALTER TABLE notification DROP COLUMN alert_group_id;
DROP TABLE alert_group_event;
