-- SPDX-License-Identifier: Apache-2.0
--
-- Spike EXC-091: throwaway schema for comparing two hot path designs.
-- This is not the project schema. Table names carry the spike_ prefix so
-- that nothing here is mistaken for a migration.

SET client_min_messages = warning;
DROP TABLE IF EXISTS spike_job, spike_event, spike_cursor, spike_group, spike_latency CASCADE;

-- Inbox. Both designs write one row here per received event.
CREATE TABLE spike_event (
    id             bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    integration_id int         NOT NULL,
    fingerprint    text        NOT NULL,
    payload        text        NOT NULL,
    received_at    timestamptz NOT NULL
);
CREATE INDEX spike_event_integration_id_idx ON spike_event (integration_id, id);
-- The generated payload is one repeated character, which PostgreSQL would
-- compress to almost nothing. EXTERNAL storage turns compression off, so
-- every payload byte is written. Real JSON compresses, so this is the
-- expensive end of the range, not the typical case.
ALTER TABLE spike_event ALTER COLUMN payload SET STORAGE EXTERNAL;

-- Design A only: one job row per event, in the style of a job queue. A job
-- is fetched (available -> running) and later completed (running ->
-- completed), each in its own transaction. Completed rows stay until a
-- cleaner removes them; the spike does not run a cleaner.
CREATE TABLE spike_job (
    id           bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    event_id     bigint      NOT NULL,
    state        text        NOT NULL DEFAULT 'available',
    attempted_at timestamptz,
    finalized_at timestamptz
);
CREATE INDEX spike_job_fetch_idx ON spike_job (id) WHERE state = 'available';

-- Design B only: one cursor row per integration. The engine locks a cursor,
-- reads the next batch of that integration in id order, and moves the cursor.
CREATE TABLE spike_cursor (
    integration_id int    PRIMARY KEY,
    last_event_id  bigint NOT NULL DEFAULT 0
);
INSERT INTO spike_cursor (integration_id) SELECT generate_series(1, 20);

-- The work both designs do per event: upsert the alert group.
CREATE TABLE spike_group (
    integration_id int         NOT NULL,
    fingerprint    text        NOT NULL,
    event_count    bigint      NOT NULL DEFAULT 1,
    last_event_at  timestamptz NOT NULL,
    PRIMARY KEY (integration_id, fingerprint)
);

-- Measurement only: one row per processed event. Unlogged, written by both
-- designs, so its cost is the same on each side.
CREATE UNLOGGED TABLE spike_latency (
    event_id    bigint      NOT NULL,
    received_at timestamptz NOT NULL,
    done_at     timestamptz NOT NULL
);

CREATE OR REPLACE FUNCTION spike_upsert_group(p_integration int, p_fingerprint text, p_at timestamptz)
RETURNS void LANGUAGE sql AS $$
    INSERT INTO spike_group (integration_id, fingerprint, last_event_at)
    VALUES (p_integration, p_fingerprint, p_at)
    ON CONFLICT (integration_id, fingerprint)
    DO UPDATE SET event_count = spike_group.event_count + 1, last_event_at = EXCLUDED.last_event_at;
$$;

-- Design A, producer: the event and its job in one transaction.
CREATE OR REPLACE FUNCTION spike_a_produce(p_integration int, p_fingerprint text, p_payload text)
RETURNS void LANGUAGE plpgsql AS $$
DECLARE v_id bigint;
BEGIN
    INSERT INTO spike_event (integration_id, fingerprint, payload, received_at)
    VALUES (p_integration, p_fingerprint, p_payload, clock_timestamp())
    RETURNING id INTO v_id;
    INSERT INTO spike_job (event_id) VALUES (v_id);
END $$;

-- Design A, worker step 1: fetch one job. Returns 0 when none is available.
CREATE OR REPLACE FUNCTION spike_a_fetch() RETURNS bigint LANGUAGE plpgsql AS $$
DECLARE v_id bigint;
BEGIN
    SELECT id INTO v_id FROM spike_job
    WHERE state = 'available' ORDER BY id LIMIT 1 FOR UPDATE SKIP LOCKED;
    IF v_id IS NULL THEN RETURN 0; END IF;
    UPDATE spike_job SET state = 'running', attempted_at = clock_timestamp() WHERE id = v_id;
    RETURN v_id;
END $$;

-- Design A, worker step 2: do the work and complete the job.
CREATE OR REPLACE FUNCTION spike_a_complete(p_job bigint) RETURNS void LANGUAGE plpgsql AS $$
DECLARE e spike_event%ROWTYPE;
BEGIN
    SELECT ev.* INTO e FROM spike_event ev JOIN spike_job j ON j.event_id = ev.id WHERE j.id = p_job;
    PERFORM spike_upsert_group(e.integration_id, e.fingerprint, e.received_at);
    UPDATE spike_job SET state = 'completed', finalized_at = clock_timestamp() WHERE id = p_job;
    INSERT INTO spike_latency VALUES (e.id, e.received_at, clock_timestamp());
END $$;

-- Design B, producer: the event only.
CREATE OR REPLACE FUNCTION spike_b_produce(p_integration int, p_fingerprint text, p_payload text)
RETURNS void LANGUAGE sql AS $$
    INSERT INTO spike_event (integration_id, fingerprint, payload, received_at)
    VALUES (p_integration, p_fingerprint, p_payload, clock_timestamp());
$$;

-- Design B, engine: lock one integration that has unread events, process up
-- to p_limit of them in id order, move the cursor. Returns the number of
-- events processed; 0 when every integration is either empty or locked by
-- another engine.
--
-- Known simplification: a row with a lower id that commits after a higher
-- one has been read would be skipped. The real design has to close this gap
-- (ADR-0008); the spike ignores it because it does not change the write load.
CREATE OR REPLACE FUNCTION spike_b_batch(p_limit int) RETURNS int LANGUAGE plpgsql AS $$
DECLARE
    c spike_cursor%ROWTYPE;
    e record;
    v_last bigint;
    v_n int := 0;
BEGIN
    SELECT * INTO c FROM spike_cursor cur
    WHERE EXISTS (SELECT 1 FROM spike_event ev
                  WHERE ev.integration_id = cur.integration_id AND ev.id > cur.last_event_id)
    LIMIT 1 FOR UPDATE SKIP LOCKED;
    IF NOT FOUND THEN RETURN 0; END IF;

    FOR e IN SELECT id, integration_id, fingerprint, received_at FROM spike_event
             WHERE integration_id = c.integration_id AND id > c.last_event_id
             ORDER BY id LIMIT p_limit
    LOOP
        PERFORM spike_upsert_group(e.integration_id, e.fingerprint, e.received_at);
        INSERT INTO spike_latency VALUES (e.id, e.received_at, clock_timestamp());
        v_last := e.id;
        v_n := v_n + 1;
    END LOOP;

    IF v_n > 0 THEN
        UPDATE spike_cursor SET last_event_id = v_last WHERE integration_id = c.integration_id;
    END IF;
    RETURN v_n;
END $$;
