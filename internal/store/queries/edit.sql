/* SPDX-License-Identifier: Apache-2.0 */

-- Has the messages of an alert group changed, also those that are being sent
-- now. A message to an account that was unlinked stays as it is.
-- name: MarkMessagesForEdit :exec
UPDATE notification AS n
SET edit_due_at = $3
WHERE n.organization_id = $1 AND NOT n.closed AND n.status IN ('sending', 'sent')
  AND n.id IN (
      SELECT a.id FROM notification AS a
      WHERE a.organization_id = $1 AND a.alert_group_id = $2 AND NOT a.closed
      UNION ALL
      SELECT b.id FROM notification AS b
      JOIN escalation_run AS r ON r.organization_id = b.organization_id AND r.id = b.escalation_run_id
      WHERE r.organization_id = $1 AND r.alert_group_id = $2 AND NOT b.closed
  )
  AND (n.user_id IS NULL OR EXISTS (
      SELECT FROM chat_identity AS c
      WHERE c.organization_id = n.organization_id AND c.user_id = n.user_id AND c.provider = n.channel
        AND c.external_user_id = n.recipient AND c.unlinked_at IS NULL));

-- Takes one message that has to be changed, in the chat whose slot the caller
-- has taken in this transaction. The time moves to $3, which is the lease:
-- after it the edit is due again.
-- name: ClaimEdit :one
WITH due AS (
    SELECT p.id
    FROM notification AS p
    WHERE p.organization_id = $1 AND p.channel = $4 AND p.recipient = $5 AND p.status = 'sent' AND p.edit_due_at <= $2
    ORDER BY p.edit_due_at, p.id
    LIMIT 1
)
UPDATE notification AS n
SET edit_due_at = $3
FROM due
WHERE n.organization_id = $1 AND n.id = due.id AND n.edit_due_at <= $2
RETURNING n.id, n.channel, n.recipient, n.message, coalesce(n.provider_message_id, '')::text AS provider_message_id, n.edit_due_at,
    coalesce((SELECT u.time_zone FROM users AS u WHERE u.organization_id = n.organization_id AND u.id = n.user_id), '')::text AS time_zone,
    coalesce(n.alert_group_id::text, (
        SELECT r.alert_group_id::text FROM escalation_run AS r
        WHERE r.organization_id = n.organization_id AND r.id = n.escalation_run_id
    ), '')::text AS group_id;

-- Does nothing if the group has changed again since the claim.
-- name: FinishEdit :exec
UPDATE notification
SET edit_due_at = NULL, closed = $4
WHERE organization_id = $1 AND id = $2 AND edit_due_at = $3;
