/* SPDX-License-Identifier: Apache-2.0 */

-- name: InsertAPIToken :one
INSERT INTO api_token (organization_id, id, user_id, role, name, scope, token_prefix, token_hash, created_at, expires_at)
VALUES (@organization_id, @id, @user_id, @role, @name, @scope, @token_prefix, @token_hash, @created_at, @expires_at)
RETURNING *;

-- name: ListAPITokens :many
SELECT * FROM api_token
WHERE organization_id = @organization_id AND user_id = @user_id::uuid AND id::text > @after_id::text
ORDER BY id::text
LIMIT @max_rows;

-- name: ListServiceTokens :many
SELECT * FROM api_token
WHERE organization_id = @organization_id AND user_id IS NULL AND id::text > @after_id::text
ORDER BY id::text
LIMIT @max_rows;

-- name: DeleteAPIToken :execrows
DELETE FROM api_token WHERE organization_id = @organization_id AND user_id = @user_id::uuid AND id = @id;

-- name: DeleteServiceToken :execrows
DELETE FROM api_token WHERE organization_id = @organization_id AND user_id IS NULL AND id = @id;

-- Runs before the organization is known: the token tells it.
-- name: GetUserOfAPIToken :one
SELECT t.organization_id, t.id, t.user_id, coalesce(u.role, t.role)::text AS role, t.scope, t.last_used_at
FROM api_token AS t
LEFT JOIN users AS u ON u.organization_id = t.organization_id AND u.id = t.user_id
WHERE t.token_hash = @token_hash AND (t.expires_at IS NULL OR t.expires_at > @present::timestamptz);

-- Many requests can come at once. Only the first of them writes.
-- name: TouchAPIToken :exec
UPDATE api_token SET last_used_at = $3
WHERE organization_id = $1 AND id = $2 AND (last_used_at IS NULL OR last_used_at <= $4);
