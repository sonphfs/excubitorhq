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

-- name: LockTeam :one
SELECT * FROM team WHERE organization_id = @organization_id AND id = @id FOR UPDATE;

-- name: UpdateTeam :one
UPDATE team SET name = $3, shared_chat_channel_id = $4, working_hours = $5, updated_at = $6
WHERE organization_id = $1 AND id = $2
RETURNING *;

-- name: DeleteTeam :execrows
DELETE FROM team WHERE organization_id = @organization_id AND id = @id;

-- name: PutTeamMember :one
INSERT INTO team_member (organization_id, team_id, user_id, role, created_at)
VALUES (@organization_id, @team_id, @user_id, @role, @created_at)
ON CONFLICT (organization_id, team_id, user_id) DO UPDATE SET role = excluded.role
RETURNING *;

-- name: ListTeamMembers :many
SELECT * FROM team_member
WHERE organization_id = @organization_id AND team_id = @team_id AND user_id::text > @after_user_id::text
ORDER BY user_id::text
LIMIT @max_rows;

-- name: DeleteTeamMember :execrows
DELETE FROM team_member WHERE organization_id = @organization_id AND team_id = @team_id AND user_id = @user_id;
