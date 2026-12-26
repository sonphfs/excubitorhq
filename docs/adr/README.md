# Architecture decision records

This folder holds the architecture decision records (ADRs) of Excubitor (working name). Each ADR states one decision, why it was made, what follows from it and what was rejected.

The project is at the design stage and has no code yet. Every ADR here is **Proposed** except ADR-0029 (license), which is Accepted: no other has been accepted, and none is backed by a measurement. Acceptance happens during milestone M0 and later, through the tasks listed below. Target dates for each milestone are in the [roadmap](../../ROADMAP.md).

## How to read the status

| Status | Meaning |
| --- | --- |
| Proposed | The file exists. The decision is the current plan but is not yet accepted |
| Planned | Listed in the architecture review. The file is not written yet |
| Accepted | Merged as accepted. ADR-0013 and ADR-0029 have this status today |
| Superseded | Replaced by a later ADR, which it links to. No ADR has this status today |

The process itself is described in [ADR-0001](0001-adr-process-and-baseline-versions.md).

## Numbering

Numbers 0001 to 0028 follow the catalogue proposed by the architecture review, so that references to an ADR number in other project documents stay valid. Numbers 0029 to 0033 were added for decisions that the catalogue did not number. Gaps in the written files are expected: the missing numbers are planned ADRs.

## Written ADRs

Twenty-five decisions are written up. All are dated 2026-12-24 except ADR-0011, 2026-12-25, and ADR-0017, 2026-12-26.

| No. | Title | Decision in one line | Acceptance task | Milestone |
| --- | --- | --- | --- | --- |
| [0001](0001-adr-process-and-baseline-versions.md) | ADR process and baseline platform versions | Short ADR template; PostgreSQL 16 minimum; Go 1.27 | EXC-005 | M0 |
| [0002](0002-process-topology-four-roles.md) | Process topology: one binary, four roles | `ingest`, `engine`, `notifier`, `api`; one pool per role | EXC-090 | M0 |
| [0003](0003-hot-path-queue-on-domain-tables.md) | Hot path queue on domain tables | Inbox, timer table, outbox; `SKIP LOCKED`; River only for background work | EXC-092 | M0 |
| [0004](0004-scope-of-river.md) | Scope of River | Background work only, behind an interface, no Pro features | EXC-092 | M0 |
| [0005](0005-leaderless-timers-and-periodic-work.md) | Leaderless timers and periodic work | Timer table scanned every second; transaction-level advisory lock | EXC-093 | M0 |
| [0006](0006-notification-delivery-semantics-and-idempotency-key.md) | Notification delivery semantics and idempotency key | Created exactly once, sent at least once; seven-part key | EXC-094 | M0 |
| [0007](0007-deduplication-fingerprint-and-event-ordering.md) | Deduplication, fingerprint and event ordering | Partial unique index; ordering per integration | EXC-094 | M0 |
| [0008](0008-alert-group-state-machine-silence-snooze.md) | Alert group state machine, silence and snooze | A group is always created; suppressed is a state of the group | EXC-094 | M0 |
| [0009](0009-multi-tenancy.md) | Multi-tenancy | One organization per installation until 1.0; schema ready; row-level security deferred | EXC-095 | M0 |
| [0010](0010-partitioning-and-retention-of-alert-event.md) | Partitioning and retention of `alert_event` | Daily partitions, created 7 days ahead, removed by dropping the partition | EXC-098 | M0 |
| [0011](0011-listen-notify-pgbouncer-and-connection-budget.md) | LISTEN/NOTIFY, PgBouncer and connection budget | NOTIFY is a hint; poll-only mode; 24 connections per replica (proposal) | EXC-196 | M1a |
| [0012](0012-time-source-and-simulated-time.md) | Time source and simulated time | PostgreSQL time through a `Clock` interface; a time source per timestamp column | EXC-097 | M0 |
| [0013](0013-on-call-schedule-algorithm-and-shift-log.md) | On-call schedule algorithm and shift log | Own recurrence code; append-only `oncall_shift_log` | EXC-096 | M0 |
| [0014](0014-api-contract.md) | API contract | A subset of OpenAPI 3.1, RFC 9457 errors, cursor pagination, `Idempotency-Key` | EXC-115 | M0 |
| [0015](0015-package-structure-and-dependency-rules.md) | Package structure and dependency rules | Modular monolith; pure core packages; import lint in CI | EXC-110 | M0 |
| [0016](0016-expression-language-and-sandbox.md) | Expression language and sandbox | CEL with cost limits for mapping and routing; no user-written message templates | EXC-156 | M1a |
| [0017](0017-message-rendering-and-escaping.md) | Message rendering and per-channel escaping | Messages stored without markup; one function per channel escapes them; payload text is marked as foreign | EXC-216 | M1a |
| [0018](0018-chat-model-telegram-and-slack.md) | Chat model: Telegram and Slack | Bot API over `net/http`; long polling with a lease; a queue per chat; Slack Socket Mode | EXC-210 | M1a |
| [0020](0020-secret-and-token-management.md) | Secret and token management | Envelope encryption; tokens stored as hashes | EXC-100 | M0 |
| [0025](0025-terraform-provider.md) | Terraform provider | Hand-written on `terraform-plugin-framework`; spec drift test | EXC-740 | M3 |
| [0029](0029-license-and-contribution-terms.md) | License and contribution terms | Apache-2.0, DCO 1.1, no CLA, docs under CC BY 4.0 | EXC-016, EXC-073 | M0 |
| [0030](0030-authentication-in-first-releases.md) | Authentication in the first releases | Local accounts and tokens at alpha; audit at beta; OIDC at M1c; full RBAC at M3 | EXC-100 | M0 |
| [0031](0031-database-migrations.md) | Database migrations | goose with a separate `migrate` command; expand and contract | EXC-111, EXC-252 | M0, M1a |
| [0032](0032-alert-source-integration-model.md) | Alert source integration model | One normalized alert; four ways in; presets as data; no source code on the hot path | EXC-157, EXC-504, EXC-761 | M1a, M1c, M3 |
| [0033](0033-postgresql-failure-model.md) | PostgreSQL failure model | A failure and expected behavior table; 503 with `Retry-After`; break-glass; a conditional "no alert lost" commitment | EXC-099 | M0 |

## Find a decision by topic

Some topics are part of a wider ADR. This table points to the right file.

| Topic | ADR |
| --- | --- |
| License, DCO, no CLA | [0029](0029-license-and-contribution-terms.md) |
| Hot path queue | [0003](0003-hot-path-queue-on-domain-tables.md) |
| Notification idempotency | [0006](0006-notification-delivery-semantics-and-idempotency-key.md) |
| Silence flow | [0008](0008-alert-group-state-machine-silence-snooze.md) |
| Sign-in in the first releases | [0030](0030-authentication-in-first-releases.md) |
| Database migrations | [0031](0031-database-migrations.md) |
| Alert source integrations | [0032](0032-alert-source-integration-model.md) |
| Minimum PostgreSQL version | [0001](0001-adr-process-and-baseline-versions.md) |
| Template and expression language | [0016](0016-expression-language-and-sandbox.md) |
| Message content and escaping | [0017](0017-message-rendering-and-escaping.md) |
| Telegram library | [0018](0018-chat-model-telegram-and-slack.md) |
| Terraform provider | [0025](0025-terraform-provider.md) |

## Planned ADRs from the architecture review

These are listed in the catalogue but not written yet. The proposed decision is a summary of the current plan and may change when the ADR is written.

| No. | Title | Proposed decision | Task | Milestone |
| --- | --- | --- | --- | --- |
| 0019 | Notification channel and provider interfaces | Channel and voice/SMS provider interfaces with a shared contract test | EXC-194, EXC-482 | M1a, M1c |
| 0021 | Outbound call policy (SSRF protection) | One shared client; internal ranges blocked by default | EXC-665 | M2 |
| 0022 | Self-monitoring and dead-man switch | Synthetic alert through the whole hot path every 30 seconds; heartbeat to an outside check | EXC-355 | M1b |
| 0023 | Incident model, timeline and workflow | Link table between incident and alert group; workflow actions run through River | EXC-601 | M2 |
| 0024 | OIDC, team RBAC and audit log | Permission checks in the service layer; audit written in the same transaction | EXC-700 | M3 |
| 0026 | Push relay and mobile app | Relay stores no content; ntfy as the fallback path | EXC-820 | M4 |
| 0027 | Read model for analytics and status page | Read-only, separate pool, optional read replica; static snapshot for the status page | EXC-851 | M5 |
| 0028 | Scaling thresholds and conditions for adding a broker | Decided by benchmark numbers; no broker by default | EXC-982 | M6 |

## Planned ADRs without a number

The plan names these decisions as ADRs but gives them no number. Each gets the next free number when it is written.

| Subject | Task | Milestone |
| --- | --- | --- |
| Record of the project owner's decisions Q1 to Q14 | EXC-001 | M0 |
| Push relay operating plan and go/no-go for M4 | EXC-800 | M4 |
| Mobile framework, after a one-week spike on real devices | EXC-801 | M4 |
| Source of SLI data for SLO and burn rate | EXC-915 | M6 |
| AI: pluggable provider, off by default, which data may be sent | EXC-930 | M6 |

## Milestone M0 exit criterion

M0 is not complete until ADRs 0002 to 0010, 0012, 0013 and 0020, the PostgreSQL failure model ADR ([0033](0033-postgresql-failure-model.md), EXC-099) and the authentication ADR ([0030](0030-authentication-in-first-releases.md), EXC-100) are accepted, and the write-load spike (EXC-091) has repeatable numbers with the payload size stated.

## Adding an ADR

1. Take the next free number. Do not reuse a number.
2. Name the file `NNNN-english-slug.md` and use the five sections: Status, Context, Decision, Consequences, Alternatives considered.
3. Open one pull request for it, as described in [CONTRIBUTING.md](../../CONTRIBUTING.md).
4. Add a row to this index in the same pull request.
