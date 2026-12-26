/* SPDX-License-Identifier: Apache-2.0 */

-- name: InsertTimer :exec
INSERT INTO alert_group_timer
    (organization_id, id, alert_group_id, kind, due_at, created_at, escalation_run_id, loop_number, step_position)
VALUES
    (@organization_id, @id, @alert_group_id, @kind, @due_at, @created_at,
     sqlc.narg(escalation_run_id), sqlc.narg(loop_number), sqlc.narg(step_position));

-- name: DeletePendingTimers :execrows
DELETE FROM alert_group_timer
WHERE organization_id = @organization_id AND alert_group_id = @alert_group_id AND executed_at IS NULL;

-- Lists the timers that are due, after a given one. It locks nothing.
-- name: ListDueTimers :many
SELECT id, alert_group_id, kind, due_at, escalation_run_id, coalesce(loop_number, 0)::integer AS loop_number, coalesce(step_position, 0)::integer AS step_position
FROM alert_group_timer
WHERE organization_id = @organization_id AND executed_at IS NULL AND due_at <= @now
  AND kind = ANY (@kinds::text[]) AND (due_at, id) > (@after_due_at::timestamptz, @after_id::uuid)
ORDER BY due_at, id
LIMIT @max_rows;

-- Locks a timer that is still pending, and its group. It never waits: that
-- is why it cannot end in a deadlock with somebody who holds the group and
-- wants to delete its timers.
-- name: LockTimer :one
SELECT t.id
FROM alert_group_timer AS t
JOIN alert_group AS g ON g.organization_id = t.organization_id AND g.id = t.alert_group_id
WHERE t.organization_id = @organization_id AND t.id = @id AND t.executed_at IS NULL
FOR NO KEY UPDATE OF g, t SKIP LOCKED;

-- name: MarkTimerExecuted :exec
UPDATE alert_group_timer
SET executed_at = $3
WHERE organization_id = $1 AND id = $2;

-- The timers that should have been executed. $2 is the present time.
-- name: TimerBacklog :one
SELECT count(*) AS count, coalesce(min(due_at), $2)::timestamptz AS oldest
FROM alert_group_timer
WHERE organization_id = $1 AND executed_at IS NULL AND due_at <= $2;
