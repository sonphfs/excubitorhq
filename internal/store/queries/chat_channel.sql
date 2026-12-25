/* SPDX-License-Identifier: Apache-2.0 */

-- name: InsertChatChannel :one
INSERT INTO chat_channel (organization_id, id, provider, external_chat_id, title, created_at, updated_at)
VALUES (@organization_id, @id, @provider, @external_chat_id, @title, @created_at, @created_at)
RETURNING *;

-- name: GetChatChannel :one
SELECT * FROM chat_channel WHERE organization_id = @organization_id AND id = @id;

-- name: ListChatChannels :many
SELECT * FROM chat_channel
WHERE organization_id = @organization_id AND id::text > @after_id::text
ORDER BY id::text
LIMIT @max_rows;

-- name: UpdateChatChannelTitle :one
UPDATE chat_channel SET title = $3, updated_at = $4
WHERE organization_id = $1 AND id = $2
RETURNING *;

-- name: DeleteChatChannel :execrows
DELETE FROM chat_channel WHERE organization_id = @organization_id AND id = @id;
