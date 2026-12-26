/* SPDX-License-Identifier: Apache-2.0 */

-- name: InsertAuditRecord :exec
INSERT INTO audit_log (organization_id, id, occurred_at, actor, user_id, api_token_id, address, action, resource, outcome, detail)
VALUES (@organization_id, @id, @occurred_at, @actor, @user_id, @api_token_id, @address, @action, @resource, @outcome, @detail);
