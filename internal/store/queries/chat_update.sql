/* SPDX-License-Identifier: Apache-2.0 */

-- Takes or extends the lease. No row means that another process holds it.
-- After a week without an update Telegram goes on with a random number, which
-- can be lower, so an old position is forgotten.
-- name: ClaimChatUpdates :one
INSERT INTO chat_update_lease AS l (organization_id, provider, bot_id, holder, lease_expires_at, next_update_id, last_update_at)
VALUES (@organization_id, @provider, @bot_id, @holder, @lease_expires_at, 0, @present)
ON CONFLICT (organization_id, provider, bot_id) DO UPDATE
SET holder = excluded.holder, lease_expires_at = excluded.lease_expires_at,
    next_update_id = CASE WHEN l.last_update_at < @forget_before THEN 0 ELSE l.next_update_id END
WHERE l.holder = excluded.holder OR l.lease_expires_at <= @present
RETURNING next_update_id;

-- Marks an update as done. No row means that it is done already, or that
-- another process has taken over.
-- name: AcceptChatUpdate :execrows
UPDATE chat_update_lease
SET next_update_id = $5, last_update_at = $6, lease_expires_at = $7
WHERE organization_id = $1 AND provider = $2 AND bot_id = $3 AND holder = $4 AND next_update_id < $5;

-- name: ReleaseChatUpdates :exec
UPDATE chat_update_lease SET lease_expires_at = $5
WHERE organization_id = $1 AND provider = $2 AND bot_id = $3 AND holder = $4;
