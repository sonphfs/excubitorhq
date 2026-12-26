/* SPDX-License-Identifier: Apache-2.0 */

-- Replaces the code that the user may have.
-- name: SaveLinkCode :exec
INSERT INTO chat_link_code (organization_id, user_id, provider, code_hash, created_at, expires_at)
VALUES (@organization_id, @user_id, @provider, @code_hash, @created_at, @expires_at)
ON CONFLICT (organization_id, user_id, provider) DO UPDATE
SET code_hash = excluded.code_hash, created_at = excluded.created_at, expires_at = excluded.expires_at;

-- name: TakeLinkCode :one
DELETE FROM chat_link_code
WHERE organization_id = @organization_id AND provider = @provider AND code_hash = @code_hash AND expires_at > @present
RETURNING user_id;

-- name: InsertChatIdentity :exec
INSERT INTO chat_identity (organization_id, id, user_id, provider, external_user_id, external_username, linked_at)
VALUES (@organization_id, @id, @user_id, @provider, @external_user_id, @external_username, @linked_at);

-- The code has proven that the account belongs to the user.
-- name: InsertTelegramMethod :exec
INSERT INTO contact_method (organization_id, id, user_id, type, chat_identity_id, verified_at, created_at)
VALUES (@organization_id, @id, @user_id, 'telegram', @chat_identity_id, @created_at::timestamptz, @created_at::timestamptz);

-- name: GetUserOfChatAccount :one
SELECT u.* FROM users AS u
JOIN chat_identity AS c ON c.organization_id = u.organization_id AND c.user_id = u.id
WHERE u.organization_id = @organization_id AND c.provider = @provider AND c.external_user_id = @external_user_id AND c.unlinked_at IS NULL;

-- name: UnlinkChatAccount :one
UPDATE chat_identity SET unlinked_at = $4
WHERE organization_id = $1 AND provider = $2 AND external_user_id = $3 AND unlinked_at IS NULL
RETURNING id;

-- name: UnlinkChatIdentity :exec
UPDATE chat_identity SET unlinked_at = $3
WHERE organization_id = $1 AND id = $2 AND unlinked_at IS NULL;

-- name: DeleteMethodOfChatIdentity :exec
DELETE FROM contact_method WHERE organization_id = @organization_id AND chat_identity_id = @chat_identity_id;
