-- SPDX-License-Identifier: Apache-2.0
--
-- The queue of each chat (backlog task EXC-212). All replicas share it, so
-- that a chat gets one message at a time, and no more than the provider
-- takes.

-- +goose Up
CREATE TABLE send_slot (
    organization_id uuid        NOT NULL,
    channel         text        NOT NULL,
    recipient       text        NOT NULL,
    -- When the next message may go. It is moved ahead while a process sends
    -- one, and while the provider asks to wait.
    free_at         timestamptz NOT NULL,
    -- Every message moves it ahead by the time that the provider wants
    -- between two. A burst is how far it may be ahead of the clock.
    paced_until     timestamptz NOT NULL,
    PRIMARY KEY (organization_id, channel, recipient),
    FOREIGN KEY (organization_id) REFERENCES organization (id)
);

-- +goose Down
DROP TABLE send_slot;
