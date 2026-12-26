/* SPDX-License-Identifier: Apache-2.0 */

-- name: EnsureOrganization :exec
INSERT INTO organization (id, name, created_at, updated_at)
VALUES (@organization_id, @name, @created_at, @created_at)
ON CONFLICT (id) DO NOTHING;

-- name: EnsureIntegration :exec
INSERT INTO integration (organization_id, id, name, source_type, created_at, updated_at)
VALUES (@organization_id, @id, @name, @source_type, @created_at, @created_at)
ON CONFLICT (organization_id, id) DO UPDATE
SET source_type = excluded.source_type, updated_at = excluded.updated_at
WHERE integration.source_type <> excluded.source_type;

-- Held until the end of the transaction, so that two configurations of an
-- organization are applied one after the other.
-- name: LockConfiguration :exec
SELECT pg_advisory_xact_lock(hashtextextended(concat_ws('/', 'configuration', @organization_id::text), 0));
