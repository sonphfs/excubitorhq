/* SPDX-License-Identifier: Apache-2.0 */

-- name: InsertSchedule :exec
INSERT INTO schedule (organization_id, id, team_id, name, time_zone, created_at, updated_at, recorded_until, record_at)
VALUES (@organization_id, @id, @team_id, @name, @time_zone, @created_at, @created_at, @created_at, @created_at);

-- name: LockSchedule :one
SELECT id, recorded_until FROM schedule WHERE organization_id = @organization_id AND id = @id FOR UPDATE;

-- name: LockScheduleToRecord :one
SELECT id, recorded_until FROM schedule
WHERE organization_id = @organization_id AND record_at <= @present
ORDER BY record_at
LIMIT 1
FOR UPDATE SKIP LOCKED;

-- name: MarkScheduleRecorded :exec
UPDATE schedule SET recorded_until = $3, record_at = $4
WHERE organization_id = $1 AND id = $2;

-- name: InsertShift :exec
INSERT INTO oncall_shift_log (organization_id, schedule_id, starts_at, ends_at, user_id, override_id, recorded_at)
VALUES (@organization_id, @schedule_id, @starts_at, @ends_at, @user_id, sqlc.narg(override_id), @recorded_at);

-- name: GetShiftAt :one
SELECT * FROM oncall_shift_log
WHERE organization_id = @organization_id AND schedule_id = @schedule_id AND starts_at <= @at AND ends_at > @at;

-- Overrides that are over are in the log and no longer needed.
-- name: DeleteRecordedOverrides :exec
DELETE FROM schedule_override
WHERE organization_id = @organization_id AND schedule_id = @schedule_id AND ends_at <= @recorded_until;

-- name: UpdateSchedule :exec
UPDATE schedule SET team_id = $3, name = $4, time_zone = $5, updated_at = $6
WHERE organization_id = $1 AND id = $2;

-- name: DeleteSchedule :execrows
DELETE FROM schedule WHERE organization_id = @organization_id AND id = @id;

-- name: DeleteScheduleLayers :exec
DELETE FROM schedule_layer WHERE organization_id = @organization_id AND schedule_id = @schedule_id;

-- name: InsertScheduleLayer :exec
INSERT INTO schedule_layer (organization_id, schedule_id, position, frequency, interval_count, start_date, handover_time, windows)
VALUES (@organization_id, @schedule_id, @position, @frequency, @interval_count, @start_date, @handover_time, @windows);

-- name: InsertScheduleParticipant :exec
INSERT INTO schedule_participant (organization_id, schedule_id, layer_position, position, user_id)
VALUES (@organization_id, @schedule_id, @layer_position, @position, @user_id);

-- One statement reads the schedule with its layers, one in each row, so it
-- never sees half of a change.
-- name: GetSchedule :many
SELECT sqlc.embed(s), sqlc.embed(l), array_agg(p.user_id::text ORDER BY p.position)::text[] AS participants
FROM schedule AS s
JOIN schedule_layer AS l ON l.organization_id = s.organization_id AND l.schedule_id = s.id
JOIN schedule_participant AS p
    ON p.organization_id = l.organization_id AND p.schedule_id = l.schedule_id AND p.layer_position = l.position
WHERE s.organization_id = @organization_id AND s.id = @id
GROUP BY s.organization_id, s.id, l.organization_id, l.schedule_id, l.position
ORDER BY l.position;

-- name: ListSchedules :many
SELECT sqlc.embed(s), sqlc.embed(l), array_agg(p.user_id::text ORDER BY p.position)::text[] AS participants
FROM schedule AS s
JOIN schedule_layer AS l ON l.organization_id = s.organization_id AND l.schedule_id = s.id
JOIN schedule_participant AS p
    ON p.organization_id = l.organization_id AND p.schedule_id = l.schedule_id AND p.layer_position = l.position
WHERE s.organization_id = @organization_id AND s.id IN (
    SELECT page.id FROM schedule AS page
    WHERE page.organization_id = @organization_id AND page.id::text > @after_id::text
    ORDER BY page.id::text
    LIMIT @max_rows
)
GROUP BY s.organization_id, s.id, l.organization_id, l.schedule_id, l.position
ORDER BY s.id::text, l.position;

-- name: InsertOverride :one
INSERT INTO schedule_override (organization_id, id, schedule_id, user_id, starts_at, ends_at, created_at)
VALUES (@organization_id, @id, @schedule_id, @user_id, @starts_at, @ends_at, @created_at)
RETURNING *;

-- name: CountOverlappingOverrides :one
SELECT count(*) FROM schedule_override
WHERE organization_id = @organization_id AND schedule_id = @schedule_id AND starts_at < @ends_at AND ends_at > @starts_at;

-- The overrides that end after an instant, in order. Those of a schedule do
-- not overlap, so the order of their ends is that of their starts.
-- name: ListOverrides :many
SELECT * FROM schedule_override
WHERE organization_id = @organization_id AND schedule_id = @schedule_id AND ends_at > @after_end
ORDER BY ends_at
LIMIT @max_rows;

-- name: DeleteOverride :execrows
DELETE FROM schedule_override
WHERE organization_id = @organization_id AND schedule_id = @schedule_id AND id = @id;

-- name: ListOverridesBetween :many
SELECT * FROM schedule_override
WHERE organization_id = @organization_id AND schedule_id = @schedule_id AND ends_at > @starts_at AND starts_at < @ends_at
ORDER BY starts_at;

-- A page goes through a verified Telegram account that is still linked.
-- Email does not count.
-- name: ListUsersThatCanBePaged :many
SELECT DISTINCT m.user_id FROM contact_method AS m
JOIN chat_identity AS c ON c.organization_id = m.organization_id AND c.id = m.chat_identity_id
WHERE m.organization_id = @organization_id AND m.user_id = ANY(@user_ids::uuid[])
    AND m.type = 'telegram' AND m.verified_at IS NOT NULL AND c.unlinked_at IS NULL;

-- Takes a schedule whose last look for gaps is at or before a time.
-- name: LockScheduleToCheck :one
SELECT id FROM schedule
WHERE organization_id = @organization_id AND (gaps_checked_at IS NULL OR gaps_checked_at <= @checked_until)
ORDER BY gaps_checked_at NULLS FIRST, id
LIMIT 1
FOR UPDATE SKIP LOCKED;

-- name: MarkScheduleChecked :exec
UPDATE schedule SET gaps_checked_at = $3 WHERE organization_id = $1 AND id = $2;

-- name: ListGaps :many
SELECT starts_at, ends_at, warned_at FROM schedule_gap WHERE organization_id = @organization_id AND schedule_id = @schedule_id ORDER BY starts_at;

-- name: DeleteGaps :exec
DELETE FROM schedule_gap WHERE organization_id = @organization_id AND schedule_id = @schedule_id;

-- name: InsertGap :exec
INSERT INTO schedule_gap (organization_id, schedule_id, starts_at, ends_at, warned_at)
VALUES (@organization_id, @schedule_id, @starts_at, @ends_at, @warned_at);

-- name: GetTeamToWarn :one
SELECT t.name, c.id AS chat_channel_id, c.provider, c.external_chat_id
FROM team AS t
LEFT JOIN chat_channel AS c ON c.organization_id = t.organization_id AND c.id = t.shared_chat_channel_id
WHERE t.organization_id = @organization_id AND t.id = @id;

-- name: ListManagerIDs :many
SELECT user_id FROM team_member WHERE organization_id = @organization_id AND team_id = @team_id AND role = 'manager' ORDER BY user_id;

-- A message about a schedule. The caller makes sure that it is new.
-- name: InsertScheduleNotice :execrows
WITH added AS (
    INSERT INTO notification (organization_id, id, schedule_id, user_id, chat_channel_id, channel, recipient, message, next_attempt_at, created_at)
    VALUES (@organization_id, @id, @schedule_id, sqlc.narg(user_id), sqlc.narg(chat_channel_id), @channel, @recipient, @message, @created_at, @created_at)
    RETURNING id
)
SELECT pg_notify('excubitor_outbox', '')::text AS hint FROM added;
