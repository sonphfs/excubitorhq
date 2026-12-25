/* SPDX-License-Identifier: Apache-2.0 */

-- name: InsertService :one
INSERT INTO service (organization_id, id, team_id, name, tier, runbook_url, created_at, updated_at)
VALUES (@organization_id, @id, @team_id, @name, @tier, @runbook_url, @created_at, @created_at)
RETURNING *;

-- name: GetService :one
SELECT * FROM service WHERE organization_id = @organization_id AND id = @id;

-- name: ListServices :many
SELECT * FROM service
WHERE organization_id = @organization_id AND name > @after_name
ORDER BY name
LIMIT @max_rows;

-- name: LockService :one
SELECT * FROM service WHERE organization_id = @organization_id AND id = @id FOR UPDATE;

-- name: UpdateService :one
UPDATE service SET team_id = $3, name = $4, tier = $5, runbook_url = $6, updated_at = $7
WHERE organization_id = $1 AND id = $2
RETURNING *;

-- name: DeleteService :execrows
DELETE FROM service WHERE organization_id = @organization_id AND id = @id;
