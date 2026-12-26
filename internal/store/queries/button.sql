/* SPDX-License-Identifier: Apache-2.0 */

-- Two processes may do this at the same time; the first one wins.
-- name: InsertButtons :exec
INSERT INTO alert_group_button (organization_id, alert_group_id, token, action, snooze_seconds)
SELECT @organization_id, @alert_group_id, unnest(@tokens::bytea[]), unnest(@actions::text[]), unnest(@snooze_seconds::integer[])
ON CONFLICT DO NOTHING;

-- name: ListButtons :many
SELECT token, action, snooze_seconds FROM alert_group_button
WHERE organization_id = @organization_id AND alert_group_id = @alert_group_id;

-- name: GetButton :one
SELECT alert_group_id, action, snooze_seconds FROM alert_group_button
WHERE organization_id = @organization_id AND token = @token;

-- Who is involved in an alert group: the members of the team that owns the
-- service, or else the policy, and everybody whom the group has paged.
-- name: GetInvolvement :one
SELECT coalesce(t.name, '')::text AS team,
    (EXISTS (
        SELECT FROM team_member AS m
        WHERE m.organization_id = g.organization_id AND m.team_id = t.id AND m.user_id = $3
    ) OR EXISTS (
        SELECT FROM notification AS n
        WHERE n.organization_id = g.organization_id AND n.alert_group_id = g.id AND n.escalation_run_id IS NOT NULL AND n.user_id = $3
    ))::boolean AS involved
FROM alert_group AS g
JOIN integration AS i ON i.organization_id = g.organization_id AND i.id = g.integration_id
LEFT JOIN service AS s ON s.organization_id = i.organization_id AND s.id = i.service_id
LEFT JOIN escalation_policy AS p ON p.organization_id = i.organization_id AND p.id = coalesce(g.escalation_policy_id, i.escalation_policy_id)
LEFT JOIN team AS t ON t.organization_id = g.organization_id AND t.id = coalesce(s.team_id, p.team_id)
WHERE g.organization_id = $1 AND g.id = $2;

-- The state of a group in the words of a message: who or what brought it
-- there, and when. An acknowledgement ends at returns_at.
-- name: DescribeGroup :one
SELECT g.status, g.snoozed_until, g.event_count, g.first_event_at, t.due_at AS returns_at, e.actor_kind, e.occurred_at, coalesce(u.name, '')::text AS person
FROM alert_group AS g
JOIN alert_group_event AS e ON e.organization_id = g.organization_id AND e.alert_group_id = g.id AND e.to_status = g.status
LEFT JOIN users AS u ON u.organization_id = e.organization_id AND u.id = e.actor_user_id
LEFT JOIN alert_group_timer AS t ON t.organization_id = g.organization_id AND t.alert_group_id = g.id
    AND t.kind = 'acknowledgement_expiry' AND t.executed_at IS NULL
WHERE g.organization_id = @organization_id AND g.id = @id
ORDER BY e.id DESC
LIMIT 1;
