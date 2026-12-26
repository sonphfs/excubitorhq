/* SPDX-License-Identifier: Apache-2.0 */

-- name: InsertAPIToken :one
INSERT INTO api_token (organization_id, id, user_id, name, token_prefix, token_hash, created_at)
VALUES (@organization_id, @id, @user_id, @name, @token_prefix, @token_hash, @created_at)
RETURNING *;

-- name: ListAPITokens :many
SELECT * FROM api_token
WHERE organization_id = @organization_id AND user_id = @user_id AND id::text > @after_id::text
ORDER BY id::text
LIMIT @max_rows;

-- name: DeleteAPIToken :execrows
DELETE FROM api_token WHERE organization_id = @organization_id AND user_id = @user_id AND id = @id;

-- Runs before the organization is known: the token tells it.
-- name: GetUserOfAPIToken :one
SELECT u.organization_id, u.id, u.role, t.id AS token_id
FROM api_token AS t
JOIN users AS u ON u.organization_id = t.organization_id AND u.id = t.user_id
WHERE t.token_hash = @token_hash;
