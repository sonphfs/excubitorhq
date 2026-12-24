/* SPDX-License-Identifier: Apache-2.0 */

-- name: EnsureOrganization :exec
INSERT INTO organization (id, name, created_at, updated_at)
VALUES (@organization_id, @name, @created_at, @created_at)
ON CONFLICT (id) DO NOTHING;

-- name: EnsureIntegration :exec
INSERT INTO integration (organization_id, id, name, source_type, created_at, updated_at)
VALUES (@organization_id, @id, @name, @source_type, @created_at, @created_at)
ON CONFLICT (organization_id, id) DO NOTHING;
