# Core schema v0

This page describes [schema-v0.sql](schema-v0.sql), the draft PostgreSQL schema of the paging core. It prepares backlog task EXC-103 in the [backlog](../backlog.md).

> **Status: draft, 2026-12-24.** The project has no code yet. The file is a design document in SQL form, not a migration. The real migrations are goose files, written from task EXC-111 onward ([ADR-0031](../adr/0031-database-migrations.md)), and they may differ from this draft. Every choice that the sources do not make is listed under [Open points](#open-points) as a proposal.

## What the file is

- One SQL file that creates 34 tables, their indexes, two functions and one database role, inside a single transaction.
- It covers milestone M1a in full, and the parts of M1b and M1c that the sources already describe: silences, personal notification rules and the audit table.
- It needs PostgreSQL 16 or later and no extension.
- It is meant to be read and argued about. Task EXC-103 is done when the DDL runs cleanly on PostgreSQL 16 and 19 and the ERD is in the repository; see [How it was checked](#how-it-was-checked) for what has and has not been run.

## Rules the schema follows

| Rule | Where it comes from | How the draft applies it |
| --- | --- | --- |
| `organization_id` is in every unique key, and every foreign key is composite with it | Design correction D24, requirement F2, [ADR-0009](../adr/0009-multi-tenancy.md) (EXC-095) | `organization_id` is the first column of every primary key and every unique index. Only the table `organization` is exempt. A row of one organization cannot reference a row of another |
| The database never fills in a timestamp | [ADR-0012](../adr/0012-time-source-and-simulated-time.md) (EXC-097, EXC-116): no `now()` in business SQL | No column has a `now()` or `CURRENT_TIMESTAMP` default. Every `timestamptz` column is set by the application through its `Clock` interface. Which clock reading feeds each column is given by the table in ADR-0012 |
| Instants are `timestamptz` | Design correction D11 | The only date and time columns without a zone are `schedule_layer.starts_on` and `schedule_layer.handoff_time`. They are local rule values, read with `schedule.time_zone` |
| No raw token or secret is stored | Design correction D16, [ADR-0020](../adr/0020-secret-and-token-management.md), [ADR-0030](../adr/0030-authentication-in-first-releases.md) (EXC-100) | Compared values are SHA-256 hashes in `*_hash` columns of exactly 32 bytes; passwords are argon2id hashes. Secrets that must be read back use envelope encryption: the ciphertext and nonce of the value, the wrapped data key with its nonce, and the ID of the master key |
| No foreign key points at `alert_event` | Design correction D13, [ADR-0010](../adr/0010-partitioning-and-retention-of-alert-event.md) (EXC-098) | `alert_event` is partitioned by day and has no foreign key in either direction, so a partition is dropped without checking another table |
| One open group per fingerprint | Design correction D6, [ADR-0007](../adr/0007-deduplication-fingerprint-and-event-ordering.md) (EXC-158) | A partial unique index on (`organization_id`, `integration_id`, `fingerprint`) for groups that are not resolved |
| A notification is created exactly once | [ADR-0006](../adr/0006-notification-delivery-semantics-and-idempotency-key.md) (EXC-195) | A unique index over the seven parts of the idempotency key |
| History cannot be rewritten | Design correction D12, requirements N18 and N25 (EXC-160, EXC-180) | Four append-only tables, enforced by privileges and by a trigger |
| Closed value sets can grow without a rewrite | [ADR-0031](../adr/0031-database-migrations.md), expand and contract | `text` columns with `CHECK` constraints, not enum types |

## Tables

"New" marks the tables that the original data model lacked and that design correction D28 and task EXC-103 name.

| Table | Purpose | Source |
| --- | --- | --- |
| `organization` | One row per installation until 1.0 | F2, [ADR-0009](../adr/0009-multi-tenancy.md) |
| `users` | Accounts, time zone, role, password hash. Named `users` because `user` is a reserved word | B1, N8, ADR-0030, EXC-176, EXC-225 |
| `team`, `team_member` | Teams, their members and the team's shared chat channel | B1, B4, EXC-176 |
| `chat_channel` | A group chat that can be an escalation target or a team's shared channel | B4, EXC-191 |
| `contact_method` (new) | A verified way to reach a person | D28, D35, EXC-176 |
| `chat_identity` (new) | A chat account linked to a user | D2, D28, N9, [ADR-0018](../adr/0018-chat-model-telegram-and-slack.md), EXC-214 |
| `chat_link_code` | One-time linking code, stored as a hash | N9, EXC-214 |
| `user_session` | Sign-in sessions, stored as a hash | N8, ADR-0030, EXC-225 |
| `api_token` | API tokens of a user, stored as a hash | N8, N16, ADR-0030, EXC-226 |
| `idempotency_key` (new) | Stored result of a write request that carried `Idempotency-Key` | D28, [ADR-0014](../adr/0014-api-contract.md), EXC-115 |
| `notification_channel_config` | Channel settings with an encrypted secret, its wrapped data key and the key ID | N16, [ADR-0020](../adr/0020-secret-and-token-management.md), EXC-227 |
| `schedule`, `schedule_layer`, `schedule_layer_member` | Rotation rules in local time and the people they rotate through | B2, D11, [ADR-0013](../adr/0013-on-call-schedule-algorithm-and-shift-log.md), EXC-175 |
| `schedule_override` | One person covers a schedule for a range of instants | B3, EXC-178 |
| `oncall_shift_log` (append-only) | Shifts that have taken place | D12, N18, [ADR-0013](../adr/0013-on-call-schedule-algorithm-and-shift-log.md), EXC-180 |
| `escalation_policy`, `escalation_step` | Ordered steps, one target each, wait time, repeat count | B4, EXC-191 |
| `service` | Owning team, tier, runbook, default policy | B1, EXC-176 |
| `integration`, `integration_token` | An alert source, its default route and its hashed tokens | A1, A2, [ADR-0032](../adr/0032-alert-source-integration-model.md), EXC-153, EXC-193 |
| `alert_event` (partitioned) | The inbox and the record of every received payload | D9, D13, [ADR-0003](../adr/0003-hot-path-queue-on-domain-tables.md), [ADR-0010](../adr/0010-partitioning-and-retention-of-alert-event.md), EXC-111, EXC-152, EXC-159 |
| `alert_group` | The unit that gets paged, with the suppressed flag | A3, D3, D6, [ADR-0008](../adr/0008-alert-group-state-machine-silence-snooze.md), EXC-158 |
| `alert_group_event` (new, append-only) | Every state transition of a group, with actor and time | D12, N18, EXC-160 |
| `escalation_run` (new) | One pass of a group through a policy, with its loop counter | D4, D28, ADR-0006, EXC-191 |
| `alert_group_timer` (new) | The timer table: `kind`, `due_at`, `executed_at` | D10, D28, [ADR-0005](../adr/0005-leaderless-timers-and-periodic-work.md), EXC-190 |
| `notification_rule` | A person's order of channels per urgency (used from M1b) | B7, ADR-0006 |
| `notification` | The outbox: seven-part key, four states, lease | D4, D5, D34, ADR-0003, ADR-0006, EXC-195 |
| `notification_attempt` (append-only) | One row per send attempt, including test pages | N11, EXC-218 |
| `chat_action_token` | The opaque 16-byte token behind a chat button, stored as a hash | D2, ADR-0018, EXC-215 |
| `chat_consumer_lease` | The lease of the single long-polling consumer | D15, ADR-0018, EXC-213 |
| `silence` | Label matchers and a time range (M1b) | A4, ADR-0008, EXC-305 |
| `audit_log` (append-only) | Who changed what and when (written from M1b) | F6, N25, ADR-0030 |

## Diagrams

These five diagrams are drawn from `schema-v0.sql` by `tools/diagrams/generate.py`, so they show every table, column, primary key and foreign key of the file. The first is the map; the other four show the columns of one area each.

![Schema v0: 34 tables in six areas](../diagrams/schema-overview.svg)

Editable source: [schema-overview.drawio](../diagrams/schema-overview.drawio).

![Schema v0: identity and access](../diagrams/schema-identity.svg)

Editable source: [schema-identity.drawio](../diagrams/schema-identity.drawio).

![Schema v0: schedules and escalation policies](../diagrams/schema-oncall.svg)

Editable source: [schema-oncall.drawio](../diagrams/schema-oncall.drawio).

![Schema v0: services, ingestion and alert groups](../diagrams/schema-alerting.svg)

Editable source: [schema-alerting.drawio](../diagrams/schema-alerting.drawio).

![Schema v0: notifications and chat](../diagrams/schema-notification.svg)

Editable source: [schema-notification.drawio](../diagrams/schema-notification.drawio).

## Main relations

The diagram shows the main relations. `organization_id` is part of every key and is left out for readability, as are the sign-in tables, `idempotency_key`, `silence` and `audit_log`. The dotted lines to `alert_event` are plain columns, not foreign keys.

```mermaid
erDiagram
    organization ||--o{ users : "has"
    organization ||--o{ team : "has"
    team ||--o{ team_member : "has"
    users ||--o{ team_member : "is"
    users ||--o{ contact_method : "is reached by"
    users ||--o{ chat_identity : "is linked to"
    chat_identity ||--o{ contact_method : "backs"
    team }o--o| chat_channel : "shared channel"
    team ||--o{ service : "owns"
    team ||--o{ schedule : "owns"
    team ||--o{ escalation_policy : "owns"
    schedule ||--|{ schedule_layer : "layers"
    schedule_layer ||--|{ schedule_layer_member : "rotates through"
    users ||--o{ schedule_layer_member : "takes turns"
    schedule ||--o{ schedule_override : "overrides"
    schedule ||--o{ oncall_shift_log : "records"
    escalation_policy ||--|{ escalation_step : "ordered steps"
    escalation_step }o--o| schedule : "targets"
    escalation_step }o--o| users : "targets"
    escalation_step }o--o| team : "targets"
    escalation_step }o--o| chat_channel : "targets"
    service }o--o| escalation_policy : "default policy"
    service ||--o{ integration : "receives from"
    integration }o--|| escalation_policy : "default route"
    integration ||--o{ integration_token : "authenticates with"
    integration ||..o{ alert_event : "produces, no foreign key"
    alert_group ||..o{ alert_event : "groups, no foreign key"
    integration ||--o{ alert_group : "has"
    service ||--o{ alert_group : "has"
    alert_group ||--o{ alert_group_event : "logs"
    alert_group ||--o{ escalation_run : "runs"
    escalation_policy ||--o{ escalation_run : "followed by"
    alert_group ||--o{ alert_group_timer : "schedules"
    escalation_run ||--o{ alert_group_timer : "step timers"
    escalation_run ||--o{ notification : "creates"
    alert_group ||--o{ notification : "pages through"
    users ||--o{ notification : "receives"
    chat_channel ||--o{ notification : "receives"
    notification ||--o{ notification_attempt : "send attempts"
    notification ||--o{ chat_action_token : "buttons"
    users ||--o{ notification_rule : "configures"

    alert_event {
        bigint id "identity, arrival order"
        timestamptz received_at "partition key, daily"
        bytea payload_hash
        bytea raw_payload "NULL for repeated content"
        bigint body_event_id "row that holds the body"
        timestamptz processed_at
    }
    alert_group {
        text fingerprint
        text status "firing, acknowledged, snoozed, resolved"
        boolean suppressed
        bigint event_count
    }
    escalation_run {
        int loop_number
        int step_position
        timestamptz ended_at
    }
    alert_group_timer {
        text kind
        timestamptz due_at
        timestamptz executed_at
    }
    notification {
        int loop_number
        int step_position
        text channel
        int rule_position
        text status "pending, sending, sent, failed"
        timestamptz lease_expires_at
    }
    integration_token {
        bytea token_hash "SHA-256, never the token"
        timestamptz expires_at "end of rotation overlap"
    }
```

## Details worth knowing

- **Dedup.** The engine inserts an `alert_group` with `ON CONFLICT (organization_id, integration_id, fingerprint) WHERE status <> 'resolved' DO UPDATE`, which increments `event_count`. Any number of resolved groups with the same fingerprint can exist next to one open group.
- **Idempotency key of a notification.** The seven parts of ADR-0006 map to `alert_group_id`, `escalation_run_id`, `loop_number`, `step_position`, the recipient, `channel` and `rule_position`. The recipient is exactly one of `user_id` and `chat_channel_id`, so the unique index uses `NULLS NOT DISTINCT` (available from PostgreSQL 15).
- **Lease.** A `CHECK` constraint ties the state `sending` to a non-null `lease_expires_at`, and `sent` and `failed` to their timestamps.
- **Timers.** A pending timer is cancelled by deleting its row. A unique index stops a retried transaction from scheduling the same step of the same loop twice.
- **Inbox.** `ingest` writes `alert_event` rows with the processing columns empty. `engine` sets them once. The payload is `bytea` so that a body that is not valid JSON is still stored (EXC-151).
- **Append-only.** `oncall_shift_log`, `alert_group_event`, `notification_attempt` and `audit_log` grant only `SELECT` and `INSERT` to the application role `excubitor_app`. A trigger also rejects `UPDATE`, `DELETE` and `TRUNCATE` for every role, including the owner.
- **Partitions.** The helper function `alert_event_create_partition(day)` creates the partition of one UTC day. It takes the day as an argument and does not read the clock.

## How it was checked

The checks below were run on 2026-12-24 on a development machine, in throwaway Docker containers that were removed afterwards. They show that the DDL is valid and that the constraints behave as described. They say nothing about performance: no load was applied and nothing was measured.

| PostgreSQL | Loaded with `psql -v ON_ERROR_STOP=1` | Behaviour tests |
| --- | --- | --- |
| 16.16 (`postgres:16-alpine`) | Clean | Passed |
| 17.12 (`postgres:17-alpine`) | Clean | Passed |
| 18.7 (`postgres:18-alpine`) | Clean | Passed |
| 19 | **Not tested.** No PostgreSQL 19 image was available locally | Not run |

Task EXC-103 asks for PostgreSQL 16 and 19. The run on 19 is still to be done, so that criterion is not met yet.

A consistency review on the same day changed the file after those runs: the column order of the primary key and the new `body_event_id` on `alert_event`, the prefix of partition names, and the wrapped data key columns on `notification_channel_config`. The changed file was loaded again on 16.16 and 18.7 only, with a few inserts against the new constraints. It was not loaded again on 17, and the behaviour tests below were not repeated.

The behaviour tests, with the same result on all three versions:

- **Partial unique index.** A second insert of an open fingerprint with `ON CONFLICT` returned the existing group with `event_count` 2. A plain second insert failed with a unique violation. After the group was resolved, a new group with the same fingerprint was accepted, and two resolved groups coexisted with one open group. Setting a resolved group back to firing while another group was open failed.
- **Append-only.** As the table owner, `UPDATE`, `DELETE` and `TRUNCATE` on `oncall_shift_log` and `UPDATE` and `DELETE` on `alert_group_event` were rejected by the trigger. As `excubitor_app`, an insert succeeded and `UPDATE`, `DELETE` and `TRUNCATE` failed with "permission denied"; the same role could still update an ordinary table.
- **Idempotency key.** The same seven-part key inserted twice gave zero rows with `ON CONFLICT DO NOTHING` and a unique violation without it. The same step and person in loop 2 was accepted.
- **Lease.** Setting a notification to `sending` without a lease failed the `CHECK` constraint.
- **Partitions.** Rows on both sides of midnight UTC landed in the right daily partitions. A row for a day with no partition was rejected. Dropping a partition removed its rows and needed no other table.
- **Tenancy.** A `team_member` row of one organization that pointed at a team of another failed the foreign key.
- **Catalog queries.** `organization` is the only table without `organization_id`. `organization_pkey` is the only unique index that does not start with `organization_id`. Every foreign key includes `organization_id`. No foreign key points at `alert_event`. No column default reads the clock. No column is `timestamp without time zone`.
- **Atomic load.** Loading the file a second time failed on the first statement and changed nothing.

## Open points

Each item is a choice made in the draft because the sources are silent or disagree. All are proposals until the ADR or task named with them decides.

1. **Inbox processing state.** The draft lets `engine` update each `alert_event` row once (`processed_at`, `outcome`, `normalized`, `alert_group_id`). The [system analysis](../../system-analysis.md) calls the table append-only. The alternative is a cursor per integration and a separate table for the normalized form. Ordered claiming within an integration is also not designed here. ADR-0007 proposes the marker on the row (`processed_at` here) and orders events by `received_at`, then `id`; the inbox index of this draft orders by `id` alone. With several `ingest` replicas the two orders can differ, so one of the two must change. Spike EXC-091 and [ADR-0007](../adr/0007-deduplication-fingerprint-and-event-ordering.md) decide.
2. **Payload type.** `raw_payload` is `bytea`; the ERD of the system analysis shows JSON. JSON cannot hold a broken payload, which EXC-151 says must not be lost.
3. **No foreign key out of `alert_event`.** The sources only forbid foreign keys pointing in. The draft has none in either direction; EXC-091 can show whether an outgoing key costs anything.
4. **Column name.** Settled: the timer column is `alert_group_id` in ADR-0005 too, like in every other table.
5. **Identifier type.** The sources do not choose one. The draft uses `uuid` values generated by the application, and a `bigint` identity for `alert_event` because arrival order matters there.
6. **Role names.** ADR-0030 gives M1a two roles without naming them. The draft uses `admin` and `user` on `users`, and `manager` and `member` on `team_member`.
7. **Repeat count.** The ERD of the system analysis puts `repeat_count` on the step; requirement B4 describes the policy repeating. The draft puts it on `escalation_policy`, limited to 0 to 5. The system analysis also calls the counter on the alert group `repeat_count`; the draft names that one `event_count` to keep the two apart.
8. **Shape of the idempotency key.** The system analysis shows one `idempotency_key` column on `notification`. The draft uses a unique index over the part columns. `step_position` 0 stands for the notice to the shared channel after the last loop, and `rule_position` 0 for "no personal rule".
9. **Policy edited during a run.** A run and its notifications refer to a step by position, not by a foreign key, so that history never blocks an edit. What a running escalation does when its policy changes is not specified.
10. **Channel secrets.** Whether channel credentials live in the database (`notification_channel_config`) or only in the environment is not decided. The table shows the storage rule either way. Its columns follow the envelope encryption of ADR-0020: a wrapped data key and two nonces. Since EXC-227 every encrypted value is in one table, `secret`, so a table for channel settings will not have these columns. The token tables also store a short non-secret `token_prefix`, which ADR-0020 still lists as an open point.
11. **Roles and partitions.** The name `excubitor_app` is a proposal. Creating and dropping partitions needs the owner of `alert_event`, which the application role is not. ADR-0010 lets `serve` (the `engine` role) create, detach and drop partitions, while ADR-0031 says that `serve` never migrates; the role that `serve` connects as would then have to own `alert_event`, or the work must go through a function or a role that has the right. The helper here uses `CREATE TABLE ... PARTITION OF`; ADR-0010 proposes a standalone table that is then attached. The trigger also blocks any later retention delete on the four append-only tables.
12. **Idempotency scope.** `idempotency_key` is scoped per user and has an `expires_at`. The retention time and the scope are for ADR-0014.
13. **Silences.** The format of `matchers` is not specified, and the draft does not record which silence suppressed a group.
14. **Not drafted yet.** Routes with conditions (B5 at M1b), maintenance windows (A4), grouping settings (A3 at M1b), time-of-day restrictions of a layer (B2 at M1b), shift swaps (B3 at M1c), heartbeats (A5), OIDC identities (F4), contact methods beyond email and Telegram, and River's own tables, which `rivermigrate` creates.
15. **Rules S1 and S3 of ADR-0009.** S1 asks every domain table to reference `organization` directly. In the draft 5 tables do (`users`, `chat_channel`, `team`, `notification_channel_config`, `chat_consumer_lease`); 27 reach it only through a composite foreign key to a parent, and `alert_event` has no foreign key at all (item 3). S3 asks for a key on exactly (`organization_id`, `id`); `team_member`, `schedule_layer_member`, `idempotency_key` and `chat_consumer_lease` have no `id` column and use a natural key. Either the draft adds these keys or ADR-0009 allows the cases.
16. **Key of the shift log.** ADR-0013 asks for a unique key on schedule, layer and start instant. The key of the draft is (`organization_id`, `schedule_id`, `user_id`, `starts_at`, `source`), because `layer_id` is NULL on an override row. That key does not stop two replicas from recording two different people for the same start. ADR-0013 also names an anchor instant stored in UTC; the draft stores the anchor as a local date and time (`starts_on`, `handoff_time`).
17. **Repeated content.** `body_event_id` and the rule "same partition only" follow ADR-0010. No index supports a lookup by `payload_hash`: ingest remembers recent payloads instead (EXC-159).
18. **Outcome names.** Decided in EXC-267: `notification_attempt.outcome` uses `accepted`, `rate_limited`, `timeout`, `temporary_failure`, `permanent_failure` and `skipped`. The first five are also the values of the `result` label of `excubitor_channel_send_attempts_total` ([observability.md](../observability.md)).
