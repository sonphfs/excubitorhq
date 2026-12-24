/* SPDX-License-Identifier: Apache-2.0 */

-- Held until the end of the transaction. False means that another request
-- with the key is running.
-- name: TryLockIdempotencyKey :one
SELECT pg_try_advisory_xact_lock(hashtextextended(
    concat_ws('/', 'idempotency_key', @organization_id::text, @user_id::text, @key::text), 0));

-- name: GetIdempotencyKey :one
SELECT request_hash, response_body FROM idempotency_key
WHERE organization_id = @organization_id AND user_id = @user_id AND key = @key AND expires_at > @present;

-- Takes the place of an expired row.
-- name: SaveIdempotencyKey :exec
INSERT INTO idempotency_key (organization_id, user_id, key, request_hash, response_body, created_at, expires_at)
VALUES (@organization_id, @user_id, @key, @request_hash, @response_body, @created_at, @expires_at)
ON CONFLICT (organization_id, user_id, key) DO UPDATE
SET request_hash = excluded.request_hash, response_body = excluded.response_body,
    created_at = excluded.created_at, expires_at = excluded.expires_at;

-- name: DeleteExpiredIdempotencyKeys :exec
DELETE FROM idempotency_key AS k
USING (
    SELECT e.organization_id, e.user_id, e.key FROM idempotency_key AS e
    WHERE e.organization_id = @organization_id AND e.expires_at <= @present
    ORDER BY e.expires_at
    LIMIT @max_rows
    FOR UPDATE SKIP LOCKED
) AS old
WHERE k.organization_id = old.organization_id AND k.user_id = old.user_id AND k.key = old.key
  AND k.organization_id = @organization_id;
