/* SPDX-License-Identifier: Apache-2.0 */

-- Wakes the notifiers when the transaction commits. Many notifications of one
-- transaction wake them once.
-- name: InsertNotification :execrows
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
-- taken in this transaction. A page of an escalation goes before all others:
-- notices, copies, and messages about alerts without a policy. $2 is the
-- present time. This must be a query of
-- its own: it has to see what the process did that had the slot before.
-- The CASE keeps PostgreSQL from reading all the messages that are due once
-- for each of them. At the start of a storm its statistics are old, and it
-- would believe that there are none.
-- name: ClaimNotifications :many
WITH slot AS (
    SELECT unnest($5::text[]) AS channel, unnest($6::text[]) AS recipient
), first AS (
    SELECT (
        SELECT p.id
        FROM notification AS p
        WHERE p.organization_id = $1 AND p.channel = slot.channel AND p.recipient = slot.recipient
          AND (p.status = 'pending' AND p.next_attempt_at <= $2 OR p.status = 'sending' AND p.lease_expires_at <= $2)
        ORDER BY (p.escalation_run_id IS NOT NULL AND p.alert_group_id IS NOT NULL) DESC, p.next_attempt_at, p.id
        LIMIT 1
    ) AS id
    FROM slot
), due AS (
    SELECT o.id, o.status FROM first JOIN notification AS o ON o.organization_id = $1 AND o.id = first.id
)
UPDATE notification AS n
SET status = 'sending', attempt_count = n.attempt_count + 1,
    lease_owner = $3, lease_expires_at = $4
FROM due
WHERE n.organization_id = $1 AND n.id = due.id
  AND CASE n.status WHEN 'pending' THEN n.next_attempt_at <= $2 WHEN 'sending' THEN n.lease_expires_at <= $2 ELSE false END
RETURNING n.id, n.channel, n.recipient, n.message, n.attempt_count, n.alert_event_received_at, (due.status = 'sending')::boolean AS taken_over,
    (n.escalation_run_id IS NOT NULL AND n.alert_group_id IS NOT NULL)::boolean AS is_page,
    coalesce(n.alert_group_id::text, (
        SELECT r.alert_group_id::text FROM escalation_run AS r
        WHERE r.organization_id = n.organization_id AND r.id = n.escalation_run_id
    ), '')::text AS group_id;

-- The caller must hold the lease. This is true for the next two as well. One
-- page can be several messages: one for each account of the person.
-- name: MarkNotificationSent :one
UPDATE notification AS n
SET status = 'sent', sent_at = $4, provider_message_id = $5, closed = $6, last_error = NULL, lease_owner = NULL, lease_expires_at = NULL
WHERE n.organization_id = $1 AND n.id = $2 AND n.lease_owner = $3 AND n.status = 'sending'
RETURNING n.alert_group_id, (NOT EXISTS (
    SELECT FROM notification AS o
    WHERE o.organization_id = n.organization_id AND o.alert_group_id = n.alert_group_id AND o.escalation_run_id = n.escalation_run_id
      AND o.loop_number = n.loop_number AND o.step_position = n.step_position
      AND o.user_id IS NOT DISTINCT FROM n.user_id AND o.id <> n.id AND o.status = 'sent' AND o.channel <> 'email'))::boolean AS first_accepted;

-- name: MarkNotificationPending :execrows
UPDATE notification
SET status = 'pending', next_attempt_at = $4, last_error = $5, attempt_count = $6, lease_owner = NULL, lease_expires_at = NULL
WHERE organization_id = $1 AND id = $2 AND lease_owner = $3 AND status = 'sending';

-- name: MarkNotificationFailed :execrows
UPDATE notification
SET status = 'failed', failed_at = $4, last_error = $5, lease_owner = NULL, lease_expires_at = NULL
WHERE organization_id = $1 AND id = $2 AND lease_owner = $3 AND status = 'sending';

-- Gives up on a page if the same page has reached the person in another way.
-- A copy by email is no such way, and does not end like this itself. $5 is how
-- many attempts are enough; the present one counts already.
-- name: MarkNotificationCovered :execrows
UPDATE notification AS n
SET status = 'failed', failed_at = $4, last_error = coalesce(n.last_error, 'no result'), lease_owner = NULL, lease_expires_at = NULL
WHERE n.organization_id = $1 AND n.id = $2 AND n.lease_owner = $3 AND n.status = 'sending'
  AND n.user_id IS NOT NULL AND n.alert_group_id IS NOT NULL AND n.channel <> 'email'
  AND (n.attempt_count > $5 OR EXISTS (
      SELECT FROM notification_attempt AS a
      WHERE a.organization_id = n.organization_id AND a.notification_id = n.id AND a.outcome = 'timeout'))
  AND EXISTS (
      SELECT FROM notification AS o
      WHERE o.organization_id = n.organization_id AND o.alert_group_id = n.alert_group_id AND o.escalation_run_id = n.escalation_run_id
        AND o.loop_number = n.loop_number AND o.step_position = n.step_position AND o.user_id = n.user_id
        AND o.id <> n.id AND o.status = 'sent' AND o.channel <> 'email');

-- Drops a page if its group does not fire any more, if a new run pages for
-- it, or if the person has unlinked the account or removed the address that
-- it goes to. The end of a run by itself is no reason: the last step still
-- counts. The caller must hold the lease.
-- name: CancelUnwantedPage :one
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
        AND c.external_user_id = n.recipient AND c.unlinked_at IS NULL)
      AND NOT EXISTS (
      SELECT FROM contact_method AS m
      WHERE m.organization_id = n.organization_id AND m.user_id = n.user_id AND m.type = n.channel
        AND m.address = n.recipient AND m.verified_at IS NOT NULL))
RETURNING (SELECT CASE
        WHEN h.status <> 'firing' THEN 'not_firing'
        WHEN h.suppressed THEN 'suppressed'
        WHEN e.ended_at IS NOT NULL AND e.end_reason <> 'exhausted' THEN 'superseded'
        ELSE 'unlinked' END
    FROM escalation_run AS e
    JOIN alert_group AS h ON h.organization_id = e.organization_id AND h.id = e.alert_group_id
    WHERE e.organization_id = n.organization_id AND e.id = n.escalation_run_id)::text AS reason;

-- What waits for a notifier, and what is being sent. $2 is the present time.
-- Two queries in one, because each status has an index of its own.
-- name: OutboxBacklog :one
SELECT p.count AS pending, p.oldest, l.count AS sending
FROM (
    SELECT count(*) AS count, coalesce(min(n.created_at), $2)::timestamptz AS oldest
    FROM notification AS n WHERE n.organization_id = $1 AND n.status = 'pending'
) AS p, (
    SELECT count(*) AS count FROM notification AS m WHERE m.organization_id = $1 AND m.status = 'sending'
) AS l;
