/* SPDX-License-Identifier: Apache-2.0 */

-- name: InsertUser :one
INSERT INTO users (organization_id, id, email, name, role, time_zone, created_at, updated_at)
VALUES (@organization_id, @id, @email, @name, @role, @time_zone, @created_at, @created_at)
RETURNING *;

-- name: GetUser :one
SELECT * FROM users WHERE organization_id = @organization_id AND id = @id;

-- name: ListUsers :many
SELECT * FROM users
WHERE organization_id = @organization_id AND email > @after_email
ORDER BY email
LIMIT @max_rows;

-- name: LockUser :one
SELECT * FROM users WHERE organization_id = @organization_id AND id = @id FOR UPDATE;

-- name: UpdateUser :one
UPDATE users SET email = $3, name = $4, role = $5, time_zone = $6, updated_at = $7
WHERE organization_id = $1 AND id = $2
RETURNING *;

-- name: DeleteUser :execrows
DELETE FROM users WHERE organization_id = @organization_id AND id = @id;

-- name: InsertEmailMethod :one
INSERT INTO contact_method (organization_id, id, user_id, type, address, verified_at, created_at)
VALUES (@organization_id, @id, @user_id, 'email', @address, sqlc.narg(verified_at), @created_at)
RETURNING *;

-- name: ListContactMethods :many
SELECT * FROM contact_method
WHERE organization_id = @organization_id AND user_id = @user_id AND id::text > @after_id::text
ORDER BY id::text
LIMIT @max_rows;

-- name: DeleteContactMethod :one
DELETE FROM contact_method WHERE organization_id = @organization_id AND user_id = @user_id AND id = @id
RETURNING chat_identity_id;
