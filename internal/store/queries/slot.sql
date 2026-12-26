/* SPDX-License-Identifier: Apache-2.0 */

-- Says whether TakeSlots can find something. Each channel asks every second,
-- and mostly in vain, so this takes no transaction.
-- name: IsChannelDue :one
SELECT EXISTS (
    SELECT FROM notification AS p
    WHERE p.organization_id = $1 AND p.channel = $3
      AND (p.status = 'pending' AND p.next_attempt_at <= $2 OR p.status = 'sending' AND p.lease_expires_at <= $2));

-- Takes the slots of chats of a channel with a message that is due at $2, and
-- holds them until $4. A lease that ran out counts as due (ADR-0006). Of two processes
-- that want the same slot, the second waits for the first and then finds it
-- taken. Chats with a page of an escalation go first (EXC-358).
-- name: TakeSlots :many
WITH waiting AS (
    SELECT p.channel, p.recipient, min(p.next_attempt_at) AS since,
        bool_or(p.escalation_run_id IS NOT NULL AND p.alert_group_id IS NOT NULL) AS has_page
    FROM notification AS p
    LEFT JOIN send_slot AS q ON q.organization_id = p.organization_id AND q.channel = p.channel AND q.recipient = p.recipient
    WHERE p.organization_id = $1 AND p.channel = $5
      AND (p.status = 'pending' AND p.next_attempt_at <= $2 OR p.status = 'sending' AND p.lease_expires_at <= $2)
      AND (q.free_at IS NULL OR q.free_at <= $2)
    GROUP BY p.channel, p.recipient
    ORDER BY has_page DESC, since, p.channel, p.recipient
    LIMIT $3
)
INSERT INTO send_slot AS o (organization_id, channel, recipient, free_at, paced_until)
SELECT $1, w.channel, w.recipient, $4, $2 FROM waiting AS w ORDER BY w.channel, w.recipient
ON CONFLICT (organization_id, channel, recipient) DO UPDATE SET free_at = EXCLUDED.free_at WHERE o.free_at <= $2
RETURNING o.channel, o.recipient;

-- The same for one message that has to be changed. A message that waits to be
-- sent to that chat goes first.
-- name: TakeSlotForEdit :one
WITH waiting AS (
    SELECT p.channel, p.recipient
    FROM notification AS p
    LEFT JOIN send_slot AS q ON q.organization_id = p.organization_id AND q.channel = p.channel AND q.recipient = p.recipient
    WHERE p.organization_id = $1 AND p.status = 'sent' AND p.edit_due_at <= $2
      AND (q.free_at IS NULL OR q.free_at <= $2)
      AND NOT EXISTS (
          SELECT FROM notification AS w
          WHERE w.organization_id = p.organization_id AND w.channel = p.channel AND w.recipient = p.recipient
            AND w.status = 'pending' AND w.next_attempt_at <= $2)
    ORDER BY p.edit_due_at, p.id
    LIMIT 1
)
INSERT INTO send_slot AS o (organization_id, channel, recipient, free_at, paced_until)
SELECT $1, w.channel, w.recipient, $3, $2 FROM waiting AS w
ON CONFLICT (organization_id, channel, recipient) DO UPDATE SET free_at = EXCLUDED.free_at WHERE o.free_at <= $2
RETURNING o.channel, o.recipient;

-- Undoes the taking of a slot, in the same transaction: somebody else has
-- just sent the message that was waiting.
-- name: FreeSlot :exec
UPDATE send_slot SET free_at = $4 WHERE organization_id = $1 AND channel = $2 AND recipient = $3;

-- Gives a slot back that this process still holds: $4 is the time until
-- which it was taken, and $5 the present. A message costs $6 seconds, and
-- paced_until may be $7 seconds ahead before the next one has to wait. $8 is
-- the end of a pause.
-- name: ReleaseSlot :exec
UPDATE send_slot
SET paced_until = greatest(paced_until, $5::timestamptz) + $6::float8 * interval '1 second',
    free_at = greatest($8::timestamptz, greatest(paced_until, $5::timestamptz) + ($6::float8 - $7::float8) * interval '1 second')
WHERE organization_id = $1 AND channel = $2 AND recipient = $3 AND free_at = $4;
