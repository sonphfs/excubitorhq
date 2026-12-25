/* SPDX-License-Identifier: Apache-2.0 */

-- name: GetPassword :one
SELECT id, password_hash FROM users WHERE organization_id = @organization_id AND email = @email;

-- name: SetPassword :execrows
UPDATE users SET password_hash = $3, updated_at = $4 WHERE organization_id = $1 AND id = $2;

-- Creates nothing if the password has changed since it was checked.
-- name: InsertSession :execrows
INSERT INTO user_session (organization_id, id, user_id, session_hash, created_at, expires_at)
SELECT $1, $3, u.id, $4, $5, $6
FROM users AS u
WHERE u.organization_id = $1 AND u.id = $2 AND u.password_hash = $7::text
FOR SHARE;

-- name: DeleteExpiredSessions :exec
DELETE FROM user_session WHERE organization_id = @organization_id AND expires_at <= @present;

-- name: DeleteSessionsOfUser :exec
DELETE FROM user_session WHERE organization_id = @organization_id AND user_id = @user_id;

-- Runs before the organization is known: the session tells it.
-- name: GetUserOfSession :one
SELECT u.organization_id, u.id, u.role
FROM user_session AS s
JOIN users AS u ON u.organization_id = s.organization_id AND u.id = s.user_id
WHERE s.session_hash = @session_hash AND s.expires_at > @present::timestamptz;

-- name: DeleteSession :exec
DELETE FROM user_session WHERE organization_id = @organization_id AND session_hash = @session_hash;
