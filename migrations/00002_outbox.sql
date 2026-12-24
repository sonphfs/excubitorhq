-- SPDX-License-Identifier: Apache-2.0
--
-- The outbox (backlog task EXC-113, ADR-0003, ADR-0006). This is the thin
-- version of the first vertical slice: one row per event and chat, with the
-- finished text. Alert groups, escalation and people arrive in M1a and
-- change what a row points to; the states and the lease stay.

-- +goose Up
CREATE TABLE notification (
    organization_id         uuid        NOT NULL,
    id                      uuid        NOT NULL,
    alert_event_id          bigint      NOT NULL, -- plain values, no foreign key (ADR-0010)
    alert_event_received_at timestamptz NOT NULL,
    channel                 text        NOT NULL,
    recipient               text        NOT NULL,
    message                 text        NOT NULL,
    status                  text        NOT NULL DEFAULT 'pending',
    attempt_count           integer     NOT NULL DEFAULT 0,
    next_attempt_at         timestamptz NOT NULL,
    lease_owner             text,
    lease_expires_at        timestamptz,
    provider_message_id     text,
    last_error              text,
    created_at              timestamptz NOT NULL,
    sent_at                 timestamptz,
    failed_at               timestamptz,
    PRIMARY KEY (organization_id, id),
    FOREIGN KEY (organization_id) REFERENCES organization (id),
    -- Created exactly once, even if an event were processed twice.
    CONSTRAINT notification_once_key UNIQUE (organization_id, alert_event_id, channel, recipient),
    CONSTRAINT notification_channel_check CHECK (channel IN ('telegram')),
    CONSTRAINT notification_status_check CHECK (status IN ('pending', 'sending', 'sent', 'failed')),
    CONSTRAINT notification_lease_check
        CHECK ((status = 'sending') = (lease_expires_at IS NOT NULL AND lease_owner IS NOT NULL)),
    CONSTRAINT notification_sent_check CHECK ((status = 'sent') = (sent_at IS NOT NULL)),
    CONSTRAINT notification_failed_check CHECK ((status = 'failed') = (failed_at IS NOT NULL))
);

CREATE INDEX notification_pending_idx
    ON notification (organization_id, next_attempt_at)
    WHERE status = 'pending';

CREATE INDEX notification_lease_idx
    ON notification (organization_id, lease_expires_at)
    WHERE status = 'sending';

-- +goose Down
DROP TABLE notification;
