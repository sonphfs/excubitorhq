/* SPDX-License-Identifier: Apache-2.0 */

-- name: InsertPolicy :one
INSERT INTO escalation_policy (organization_id, id, team_id, name, repeat_count, ack_timeout_seconds, created_at, updated_at)
VALUES (@organization_id, @id, @team_id, @name, @repeat_count, @ack_timeout_seconds, @created_at, @created_at)
RETURNING *;

-- name: GetPolicy :one
SELECT * FROM escalation_policy WHERE organization_id = @organization_id AND id = @id;

-- name: ListPolicies :many
SELECT * FROM escalation_policy
WHERE organization_id = @organization_id AND name > @after_name
ORDER BY name
LIMIT @max_rows;

-- name: LockPolicy :one
SELECT * FROM escalation_policy WHERE organization_id = @organization_id AND id = @id FOR UPDATE;

-- name: UpdatePolicy :one
UPDATE escalation_policy SET team_id = $3, name = $4, repeat_count = $5, ack_timeout_seconds = $6, updated_at = $7
WHERE organization_id = $1 AND id = $2
RETURNING *;

-- name: DeletePolicy :execrows
DELETE FROM escalation_policy WHERE organization_id = @organization_id AND id = @id;

-- name: DeleteSteps :exec
DELETE FROM escalation_step WHERE organization_id = @organization_id AND escalation_policy_id = @escalation_policy_id;

-- name: InsertStep :exec
INSERT INTO escalation_step
    (organization_id, escalation_policy_id, position, wait_seconds, target_kind,
     target_schedule_id, target_user_id, target_team_id, target_chat_channel_id)
VALUES
    (@organization_id, @escalation_policy_id, @position, @wait_seconds, @target_kind,
     sqlc.narg(target_schedule_id), sqlc.narg(target_user_id), sqlc.narg(target_team_id), sqlc.narg(target_chat_channel_id));

-- name: ListSteps :many
SELECT t.escalation_policy_id, t.wait_seconds, t.target_kind,
    coalesce(t.target_schedule_id, t.target_user_id, t.target_team_id, t.target_chat_channel_id)::uuid AS target_id,
    coalesce(s.name, u.name, m.name, c.title, '')::text AS target_name
FROM escalation_step AS t
LEFT JOIN schedule AS s ON s.organization_id = t.organization_id AND s.id = t.target_schedule_id
LEFT JOIN users AS u ON u.organization_id = t.organization_id AND u.id = t.target_user_id
LEFT JOIN team AS m ON m.organization_id = t.organization_id AND m.id = t.target_team_id
LEFT JOIN chat_channel AS c ON c.organization_id = t.organization_id AND c.id = t.target_chat_channel_id
WHERE t.organization_id = @organization_id AND t.escalation_policy_id = ANY (@escalation_policy_ids::uuid[])
ORDER BY t.escalation_policy_id, t.position;

-- What a message about a group says.
-- name: GetGroupToTell :one
SELECT g.id, g.integration_id, g.status, g.suppressed, g.title, g.severity, g.labels, g.event_count, g.first_event_at,
    coalesce(s.name, '')::text AS service_name, coalesce(t.name, '')::text AS team_name
FROM alert_group AS g
JOIN integration AS i ON i.organization_id = g.organization_id AND i.id = g.integration_id
LEFT JOIN service AS s ON s.organization_id = g.organization_id AND s.id = i.service_id
LEFT JOIN escalation_policy AS p ON p.organization_id = g.organization_id AND p.id = coalesce(g.escalation_policy_id, i.escalation_policy_id)
LEFT JOIN team AS t ON t.organization_id = g.organization_id AND t.id = coalesce(s.team_id, p.team_id)
WHERE g.organization_id = @organization_id AND g.id = @id;

-- The shared channel of the team that owns the service of an integration,
-- or of the team of the policy if it has no service.
-- name: GetSharedChannel :one
SELECT c.id, c.provider, c.external_chat_id
FROM integration AS i
LEFT JOIN service AS s ON s.organization_id = @organization_id AND s.id = i.service_id
LEFT JOIN escalation_policy AS p ON p.organization_id = i.organization_id AND p.id = sqlc.narg(escalation_policy_id)::uuid
JOIN team AS t ON t.organization_id = i.organization_id AND t.id = coalesce(s.team_id, p.team_id)
JOIN chat_channel AS c ON c.organization_id = t.organization_id AND c.id = t.shared_chat_channel_id
WHERE i.organization_id = @organization_id AND i.id = @integration_id;

-- name: InsertRun :exec
INSERT INTO escalation_run (organization_id, id, alert_group_id, escalation_policy_id, started_at)
VALUES (@organization_id, @id, @alert_group_id, @escalation_policy_id, @started_at);

-- name: GetActiveRun :one
SELECT * FROM escalation_run WHERE organization_id = @organization_id AND id = @id AND ended_at IS NULL;

-- name: EndRunOfGroup :exec
UPDATE escalation_run SET ended_at = $3, end_reason = $4
WHERE organization_id = $1 AND alert_group_id = $2 AND ended_at IS NULL;

-- Whether a loop has paged somebody. A page that failed for good does not
-- count, and neither does a copy by email.
-- name: HasPagedInLoop :one
SELECT EXISTS (
    SELECT FROM notification
    WHERE organization_id = @organization_id AND escalation_run_id = @escalation_run_id AND loop_number = @loop_number
      AND alert_group_id IS NOT NULL AND status <> 'failed' AND channel <> 'email'
);

-- The names and time zones of people, and where to page them. A page goes
-- through every verified chat account that is still linked; the account is
-- empty for a person without one.
-- name: ListPagingMethods :many
SELECT u.id, u.name, u.time_zone, coalesce(m.type, '')::text AS channel, coalesce(c.external_user_id, '')::text AS account
FROM users AS u
LEFT JOIN (
    contact_method AS m
    JOIN chat_identity AS c ON c.organization_id = m.organization_id AND c.id = m.chat_identity_id AND c.unlinked_at IS NULL
) ON m.organization_id = u.organization_id AND m.user_id = u.id AND m.type IN ('telegram', 'slack') AND m.verified_at IS NOT NULL
WHERE u.organization_id = @organization_id AND u.id = ANY (@user_ids::uuid[])
ORDER BY u.name, u.id, m.created_at, m.id;

-- Where copies of the pages of some people go.
-- name: ListVerifiedEmails :many
SELECT user_id, coalesce(address, '')::text AS address FROM contact_method
WHERE organization_id = @organization_id AND user_id = ANY (@user_ids::uuid[]) AND type = 'email' AND verified_at IS NOT NULL
ORDER BY user_id, created_at, id;

-- name: ListMemberIDs :many
SELECT user_id FROM team_member WHERE organization_id = @organization_id AND team_id = @team_id ORDER BY user_id;

-- name: InsertPage :execrows
WITH added AS (
    INSERT INTO notification
        (organization_id, id, alert_group_id, escalation_run_id, loop_number, step_position, user_id, chat_channel_id, rule_position,
         alert_event_received_at, channel, recipient, message, next_attempt_at, created_at)
    VALUES
        (@organization_id, @id, sqlc.narg(alert_group_id), @escalation_run_id, @loop_number, @step_position,
         sqlc.narg(user_id), sqlc.narg(chat_channel_id), @rule_position,
         sqlc.narg(alert_event_received_at), @channel, @recipient, @message, @created_at, @created_at)
    ON CONFLICT DO NOTHING
    RETURNING id
)
SELECT pg_notify('excubitor_outbox', '')::text AS hint FROM added;

-- Drops the pages of a run that still wait to be sent, if a later step pages
-- the same recipients now. A lease that has expired means that the sender is
-- gone.
-- name: CancelWaitingPages :exec
UPDATE notification
SET status = 'cancelled', lease_owner = NULL, lease_expires_at = NULL
WHERE organization_id = @organization_id AND alert_group_id = @alert_group_id AND escalation_run_id = @escalation_run_id
  AND (user_id = ANY (@user_ids::uuid[]) OR chat_channel_id = ANY (@chat_channel_ids::uuid[]))
  AND (loop_number, step_position) <> (@loop_number, @step_position)
  AND (status = 'pending' OR status = 'sending' AND lease_expires_at <= @now);

-- Counts the pages of earlier steps for a step, if they are being sent or
-- were sent after it fell due. Their recipients have heard already, and get
-- no other page.
-- name: TakeOverPages :exec
WITH latest AS (
    SELECT DISTINCT ON (p.user_id, p.chat_channel_id, p.channel, p.rule_position) p.id
    FROM notification AS p
    WHERE p.organization_id = @organization_id AND p.alert_group_id = @alert_group_id AND p.escalation_run_id = @escalation_run_id
      AND (p.user_id = ANY (@user_ids::uuid[]) OR p.chat_channel_id = ANY (@chat_channel_ids::uuid[]))
      AND (p.status IN ('pending', 'sending') OR p.status = 'sent' AND p.sent_at > @due_at)
    ORDER BY p.user_id, p.chat_channel_id, p.channel, p.rule_position,
        ((p.loop_number, p.step_position) = (@loop_number, @step_position)) DESC, p.created_at DESC
)
UPDATE notification AS n
SET loop_number = @loop_number, step_position = @step_position
FROM latest
WHERE n.organization_id = @organization_id AND n.id = latest.id;

-- Takes a group that is firing. No row means that it is not.
-- name: AcknowledgeGroup :one
UPDATE alert_group
SET status = 'acknowledged', acknowledged_by_user_id = $3, acknowledged_at = $4, held_until = NULL, unclaimed_at = NULL, updated_at = $4
WHERE organization_id = $1 AND id = $2 AND status = 'firing'
RETURNING id;

-- Who a step has tried to page, if every one of its pages failed for good
-- (E09). Here and below, a copy by email does not count as a page.
-- name: ListFailedRecipients :many
SELECT DISTINCT coalesce(u.name, c.title, 'somebody')::text AS name
FROM notification AS n
LEFT JOIN users AS u ON u.organization_id = n.organization_id AND u.id = n.user_id
LEFT JOIN chat_channel AS c ON c.organization_id = n.organization_id AND c.id = n.chat_channel_id
WHERE n.organization_id = @organization_id AND n.escalation_run_id = @escalation_run_id
  AND n.loop_number = @loop_number AND n.step_position = @step_position AND n.alert_group_id IS NOT NULL AND n.channel <> 'email'
  AND NOT EXISTS (
      SELECT FROM notification AS o
      WHERE o.organization_id = n.organization_id AND o.escalation_run_id = n.escalation_run_id
        AND o.loop_number = n.loop_number AND o.step_position = n.step_position
        AND o.alert_group_id IS NOT NULL AND o.status <> 'failed' AND o.channel <> 'email')
ORDER BY name;

-- Locks the timer that ends the wait of the step of a page. Two pages of a
-- step that fail together thus see each other.
-- name: LockWaitOfPage :exec
SELECT t.id
FROM notification AS n
JOIN alert_group_timer AS t ON t.organization_id = n.organization_id AND t.escalation_run_id = n.escalation_run_id
    AND t.loop_number = n.loop_number AND t.step_position = n.step_position + 1 AND t.executed_at IS NULL
WHERE n.organization_id = @organization_id AND n.id = @id AND n.alert_group_id IS NOT NULL
FOR NO KEY UPDATE OF t;

-- Ends the wait of a step if none of its pages can arrive any more (E09).
-- name: EndWaitOfFailedPage :exec
UPDATE alert_group_timer AS t
SET due_at = least(t.due_at, $3::timestamptz)
FROM notification AS n
WHERE n.organization_id = $1 AND n.id = $2 AND n.alert_group_id IS NOT NULL
  AND t.organization_id = n.organization_id AND t.escalation_run_id = n.escalation_run_id
  AND t.loop_number = n.loop_number AND t.step_position = n.step_position + 1 AND t.executed_at IS NULL
  AND NOT EXISTS (
      SELECT FROM notification AS o
      WHERE o.organization_id = n.organization_id AND o.escalation_run_id = n.escalation_run_id
        AND o.loop_number = n.loop_number AND o.step_position = n.step_position
        AND o.alert_group_id IS NOT NULL AND o.status <> 'failed' AND o.channel <> 'email');

-- name: SnoozeGroup :one
UPDATE alert_group
SET status = 'snoozed', snoozed_until = $3, held_until = NULL, unclaimed_at = NULL, updated_at = $4
WHERE organization_id = $1 AND id = $2 AND status = 'firing'
RETURNING id;

-- name: ResolveGroup :one
WITH open AS (
    SELECT o.id, o.status
    FROM alert_group AS o
    WHERE o.organization_id = $1 AND o.id = $2 AND o.status <> 'resolved'
    FOR NO KEY UPDATE
)
UPDATE alert_group AS g
SET status = 'resolved', resolved_at = $3, snoozed_until = NULL, held_until = NULL, unclaimed_at = NULL, updated_at = $3
FROM open
WHERE g.organization_id = $1 AND g.id = open.id
RETURNING open.status;

-- Ends a snooze or an acknowledgement. No row means that the group has left
-- that state. It returns the policy that pages now.
-- name: ReturnGroupToFiring :one
UPDATE alert_group AS g
SET status = 'firing', acknowledged_by_user_id = NULL, acknowledged_at = NULL, snoozed_until = NULL, updated_at = $4
FROM integration AS i
WHERE g.organization_id = $1 AND g.id = $2 AND g.status = $3
  AND i.organization_id = g.organization_id AND i.id = g.integration_id
RETURNING coalesce(g.escalation_policy_id, i.escalation_policy_id) AS escalation_policy_id;

-- The working hours that an alert group waits for: those of the team that owns
-- the service, or the policy if there is no service. No row means that it
-- does not wait.
-- name: GetHoursToWaitFor :one
SELECT t.working_hours
FROM alert_group AS g
JOIN integration AS i ON i.organization_id = g.organization_id AND i.id = g.integration_id
LEFT JOIN service AS s ON s.organization_id = g.organization_id AND s.id = i.service_id
LEFT JOIN escalation_policy AS p ON p.organization_id = g.organization_id AND p.id = i.escalation_policy_id
JOIN team AS t ON t.organization_id = g.organization_id AND t.id = coalesce(s.team_id, p.team_id)
WHERE g.organization_id = @organization_id AND g.id = @id AND g.severity = 'info' AND t.working_hours IS NOT NULL;

-- Without a time the group does not wait any more.
-- name: HoldGroup :exec
UPDATE alert_group SET held_until = $3, updated_at = $4 WHERE organization_id = $1 AND id = $2;

-- Ends a wait for the working hours. No row means that it is over already,
-- or not over yet. It returns the policy that pages now.
-- name: ReleaseGroup :one
UPDATE alert_group AS g
SET held_until = NULL, updated_at = $3
FROM integration AS i
WHERE g.organization_id = $1 AND g.id = $2 AND g.status = 'firing' AND g.held_until <= $3
  AND i.organization_id = g.organization_id AND i.id = g.integration_id
RETURNING coalesce(g.escalation_policy_id, i.escalation_policy_id) AS escalation_policy_id;

-- name: MarkGroupUnclaimed :exec
UPDATE alert_group SET unclaimed_at = $3, updated_at = $3 WHERE organization_id = $1 AND id = $2;

-- name: GetGroupState :one
SELECT g.status, g.acknowledged_by_user_id, g.acknowledged_at, g.snoozed_until, g.held_until, g.unclaimed_at
FROM alert_group AS g
WHERE g.organization_id = @organization_id AND g.id = @id;

-- Zero without a policy.
-- name: GetAckTimeout :one
SELECT coalesce(p.ack_timeout_seconds, 0)::integer AS seconds
FROM alert_group AS g
JOIN integration AS i ON i.organization_id = g.organization_id AND i.id = g.integration_id
LEFT JOIN escalation_policy AS p ON p.organization_id = g.organization_id AND p.id = coalesce(g.escalation_policy_id, i.escalation_policy_id)
WHERE g.organization_id = @organization_id AND g.id = @id;
