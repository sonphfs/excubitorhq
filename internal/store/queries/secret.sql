/* SPDX-License-Identifier: Apache-2.0 */

-- name: AddSecret :exec
INSERT INTO secret (organization_id, name, key_id, data_key, ciphertext, created_at, updated_at)
VALUES (@organization_id, @name, @key_id, @data_key, @ciphertext, @created_at, @created_at)
ON CONFLICT (organization_id, name) DO NOTHING;

-- name: SetSecret :exec
INSERT INTO secret (organization_id, name, key_id, data_key, ciphertext, created_at, updated_at)
VALUES (@organization_id, @name, @key_id, @data_key, @ciphertext, @created_at, @created_at)
ON CONFLICT (organization_id, name) DO UPDATE
SET key_id = excluded.key_id, data_key = excluded.data_key, ciphertext = excluded.ciphertext, updated_at = excluded.updated_at;

-- name: GetSecret :one
SELECT key_id, data_key, ciphertext FROM secret WHERE organization_id = @organization_id AND name = @name;

-- name: ListSecretKeys :many
SELECT DISTINCT key_id FROM secret WHERE organization_id = @organization_id ORDER BY key_id;

-- name: LockSecretsOfOtherKeys :many
SELECT name, key_id, data_key FROM secret
WHERE organization_id = @organization_id AND key_id <> @key_id
ORDER BY name
FOR UPDATE;

-- name: SetSecretKey :exec
UPDATE secret SET key_id = $3, data_key = $4 WHERE organization_id = $1 AND name = $2;
