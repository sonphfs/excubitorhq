/* SPDX-License-Identifier: Apache-2.0 */

-- name: InsertTeam :one
INSERT INTO team (organization_id, id, name, created_at, updated_at)
VALUES (@organization_id, @id, @name, @created_at, @created_at)
RETURNING *;

-- name: GetTeam :one
SELECT * FROM team WHERE organization_id = @organization_id AND id = @id;

-- The name is unique, so a page that starts after a name skips and repeats
-- nothing. The first page starts after the empty name.
-- name: ListTeams :many
SELECT * FROM team
WHERE organization_id = @organization_id AND name > @after_name
ORDER BY name
LIMIT @max_rows;

-- name: UpdateTeamName :one
UPDATE team SET name = $3, updated_at = $4
WHERE organization_id = $1 AND id = $2
RETURNING *;

-- name: DeleteTeam :execrows
DELETE FROM team WHERE organization_id = @organization_id AND id = @id;
