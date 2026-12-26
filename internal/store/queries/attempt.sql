/* SPDX-License-Identifier: Apache-2.0 */

-- name: LogAttempt :exec
INSERT INTO notification_attempt
    (organization_id, notification_id, user_id, chat_channel_id, channel, attempt_number, is_test, outcome, error, started_at, finished_at)
SELECT @organization_id, n.id, n.user_id, n.chat_channel_id, n.channel, @attempt_number, false, @outcome, sqlc.narg(error), @started_at, @finished_at
FROM notification AS n
WHERE n.organization_id = @organization_id AND n.id = @notification_id;

-- name: LogTestAttempt :exec
INSERT INTO notification_attempt
    (organization_id, user_id, channel, attempt_number, is_test, outcome, error, started_at, finished_at)
VALUES (@organization_id, @user_id, @channel, 1, true, @outcome, sqlc.narg(error), @started_at, @finished_at);

-- name: GetUserByEmail :one
SELECT * FROM users WHERE organization_id = @organization_id AND email = @email;

-- Where the messages for a person go: the conditions are those of the pages.
-- name: ListAddresses :many
SELECT coalesce(c.external_user_id, m.address, '')::text AS address
FROM contact_method AS m
LEFT JOIN chat_identity AS c ON c.organization_id = m.organization_id AND c.id = m.chat_identity_id
WHERE m.organization_id = @organization_id AND m.user_id = @user_id AND m.type = @channel
  AND m.verified_at IS NOT NULL AND c.unlinked_at IS NULL
ORDER BY m.created_at, m.id;
