/* SPDX-License-Identifier: Apache-2.0 */

-- The notification wakes the engine (ADR-0003). PostgreSQL delivers it when
-- the transaction commits.
-- name: InsertEvent :one
WITH added AS (
    INSERT INTO alert_event
        (organization_id, integration_id, received_at, content_type, payload_size, payload_hash, raw_payload)
    VALUES
        (@organization_id, @integration_id, @received_at, sqlc.narg(content_type), @payload_size, @payload_hash, @raw_payload)
    RETURNING id
)
SELECT added.id, pg_notify('excubitor_inbox', '')::text AS hint FROM added;

-- Locks one integration that has work, so that two engines never mix up the
-- order of its events.
-- name: LockIntegrationWithEvents :one
SELECT i.id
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
SELECT id, received_at, raw_payload
FROM alert_event
WHERE organization_id = @organization_id AND integration_id = @integration_id AND processed_at IS NULL
ORDER BY id
LIMIT @max_rows;

-- name: MarkEventProcessed :exec
UPDATE alert_event
SET processed_at = $4, outcome = $5, mapping_error = $6
WHERE organization_id = $1 AND id = $2 AND received_at = $3;
