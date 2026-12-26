/* SPDX-License-Identifier: Apache-2.0 */

-- Runs before the organization is known: the token tells it. It also returns
-- what the events of the integration have used on this UTC day.
-- name: GetIntegrationOfToken :one
SELECT i.organization_id, i.id, coalesce(u.used_bytes, 0)::bigint AS used_today
FROM integration_token AS t
JOIN integration AS i ON i.organization_id = t.organization_id AND i.id = t.integration_id
LEFT JOIN ingest_usage AS u ON u.organization_id = i.organization_id AND u.integration_id = i.id
    AND u.day = date(timezone('UTC', @present::timestamptz))
WHERE t.token_hash = @token_hash AND (t.expires_at IS NULL OR t.expires_at > @present::timestamptz) AND i.disabled_at IS NULL AND i.deleted_at IS NULL;

-- name: AddIngestUsage :exec
INSERT INTO ingest_usage AS u (organization_id, integration_id, day, used_bytes)
SELECT @organization_id, i.id, @day, @used_bytes
FROM integration AS i WHERE i.organization_id = @organization_id AND i.id = @integration_id
ON CONFLICT (organization_id, integration_id, day) DO UPDATE SET used_bytes = u.used_bytes + excluded.used_bytes;

-- name: SetIntegrationToken :exec
INSERT INTO integration_token (organization_id, id, integration_id, token_prefix, token_hash, created_at)
VALUES (@organization_id, @id, @integration_id, @token_prefix, @token_hash, @created_at)
ON CONFLICT (organization_id, id) DO UPDATE
SET token_hash = excluded.token_hash, created_at = excluded.created_at
WHERE integration_token.token_hash <> excluded.token_hash;

-- name: InsertIntegration :one
INSERT INTO integration (organization_id, id, service_id, name, source_type, mapping_expression, escalation_policy_id, created_at, updated_at)
VALUES (@organization_id, @id, @service_id, @name, @source_type, @mapping_expression, @escalation_policy_id, @created_at, @created_at)
RETURNING *;

-- name: GetIntegration :one
SELECT * FROM integration WHERE organization_id = @organization_id AND id = @id AND deleted_at IS NULL;

-- name: ListIntegrations :many
SELECT * FROM integration
WHERE organization_id = @organization_id AND name > @after_name AND deleted_at IS NULL
ORDER BY name
LIMIT @max_rows;

-- name: LockIntegration :one
SELECT * FROM integration
WHERE organization_id = @organization_id AND id = @id AND deleted_at IS NULL
FOR NO KEY UPDATE;

-- name: UpdateIntegration :one
UPDATE integration SET service_id = $3, name = $4, mapping_expression = $5, updated_at = $6, escalation_policy_id = $7
WHERE organization_id = $1 AND id = $2
RETURNING *;

-- name: DeleteIntegration :execrows
UPDATE integration SET deleted_at = $3, service_id = NULL, escalation_policy_id = NULL
WHERE organization_id = $1 AND id = $2 AND deleted_at IS NULL;

-- name: ListRoutes :many
SELECT integration_id, condition, escalation_policy_id
FROM integration_route
WHERE organization_id = @organization_id AND integration_id = ANY (@integration_ids::uuid[])
ORDER BY integration_id, position;

-- name: InsertRoute :exec
INSERT INTO integration_route (organization_id, integration_id, position, condition, escalation_policy_id)
VALUES (@organization_id, @integration_id, @position, @condition, @escalation_policy_id);

-- name: DeleteRoutes :exec
DELETE FROM integration_route WHERE organization_id = @organization_id AND integration_id = @integration_id;

-- The hours of the team that owns the service of an integration, or the policy
-- if there is no service. No row means that it has none.
-- name: GetHoursOfIntegration :one
SELECT t.working_hours
FROM integration AS i
LEFT JOIN service AS s ON s.organization_id = i.organization_id AND s.id = i.service_id
LEFT JOIN escalation_policy AS p ON p.organization_id = i.organization_id AND p.id = i.escalation_policy_id
JOIN team AS t ON t.organization_id = i.organization_id AND t.id = coalesce(s.team_id, p.team_id)
WHERE i.organization_id = @organization_id AND i.id = @id AND t.working_hours IS NOT NULL;

-- name: DeleteTokensOfIntegration :exec
DELETE FROM integration_token WHERE organization_id = @organization_id AND integration_id = @integration_id;

-- name: InsertIntegrationToken :one
INSERT INTO integration_token (organization_id, id, integration_id, token_prefix, token_hash, created_at)
VALUES (@organization_id, @id, @integration_id, @token_prefix, @token_hash, @created_at)
RETURNING *;

-- name: ListIntegrationTokens :many
SELECT * FROM integration_token
WHERE organization_id = @organization_id AND integration_id = @integration_id AND id::text > @after_id::text
ORDER BY id::text
LIMIT @max_rows;

-- A token that ends earlier keeps its end.
-- name: ExpireIntegrationTokens :exec
UPDATE integration_token SET expires_at = least(expires_at, $3::timestamptz)
WHERE organization_id = $1 AND integration_id = $2 AND id <> $4;

-- name: DeleteIntegrationToken :execrows
DELETE FROM integration_token
WHERE organization_id = @organization_id AND integration_id = @integration_id AND id = @id;
