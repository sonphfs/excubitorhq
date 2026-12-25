/* SPDX-License-Identifier: Apache-2.0 */

-- Runs before the organization is known: the token tells it.
-- name: GetIntegrationOfToken :one
SELECT i.organization_id, i.id
FROM integration_token AS t
JOIN integration AS i ON i.organization_id = t.organization_id AND i.id = t.integration_id
WHERE t.token_hash = @token_hash AND (t.expires_at IS NULL OR t.expires_at > @present::timestamptz) AND i.disabled_at IS NULL;

-- name: SetIntegrationToken :exec
INSERT INTO integration_token (organization_id, id, integration_id, token_prefix, token_hash, created_at)
VALUES (@organization_id, @id, @integration_id, @token_prefix, @token_hash, @created_at)
ON CONFLICT (organization_id, id) DO UPDATE
SET token_hash = excluded.token_hash, created_at = excluded.created_at
WHERE integration_token.token_hash <> excluded.token_hash;
