/* SPDX-License-Identifier: Apache-2.0 */

-- Each array has one value per event. The IDs follow the order of the arrays.
-- An event whose payload is in an earlier row of the same day points to that
-- row (ADR-0010). body_event_ids has a guess for each event, 0 for none; a
-- wrong one has no effect. The bounds let PostgreSQL plan for one partition.
-- The notification wakes the engine (ADR-0003). PostgreSQL delivers it when
-- the transaction commits.
-- name: InsertEvents :many
WITH added AS (
    INSERT INTO alert_event
        (organization_id, integration_id, received_at, content_type, payload_size, payload_hash, raw_payload, body_event_id)
    SELECT
        @organization_id, m.integration_id, m.received_at, m.content_type, m.payload_size, m.payload_hash,
        CASE WHEN m.body_event_id IS NULL THEN m.raw_payload END, m.body_event_id
    FROM (
        SELECT
            n.position, n.integration_id, n.received_at, n.content_type, n.payload_size, n.payload_hash, n.raw_payload,
            (
                SELECT b.id
                FROM alert_event AS b
                WHERE b.organization_id = @organization_id AND b.id = n.body_event_id AND b.received_at = n.body_received_at
                  AND b.received_at >= @bodies_from::timestamptz AND b.received_at < @bodies_until::timestamptz
                  AND b.integration_id = n.integration_id AND b.payload_hash = n.payload_hash AND b.raw_payload IS NOT NULL
            ) AS body_event_id
        FROM (
            SELECT
                generate_series(1, cardinality(@integration_ids::uuid[])) AS position,
                unnest(@integration_ids::uuid[]) AS integration_id, unnest(@received_at::timestamptz[]) AS received_at,
                nullif(unnest(@content_types::text[]), '') AS content_type, unnest(@payload_sizes::integer[]) AS payload_size,
                unnest(@payload_hashes::bytea[]) AS payload_hash, unnest(@raw_payloads::bytea[]) AS raw_payload,
                unnest(@body_event_ids::bigint[]) AS body_event_id, unnest(@body_received_at::timestamptz[]) AS body_received_at
        ) AS n
    ) AS m
    ORDER BY m.position
    RETURNING id, body_event_id
)
SELECT added.id, (added.body_event_id IS NULL)::boolean AS holds_body, pg_notify('excubitor_inbox', '')::text AS hint FROM added ORDER BY added.id;

-- Locks one integration that has work, so that two engines never mix up the
-- order of its events.
-- name: LockIntegrationWithEvents :one
SELECT i.id, i.source_type, i.mapping_expression, i.escalation_policy_id
FROM integration AS i
WHERE i.organization_id = @organization_id
  AND EXISTS (
      SELECT FROM alert_event AS e
      WHERE e.organization_id = i.organization_id AND e.integration_id = i.id AND e.processed_at IS NULL
  )
ORDER BY i.id
LIMIT 1
FOR NO KEY UPDATE OF i SKIP LOCKED;

-- name: ListUnprocessedEvents :many
SELECT id, received_at, raw_payload, body_event_id
FROM alert_event
WHERE organization_id = @organization_id AND integration_id = @integration_id AND processed_at IS NULL
ORDER BY id
LIMIT @max_rows;

-- Returns the payloads that later events of the same days point to.
-- name: ListEventBodies :many
SELECT id, raw_payload
FROM alert_event
WHERE organization_id = @organization_id AND id = ANY (@ids::bigint[])
  AND received_at >= @received_from AND received_at < @received_until;

-- name: MarkEventProcessed :exec
UPDATE alert_event
SET processed_at = $4, outcome = $5, normalized = $6, mapping_error = $7, alert_group_id = $8
WHERE organization_id = $1 AND id = $2 AND received_at = $3;

-- name: ListUnmappableEvents :many
SELECT id, received_at, content_type, payload_size, mapping_error
FROM alert_event
WHERE organization_id = @organization_id AND integration_id = @integration_id AND outcome = 'unmappable' AND id < @before_id
ORDER BY id DESC
LIMIT @max_rows;

-- name: GetUnmappableEvent :one
SELECT id, received_at, content_type, payload_size, mapping_error, raw_payload, body_event_id
FROM alert_event
WHERE organization_id = @organization_id AND integration_id = @integration_id AND outcome = 'unmappable' AND id = @id;

-- What waits for an engine. $2 is the present time.
-- name: InboxBacklog :one
SELECT count(*) AS count, coalesce(min(received_at), $2)::timestamptz AS oldest
FROM alert_event
WHERE organization_id = $1 AND processed_at IS NULL;
