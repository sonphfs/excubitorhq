# Observability conventions

This page fixes how Excubitor (working name) names its metrics, which labels a metric may carry, which histogram buckets it uses and which fields every log line has. It is the conventions document of backlog task EXC-102. The hot path metrics listed here are the ones task EXC-267 implements on `/metrics` in milestone M1a.

> **Status: Proposed, 2026-12-24. Design phase.** The log format, the health endpoints and every metric of the section "Hot path metrics" exist (EXC-119, EXC-267). Nothing is measured. Every bucket and threshold on this page is a proposal. The latency and throughput figures quoted from other documents are design targets, not results.

Related documents: the service level indicators come from [implementation-analysis.md](implementation-analysis.md) section 6.7 and the non-functional requirements of [system-analysis.md](../system-analysis.md#non-functional-requirements). The queues are described in [ADR-0003](adr/0003-hot-path-queue-on-domain-tables.md), [ADR-0005](adr/0005-leaderless-timers-and-periodic-work.md) and [ADR-0006](adr/0006-notification-delivery-semantics-and-idempotency-key.md); table, column and enumeration names follow [schema v0](design/schema-v0.md). Task codes such as EXC-102 refer to the [backlog](backlog.md).

## Contents

- [Scope](#scope)
- [Where metrics are served](#where-metrics-are-served)
- [Metric names](#metric-names)
- [Allowed labels](#allowed-labels)
- [Histogram buckets](#histogram-buckets)
- [Service level indicators](#service-level-indicators)
- [Hot path metrics](#hot-path-metrics)
- [Logs](#logs)
- [How the conventions are enforced](#how-the-conventions-are-enforced)
- [Open points](#open-points)

## Scope

The conventions cover what the binary reports about itself: Prometheus metrics, structured logs and, later, traces. They do not cover collecting metrics, logs or traces from other systems, which is out of scope for the project (system-analysis.md, "Scope and principles for optimizing effort").

| Signal | Library | State in the plan |
| --- | --- | --- |
| Metrics | Prometheus `client_golang` (implementation-analysis.md, section 5) | Conventions in M0 (EXC-102); hot path metrics in M1a (EXC-267) |
| Logs | Go `log/slog` (EXC-119) | Conventions in M0 (EXC-102); logging in M0 (EXC-119) |
| Traces | OpenTelemetry, off by default (implementation-analysis.md, section 5) | No task in M0 or M1a defines span names; see [Open points](#open-points) |

The project sends no telemetry to anyone (commitment N22). Metrics and logs stay on the installation and go only where the operator sends them.

## Where metrics are served

- `/metrics` is served only on the internal listener. It is not reachable from the public listener that receives webhooks and serves the API (EXC-267, EXC-332, [threat-model.md](threat-model.md)).
- The profiles of Go (pprof) follow the same rule: the internal listener has them under `/debug/pprof/` (EXC-332). For example, `go tool pprof http://127.0.0.1:9464/debug/pprof/heap` shows what holds memory.
- The internal listener is set with `EXCUBITOR_INTERNAL_ADDRESS`. The default `127.0.0.1:9464` is reachable from the same machine only.
- `/metrics` needs no authentication on the internal listener. Protecting that listener is the operator's job: bind it to a private address or keep it inside the cluster network.
- Each process exposes its own `/metrics`. When roles are split into several processes, each one is scraped separately.
- A test proves that a request for `/metrics` on the public listener does not return the metrics (EXC-267, EXC-332).

The internal listener also serves two health endpoints:

| Endpoint | 200 | 503 |
| --- | --- | --- |
| `/healthz` | The process answers. A database that is away does not change this, because a restart would not help | Never |
| `/readyz` | Every role of the process does its work: it reaches the database, and `ingest` accepts alerts | At least one role does not. The answer names it. Also while the process stops |

`excubitor healthcheck` asks for `/readyz` on the same machine and exits with 0 or 1. The container image uses it as its health check, because it has no shell and no curl. Where a failed check restarts the container, use `excubitor healthcheck -live`, which asks for `/healthz`.

## Metric names

Names follow the Prometheus naming practices, with these rules.

1. Every metric of the project starts with the prefix `excubitor_`. The prefix follows the final project name, which is not decided yet (owner decision Q2).
2. The form is `excubitor_<subsystem>_<name>_<unit>`. The subsystem is one of the values in the table below.
3. Names are lowercase `snake_case` and use ASCII letters, digits and underscores only.
4. Units are base units and appear as a suffix: `_seconds`, `_bytes`. Milliseconds and megabytes are not used.
5. A counter ends in `_total`. A counter only goes up.
6. A gauge that counts things names the thing in the plural, without `_total`: `excubitor_inbox_pending_events`.
7. A histogram is named after what it observes and ends in its unit: `_duration_seconds`, `_delay_seconds`, `_lateness_seconds`.
8. A value that belongs in a label does not go in the name. `excubitor_channel_send_attempts_total{channel="telegram"}` is right; `excubitor_telegram_send_attempts_total` is wrong.
9. A metric that already exists is not renamed or re-labelled inside a PATCH release from beta onward, because operators build alert rules on the names. In preview and alpha a name may change in any release train, and the change is listed in the "Upgrading" section ([versioning.md](versioning.md)).
10. Every metric has a help text: one English sentence that says what is counted or measured and from which point to which point.

| Subsystem | Covers | Role that owns it |
| --- | --- | --- |
| `ingest` | Receiving webhooks and writing `alert_event` | `ingest` |
| `inbox` | Reading `alert_event` rows: normalize, dedup, group | `engine` |
| `timer` | The `alert_group_timer` table and its 1-second scan | `engine` |
| `outbox` | The `notification` table as a queue | `engine` writes, `notifier` reads |
| `notification` | Times measured across the whole hot path, per notification | `notifier` |
| `notifier` | Claiming rows, leases, skipped sends | `notifier` |
| `channel` | Calls to channel providers | `notifier` |
| `chat` | What people press and write in a chat | `api` |
| `break_glass` | The channel that reports an outage of PostgreSQL (EXC-356) | every process |
| `db` | Connection pools, one per role (EXC-196) | every role |
| `build` | Version information | every role |

The standard collectors of `client_golang` (`go_*` and `process_*`) are registered as they are and are exempt from the prefix rule.

The gauges of a queue (`_pending_events`, `_overdue_rows`, `_rows` and the ages) are read from the database when `/metrics` is asked. Two consequences:

- Every process with the role reports the same number, that of the whole installation. Take the maximum over the processes, not the sum.
- If the database does not answer within 2 seconds, these gauges are missing and the rest is there. An alert rule needs `absent()` next to the threshold.

## Allowed labels

A metric may carry only labels from this list, and only with the values the list gives. The list is closed: adding a label or a value is a change to this page and goes through review.

| Label | Allowed values | Used for |
| --- | --- | --- |
| `source` | The kind of integration endpoint: `generic`, `alertmanager`, `grafana`, and one value per preset shipped in the repository | Ingest |
| `code` | The HTTP status code the binary returned, as a number: for ingest `202`, `400`, `401`, `413`, `429`, `503` and any other code the handler can return | Ingest |
| `reason` | A fixed enumeration per metric, declared in code: for example `body_too_large`, `nested_too_deep`, `unauthenticated` for rejected requests; `not_firing`, `superseded` for skipped sends; `unknown_button`, `not_linked`, `no_permission` for refused presses | Ingest, notifier, chat |
| `result` | A fixed enumeration per metric, declared in code: for example `applied`, `unmappable` for inbox processing; `accepted`, `rate_limited`, `timeout`, `temporary_failure`, `permanent_failure` for channel sends | Inbox, channel |
| `kind` | The timer kinds of ADR-0005: `escalation_step`, `snooze_expiry`, `acknowledgement_expiry`, `silence_expiry`, `hold_end`, as in schema v0 | Timer |
| `state` | A queue or pool state: `pending`, `sending` for the outbox; `idle`, `in_use` for a pool | Outbox, db |
| `channel` | The channel type: `telegram`, `email` at M1a; `slack` and later `ntfy` at M1b; `voice`, `sms` at M1c | Outbox, notification, channel |
| `pool` | The role that owns the connection pool: `ingest`, `engine`, `notifier`, `api` | db |
| `version`, `go_version` | Build values, on `excubitor_build_info` only | build |

The following never appear as a label, on any metric:

- Any identifier of a row: organization, integration, alert group, alert event, escalation run, notification, user, team, schedule.
- The fingerprint, the alert labels or any other value taken from an alert payload. Whoever sends the alert controls these values (D18), so they would let an outside sender create time series without limit.
- Tokens, secrets, chat identifiers, phone numbers, email addresses, names of people.
- Error messages, URLs, paths with parameters, and the text of a provider response.
- Host names of providers or of outbound webhook targets.

The reason is cardinality: each distinct label value creates a time series, and a label with unbounded values makes memory use grow without limit. Per-row detail belongs in logs and in the database. Task EXC-433 stores the timestamps as columns so that every SLI can be recomputed from the database without a label per row.

A rule of thumb for review, proposed: one metric should not produce more than about 100 time series on an installation of capacity profile M. This figure is a proposal, not a measurement.

## Histogram buckets

All buckets below are proposals. None has been checked against a measured distribution; the first measurements come from the write-load spike (EXC-091) and from EXC-152 and EXC-267. One rule is fixed: every threshold that an SLI or a quality gate uses must be an exact bucket boundary, so that "the share of observations under the threshold" can be read without interpolation. Task EXC-433 depends on this: its command must match the histograms within one bucket.

| Bucket set | Boundaries, in seconds | Threshold it must contain | Used by |
| --- | --- | --- | --- |
| `fast` | `0.005, 0.01, 0.025, 0.05, 0.1, 0.2, 0.5, 1, 2.5, 5` | 0.2: ingest p99 under 200 ms (quality gate 8) | Ingest request duration, pool acquire duration |
| `hot_path` | `0.25, 0.5, 1, 2, 5, 10, 15, 30, 60, 90, 120, 300, 600` | 10: SLI 2. 60: SLI 4. 90: the 90-second criteria of M1a and M1b | First attempt delay, accepted delay, inbox processing delay |
| `lateness` | `0.1, 0.25, 0.5, 1, 2, 5, 10, 15, 30, 60, 300` | 2 and 15: the proposed timer targets of ADR-0005 (p99 under 2 seconds; under 15 seconds after a failover) | Timer lateness, timer scan duration |
| `provider` | `0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10, 30` | None yet; provider rate limits and latencies are unmeasured | Channel send duration |
| `batch` (a count, not seconds) | `1, 2, 5, 10, 25, 50, 100, 250, 500` | None | Rows per ingest commit (EXC-152) |

Rules for buckets:

- A metric uses one of the named sets. A new set is added to this table first.
- Buckets are classic fixed buckets. Native histograms are not used in this version.
- A bucket set is not changed inside a PATCH release from beta onward. A change is listed in the "Upgrading" section.
- Quantiles computed from buckets are estimates. A published p99 states the bucket set it came from, or is recomputed from the stored timestamps (EXC-433).

## Service level indicators

The five SLIs are decided in [implementation-analysis.md](implementation-analysis.md) section 6.7 ("Five SLIs, built into the binary"). The reference SLO document with their exact formulas is task EXC-430 in M1b (`docs/reliability/slo.md`, not written yet). This table says which metric carries each SLI. All targets are design targets until measured; SLIs 1 to 5 get measured values on the beta release candidate.

| SLI | Statement in the sources | Metric | Available from |
| --- | --- | --- | --- |
| 1. Ingest success | "ingest success" (implementation-analysis.md, section 6.7) | `excubitor_ingest_requests_total` by `code` | M1a (EXC-267) |
| 2. Time to first notification attempt | "time from `received_at` to the first notification attempt (99% under 10 seconds)"; system-analysis.md adds: p99 under 10 seconds, excluding the channel provider, measured to the request being sent to the provider, at a background load of 50 alerts per second | `excubitor_notification_first_attempt_delay_seconds` | M1a (EXC-267) |
| 3. Escalation step lateness | "escalation step lateness" | `excubitor_timer_lateness_seconds{kind="escalation_step"}` | M1a (EXC-267) |
| 4. Notification accepted | "notification accepted by at least one channel within 60 seconds" | `excubitor_notification_accepted_delay_seconds` | M1a (EXC-267) |
| 5. End-to-end canary | "the end-to-end canary every 30 seconds" | Canary metrics, reserved below | M1b (EXC-355) |

Notes on the definitions:

- SLI 1 has no formula in the sources yet. Proposed: the share of requests answered `202` among requests that passed authentication and the size limit. A `503` while PostgreSQL is down counts against it; a `429` and a `413` do not, because they are the limits working as designed (D19). EXC-430 decides.
- SLI 2 is observed once for each message that an alert causes: the pages of the first step, or the message of an alert without a policy. It runs from the `received_at` of the event that opened the group, or opened it again, to the moment the notifier hands the first request to the channel. It excludes the provider's own response time and the short pause, at most one second, that keeps this process below the rate limit of the provider. If the message has to go back to the outbox because of that limit, that was no attempt. A timer causes the later steps and the pages after a snooze or an acknowledgement, so SLI 3 covers them, not SLI 2. An email is a copy of a page, so SLI 2 and SLI 4 leave it out.
- SLI 4 is observed once for each person or chat that the first step pages, when the first of their accounts has accepted the page. A page that no provider ever accepts has no observation. Compare the count with that of SLI 2 to see such pages.
- A message that says that an alert is resolved, or that could not be read, belongs to neither.
- `received_at` is set on the ingest path, which does not run on engine ticks. [ADR-0012](adr/0012-time-source-and-simulated-time.md) (Proposed, EXC-097) gives its time source: the `Clock` reading at the moment the request body has been read, which is PostgreSQL time carried forward. The metrics here use whatever that ADR decides once it is accepted.
- Operators are paged on direct symptoms: the canary failed twice in a row, or the oldest notification is too old (implementation-analysis.md, section 6.7). Burn-rate alerts are not the paging signal. The gauges for "oldest row age" exist for that reason.

## Hot path metrics

This is the first table of hot path metrics. Task EXC-267 implemented every row, with a test that compares the names and labels on `/metrics` with this table. A change of a metric is made in the code and on this page in the same pull request.

### Ingest

| Metric | Type | Labels | What it measures | Bucket set |
| --- | --- | --- | --- | --- |
| `excubitor_ingest_requests_total` | counter | `source`, `code` | Webhook requests answered, by status code. A path that names no source is not here, only in `excubitor_ingest_rejected_total`. Carries SLI 1 | |
| `excubitor_ingest_request_duration_seconds` | histogram | `source` | Time from the start of the request to its answer, which includes the check of the token and the commit of `alert_event` (202 only after commit, EXC-152). The wait for the body is not in it: that is the time of the sender | `fast` |
| `excubitor_ingest_rejected_total` | counter | `reason` | Requests refused before a row was written, because of the request itself: `unknown_path`, `wrong_method`, `unauthenticated`, `address_rate`, `integration_rate`, `daily_quota`, `body_too_large`, `body_timeout`, `body_unreadable`, `nested_too_deep`. A 503 is not here. Text that is not JSON is not refused (A2). | |
| `excubitor_ingest_commit_batch_events` | histogram | none | `alert_event` rows written per commit by the micro-batch writer (EXC-152) | `batch` |

### Inbox

| Metric | Type | Labels | What it measures | Bucket set |
| --- | --- | --- | --- | --- |
| `excubitor_inbox_pending_events` | gauge | none | `alert_event` rows not yet processed by the engine | |
| `excubitor_inbox_oldest_pending_age_seconds` | gauge | none | Age of the oldest unprocessed `alert_event` row; 0 when the inbox is empty | |
| `excubitor_inbox_events_processed_total` | counter | `result` | Events the engine finished: `applied`, `unmappable` (stored but the payload could not be mapped, A2), as in `alert_event.outcome`. An event whose transaction fails is not finished: it stays in the inbox, and its age shows in the gauge above | |
| `excubitor_inbox_processing_delay_seconds` | histogram | none | Time from `received_at` to the end of the transaction that processed the event | `hot_path` |
| `excubitor_inbox_partition_missing` | gauge, 0 or 1 | none | 1 when `alert_event` has no partition for tomorrow, UTC. Ingest stops at midnight then ([ADR-0010](adr/0010-partitioning-and-retention-of-alert-event.md)) | |
| `excubitor_inbox_overdue_partitions` | gauge | none | Partitions past the retention time that could not be dropped, because of an unprocessed event or a lock | |

### Engine and timers

| Metric | Type | Labels | What it measures | Bucket set |
| --- | --- | --- | --- | --- |
| `excubitor_timer_scan_duration_seconds` | histogram | none | Duration of one scan of `alert_group_timer` (one per second per replica, ADR-0005), with the work of the timers that it executed | `lateness` |
| `excubitor_timer_fired_total` | counter | `kind` | Timers executed | |
| `excubitor_timer_lateness_seconds` | histogram | `kind` | `executed_at` minus `due_at` for each executed timer. `executed_at` is the start of the scan. With `kind="escalation_step"` it carries SLI 3 | `lateness` |
| `excubitor_timer_overdue_rows` | gauge | none | Timer rows whose `due_at` has passed and that are not yet executed | |
| `excubitor_timer_oldest_overdue_age_seconds` | gauge | none | How late the most overdue timer is; 0 when none is overdue. This is the direct signal for "a later escalation step never runs" | |

### Outbox and notifier

| Metric | Type | Labels | What it measures | Bucket set |
| --- | --- | --- | --- | --- |
| `excubitor_outbox_notifications_created_total` | counter | `channel` | `notification` rows created by the engine: pages, notices and messages without a policy | |
| `excubitor_outbox_rows` | gauge | `state` | `notification` rows in `pending` and in `sending` | |
| `excubitor_outbox_oldest_pending_age_seconds` | gauge | none | Age of the oldest `pending` notification since it was created, also while it waits for its next try; 0 when none. One of the two symptoms operators are paged on. It counts messages of every priority: pages go first, so in a storm it can grow while they arrive in time (EXC-358) | |
| `excubitor_notification_first_attempt_delay_seconds` | histogram | `channel` | SLI 2, as defined above | `hot_path` |
| `excubitor_notification_accepted_delay_seconds` | histogram | none | SLI 4, as defined above: time from `received_at` to the first acceptance by any channel | `hot_path` |
| `excubitor_notifier_lease_expired_total` | counter | none | `sending` rows claimed again because their lease expired (D34, ADR-0006). Each one is a possible duplicate send | |
| `excubitor_notifier_skipped_total` | counter | `reason` | Pages not sent after the check just before sending: `not_firing` (somebody has acknowledged, snoozed or resolved the group), `suppressed`, `superseded` (the group fires again, and a new run pages for it), `unlinked` (the person has unlinked the account or removed the address) | |

### Channels

| Metric | Type | Labels | What it measures | Bucket set |
| --- | --- | --- | --- | --- |
| `excubitor_channel_send_attempts_total` | counter | `channel`, `result` | Requests to a provider to send a new message, by outcome: `accepted`, `rate_limited`, `timeout`, `temporary_failure`, `permanent_failure`. The column `notification_attempt.outcome` of [schema v0](design/schema-v0.md) uses the same words. Changes of old messages are not here | |
| `excubitor_channel_send_duration_seconds` | histogram | `channel` | Duration of one such request, without the wait for the rate limit of this process | `provider` |
| `excubitor_channel_circuit_open` | gauge | `channel` | 1 while this process holds the messages of a provider back, because it has failed 5 times in a row; 0 otherwise. Each process has its own (EXC-359) | |

### Chat

| Metric | Type | Labels | What it measures | Bucket set |
| --- | --- | --- | --- | --- |
| `excubitor_chat_refused_actions_total` | counter | `reason` | Presses of a button that changed nothing, because of who pressed it or because the button is unknown (EXC-215) | |
| `excubitor_chat_lease_held` | gauge, 0 or 1 | none | 1 in the process that asks Telegram for updates (EXC-361). The sum over all processes is 1, or 0 for a few seconds while another one takes over. A process that takes updates through the webhook does not have it | |
| `excubitor_chat_slack_connected` | gauge, 0 or 1 | none | 1 in a process that has a Socket Mode connection to Slack (EXC-317). At 0 for minutes, presses of buttons in Slack do not reach this process. With requests over HTTP it does not exist | |

### Common to every role

| Metric | Type | Labels | What it measures | Bucket set |
| --- | --- | --- | --- | --- |
| `excubitor_build_info` | gauge, always 1 | `version`, `go_version` | The running build | |
| `excubitor_break_glass_configured` | gauge, 0 or 1 | none | 1 if the process can tell somebody that paging is down because PostgreSQL cannot be used (EXC-356) | |
| `excubitor_db_pool_connections` | gauge | `pool`, `state` | Connections of each role's pool (EXC-196) | |
| `excubitor_db_pool_acquire_duration_seconds` | histogram | `pool` | Time a caller has waited for a connection from the pool, also if it got none | `fast` |

### Reserved for later tasks

These metrics are required by other backlog tasks. Their names are reserved here so that the tasks follow the same conventions; they are not part of EXC-267.

| Proposed name | Task | Milestone |
| --- | --- | --- |
| `excubitor_channel_fallback_total` with `channel`: times a notification moved to a fallback channel; the label is the channel that failed. There is no fallback channel before personal notification rules exist | EXC-486, EXC-487 | M1c |
| `excubitor_canary_runs_total` with `result`, `excubitor_canary_last_success_timestamp_seconds` | EXC-355 (SLI 5) | M1b |
| `excubitor_deadman_configured` (0 or 1) | EXC-355: a missing dead-man configuration is visible as a metric | M1b |
| `excubitor_clock_skew_seconds` | EXC-544: process clock compared with PostgreSQL time | M1c |

## Logs

Logging uses the standard library package `log/slog` (EXC-119). The rules:

- One JSON object per line, written to standard error. Audit records go to standard output instead, always as JSON and whatever the log level is, with the message `audit` ([ADR-0030](adr/0030-authentication-in-first-releases.md)). A text format for local development is allowed behind a configuration option.
- The message (`msg`) is a constant English string in lowercase, without interpolated values. Values go into attributes, so that lines can be grouped by message.
- Attribute keys are lowercase `snake_case`.
- Identifiers are allowed in logs. This is where per-row detail goes, since it is forbidden as a metric label.

Fields on every line:

| Field | Content |
| --- | --- |
| `time` | UTC, RFC 3339 with at least millisecond precision. It is the process clock and is for diagnosis only; business time comes from the `Clock` interface ([ADR-0012](adr/0012-time-source-and-simulated-time.md)) |
| `level` | `DEBUG`, `INFO`, `WARN` or `ERROR` |
| `msg` | The constant message |
| `role` | The role that wrote the line: `ingest`, `engine`, `notifier` or `api`; `main` for process start and stop |
| `component` | The package or subsystem, using the subsystem names of this page where one applies |
| `version` | The build version, the same value as on `excubitor_build_info` |

Fields that are required whenever the value exists in the context:

| Field | When |
| --- | --- |
| `request_id` | Every line written while serving an HTTP request. The value is generated by the binary; an incoming header is not trusted as the identifier |
| `organization_id` | Every line that concerns a row owned by an organization |
| `integration_id` | Ingest and inbox lines |
| `alert_event_id` | Lines about one event |
| `alert_group_id` | Lines about one alert group, including timers and notifications |
| `escalation_run_id` | Lines about one escalation run |
| `notification_id` | Lines about one notification |
| `channel` | Lines about a send; same values as the `channel` label |
| `attempt` | The attempt number of a send |
| `timer_kind` | Lines about a timer; same values as the `kind` label |
| `duration_seconds` | Lines that report how long something took, as a decimal number of seconds |
| `error` | The error text, on `WARN` and `ERROR` lines that report a failure |
| `trace_id` | Only when tracing is turned on |

Levels:

| Level | Use |
| --- | --- |
| `ERROR` | Something failed and a person may need to act: a send failed permanently, a transaction failed after its retries |
| `WARN` | Something is wrong but handled, or needs attention later: a retry, a rate limit answer, an expired lease claimed again, a missing dead-man configuration (logged at startup and periodically, EXC-355) |
| `INFO` | State changes worth one line each: process start and stop, a role starting, a migration, one line per notification sent. Not one line per event received at high load |
| `DEBUG` | Detail for development. Off by default |

Never written to a log, at any level:

- Raw tokens and secrets. An integration or API token is logged only in its masked form (D16, EXC-153). The master key and provider credentials are never logged.
- The alert payload body and the rendered message text. They can hold personal data and are controlled by the sender.
- Phone numbers, email addresses, chat identifiers of people, and names. Internal identifiers are logged instead.
- The `Authorization` and `Cookie` headers, and the query string of a URL that carries a token.

A test backs the token rule: EXC-153 requires that logs and the database hold no raw token.

## How the conventions are enforced

EXC-102 requires that "a linter or a test rejects labels outside the list":

1. **One registry package.** All metrics are declared in one internal package; [ADR-0015](adr/0015-package-structure-and-dependency-rules.md) proposes `platform/obs` for metrics and logs. Lint (depguard) blocks the import of `client_golang` anywhere else.
2. **A test over the registry.** The test gathers every registered metric and fails when a name does not match the naming rules, when a label is not in the allowed list, when a histogram does not use a named bucket set, or when a help text is missing.
3. **Typed label values.** Values of `reason`, `result`, `kind`, `state`, `channel`, `pool` and `source` are constants of a Go type, not free strings, so a value from a payload cannot reach a label.
4. **A test against this page.** `TestMetricsAreTheDocumentedOnes` reads the tables of buckets and of hot path metrics above, and compares names, types, labels and buckets with `/metrics`. A metric that is only here, or only there, fails it.
5. **Logs.** A shared logger constructor adds the fields required on every line. The remaining rules get no linter for now: they are checked in review.

## Open points

- **Per-integration breakdown.** EXC-357 asks for a metric of rejected requests and a byte quota per integration. This page forbids `integration_id` as a label. Proposed and built: the metric has no such label, and the log line names the integration. What each one has used is in the table `ingest_usage`; the API does not show it yet. If operators need the breakdown as a metric, the label is added here with a stated upper bound.
- **Formula of SLI 1 and SLI 4.** The sources name the SLIs without formulas. The definitions above are proposals for EXC-430.
- **Traces.** OpenTelemetry is in the stack, off by default, and no task defines span names or attributes. Not part of this version.
- **Log destination and format option.** Standard error with JSON is a proposal; the sources say only "slog".
- **Buckets.** To be reviewed against the first measurements (EXC-091, EXC-152, EXC-267) and again before beta, when the names start to be kept stable.
- **Metric prefix.** Follows the project name (Q2).
- **Partitions.** [ADR-0010](adr/0010-partitioning-and-retention-of-alert-event.md) asks for a metric of how many future days have a partition; `excubitor_inbox_partition_missing` is a 0 or 1 gauge.
