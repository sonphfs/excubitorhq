/* SPDX-License-Identifier: Apache-2.0 */

-- Wakes the notifiers when the transaction commits. Many notifications of one
-- transaction wake them once.
-- name: InsertNotification :exec
WITH added AS (
    INSERT INTO notification
        (organization_id, id, alert_event_id, alert_event_received_at, alert_group_id, chat_channel_id, channel, recipient, message, next_attempt_at, created_at)
    VALUES
        (@organization_id, @id, @alert_event_id, @alert_event_received_at, sqlc.narg(alert_group_id), sqlc.narg(chat_channel_id), @channel, @recipient, @message, @created_at, @created_at)
    ON CONFLICT ON CONSTRAINT notification_once_key DO NOTHING
    RETURNING id
)
SELECT pg_notify('excubitor_outbox', '')::text AS hint FROM added;

-- Takes the first message that is due for each chat whose slot the caller has
-- taken in this transaction. $2 is the present time. This must be a query of
-- its own: it has to see what the process did that had the slot before.
-- name: ClaimNotifications :many
WITH slot AS (
    SELECT unnest($5::text[]) AS channel, unnest($6::text[]) AS recipient
), due AS (
    SELECT DISTINCT ON (p.channel, p.recipient) p.id
    FROM slot
    JOIN notification AS p ON p.channel = slot.channel AND p.recipient = slot.recipient
    WHERE p.organization_id = $1
      AND (p.status = 'pending' AND p.next_attempt_at <= $2 OR p.status = 'sending' AND p.lease_expires_at <= $2)
    ORDER BY p.channel, p.recipient, p.next_attempt_at, p.id
)
UPDATE notification AS n
SET status = 'sending', attempt_count = n.attempt_count + 1,
    lease_owner = $3, lease_expires_at = $4
FROM due
WHERE n.organization_id = $1 AND n.id = due.id
  AND (n.status = 'pending' AND n.next_attempt_at <= $2 OR n.status = 'sending' AND n.lease_expires_at <= $2)
RETURNING n.id, n.channel, n.recipient, n.message, n.attempt_count,
    (n.escalation_run_id IS NOT NULL AND n.alert_group_id IS NOT NULL)::boolean AS is_page,
    coalesce(n.alert_group_id::text, (
        SELECT r.alert_group_id::text FROM escalation_run AS r
        WHERE r.organization_id = n.organization_id AND r.id = n.escalation_run_id
    ), '')::text AS group_id;

-- The caller must hold the lease. This is true for the next two as well.
-- name: MarkNotificationSent :one
UPDATE notification
SET status = 'sent', sent_at = $4, provider_message_id = $5, closed = $6, last_error = NULL, lease_owner = NULL, lease_expires_at = NULL
WHERE organization_id = $1 AND id = $2 AND lease_owner = $3 AND status = 'sending'
RETURNING alert_group_id;

-- name: MarkNotificationPending :execrows
UPDATE notification
SET status = 'pending', next_attempt_at = $4, last_error = $5, lease_owner = NULL, lease_expires_at = NULL
WHERE organization_id = $1 AND id = $2 AND lease_owner = $3 AND status = 'sending';

-- name: MarkNotificationFailed :execrows
UPDATE notification
SET status = 'failed', failed_at = $4, last_error = $5, lease_owner = NULL, lease_expires_at = NULL
WHERE organization_id = $1 AND id = $2 AND lease_owner = $3 AND status = 'sending';

-- Drops a page if its group does not fire any more, if a new run pages for
-- it, or if the person has unlinked the account that it goes to. The end of a run by itself is no reason: the last step still
-- counts. The caller must hold the lease.
-- name: CancelUnwantedPage :execrows
UPDATE notification AS n
SET status = 'cancelled', lease_owner = NULL, lease_expires_at = NULL
WHERE n.organization_id = $1 AND n.id = $2 AND n.lease_owner = $3 AND n.status = 'sending'
  AND (NOT EXISTS (
      SELECT FROM escalation_run AS r
      JOIN alert_group AS g ON g.organization_id = r.organization_id AND g.id = r.alert_group_id
      WHERE r.organization_id = n.organization_id AND r.id = n.escalation_run_id
        AND g.status = 'firing' AND NOT g.suppressed AND (r.ended_at IS NULL OR r.end_reason = 'exhausted'))
    OR n.user_id IS NOT NULL AND NOT EXISTS (
      SELECT FROM chat_identity AS c
      WHERE c.organization_id = n.organization_id AND c.user_id = n.user_id AND c.provider = n.channel
        AND c.external_user_id = n.recipient AND c.unlinked_at IS NULL));
