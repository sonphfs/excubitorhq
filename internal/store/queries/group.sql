/* SPDX-License-Identifier: Apache-2.0 */

-- The dedup rules are in ADR-0007. A group is open unless it is resolved.

-- Takes back the last group of a fingerprint if it was resolved after
-- @resolved_after. It must not touch it while another group is open: two
-- would be against the unique index.
-- name: ReopenAlertGroup :one
WITH last AS (
    SELECT r.id
    FROM alert_group AS r
    WHERE r.organization_id = @organization_id AND r.integration_id = @integration_id AND r.fingerprint = @fingerprint
      AND r.status = 'resolved' AND r.resolved_at > @resolved_after::timestamptz
      AND NOT EXISTS (
          SELECT FROM alert_group AS o
          WHERE o.organization_id = @organization_id AND o.integration_id = @integration_id AND o.fingerprint = @fingerprint
            AND o.status <> 'resolved'
      )
    ORDER BY r.resolved_at DESC
    LIMIT 1
)
UPDATE alert_group AS g
SET status = 'firing', resolved_at = NULL,
    title = @title, severity = @severity, labels = @labels,
    event_count = g.event_count + 1, last_event_at = @received_at, updated_at = @now
FROM last
WHERE g.organization_id = @organization_id AND g.id = last.id
RETURNING g.id, g.suppressed;

-- Creates a group, or counts the event in the open one. The count is 1 only
-- for a new group.
-- name: UpsertAlertGroup :one
INSERT INTO alert_group AS g
    (organization_id, id, integration_id, fingerprint, status, title, severity, labels, event_count,
     first_event_at, last_event_at, created_at, updated_at)
VALUES
    (@organization_id, @id, @integration_id, @fingerprint, 'firing', @title, @severity, @labels, 1,
     @received_at, @received_at, @now, @now)
ON CONFLICT (organization_id, integration_id, fingerprint) WHERE status <> 'resolved'
DO UPDATE SET title = EXCLUDED.title, severity = EXCLUDED.severity, labels = EXCLUDED.labels,
    event_count = g.event_count + 1, last_event_at = EXCLUDED.last_event_at, updated_at = EXCLUDED.updated_at
RETURNING g.id, g.suppressed, g.event_count, g.held_until;

-- Closes the open group of a fingerprint, whether or not somebody has
-- acknowledged it.
-- name: ResolveAlertGroup :one
WITH open AS (
    SELECT o.id, o.status
    FROM alert_group AS o
    WHERE o.organization_id = @organization_id AND o.integration_id = @integration_id AND o.fingerprint = @fingerprint
      AND o.status <> 'resolved'
    FOR NO KEY UPDATE
)
UPDATE alert_group AS g
SET status = 'resolved', snoozed_until = NULL, held_until = NULL, unclaimed_at = NULL, resolved_at = @received_at::timestamptz, last_event_at = @received_at::timestamptz, updated_at = @now
FROM open
WHERE g.organization_id = @organization_id AND g.id = open.id
RETURNING g.id, g.suppressed, g.escalation_policy_id, open.status AS old_status;

-- Keeps the route of a group. NULL is the default route.
-- name: SetGroupPolicy :exec
UPDATE alert_group SET escalation_policy_id = $3
WHERE organization_id = $1 AND id = $2 AND escalation_policy_id IS DISTINCT FROM $3;

-- name: LogAlertGroupEvent :exec
INSERT INTO alert_group_event
    (organization_id, alert_group_id, kind, from_status, to_status, actor_kind, actor_user_id, occurred_at, loop_number, step_position)
VALUES
    (@organization_id, @alert_group_id, @kind, sqlc.narg(from_status), sqlc.narg(to_status), @actor_kind, sqlc.narg(actor_user_id), @occurred_at,
     sqlc.narg(loop_number), sqlc.narg(step_position));

-- Logs a page, unless one is logged since the group began to fire. Two
-- notifiers at the same moment can both log one, so a reader takes the first.
-- name: LogAlertGroupNotified :exec
INSERT INTO alert_group_event
    (organization_id, alert_group_id, kind, actor_kind, occurred_at)
SELECT @organization_id, @alert_group_id::uuid, 'notified', 'system', @occurred_at::timestamptz
WHERE NOT EXISTS (
    SELECT FROM alert_group_event AS n
    WHERE n.organization_id = @organization_id AND n.alert_group_id = @alert_group_id::uuid AND n.kind = 'notified'
      AND n.id > (
          SELECT coalesce(max(s.id), 0)
          FROM alert_group_event AS s
          WHERE s.organization_id = @organization_id AND s.alert_group_id = @alert_group_id::uuid AND s.kind IN ('created', 'reopened')
      )
);

-- The first page and the first acknowledgement of each time that the group
-- fired. It leaves out the times without the one or the other.
-- name: ListAlertGroupResponses :many
WITH logged AS (
    SELECT e.kind, e.occurred_at,
        count(*) FILTER (WHERE e.kind IN ('created', 'reopened')) OVER (ORDER BY e.id) AS firing
    FROM alert_group_event AS e
    WHERE e.organization_id = @organization_id AND e.alert_group_id = @alert_group_id
)
SELECT
    (min(occurred_at) FILTER (WHERE kind = 'notified'))::timestamptz AS notified_at,
    (min(occurred_at) FILTER (WHERE kind = 'acknowledged'))::timestamptz AS acknowledged_at
FROM logged
GROUP BY firing
HAVING count(*) FILTER (WHERE kind = 'notified') > 0 AND count(*) FILTER (WHERE kind = 'acknowledged') > 0
ORDER BY firing;
