# Excubitor: implementation analysis

Prepared on 2026-12-24 by the project's IT department: business analysis, solution architecture, development, QA, security, DevOps, SRE and project management.

**Status: design stage. No code exists yet.** Every date in this document is a target date computed from the backlog totals plus a stated buffer. None is a commitment. "Excubitor" is a working name; the GitHub organization and repository are written as `<org>/<repo>` until they are chosen. Maintainers: (to be added).

This report explains what has to change in the design, which technology was chosen, what each role must do, and what the work costs. It does not repeat the task list or the schedule tables:

- Dates, exit criteria and the change log for dates: [ROADMAP.md](../ROADMAP.md).
- The task list behind each milestone: [backlog.md](backlog.md).
- How the criticality score is measured, and the plan per signal: [openssf.md](openssf.md).
- Architecture decision records, all with status Proposed except the license (ADR-0029, Accepted): [adr/README.md](adr/README.md).
- Threat model, baseline version: [threat-model.md](threat-model.md).
- The original design this report reviews: [system-analysis.md](../system-analysis.md).
- Requirement codes (A1 to F8, N1 to N7): [requirements-and-differentiators.md](../requirements-and-differentiators.md).
- The case for the project: [why-excubitor.md](../why-excubitor.md).

## Contents

1. [Executive summary](#1-executive-summary)
2. [Urgent need and priority user segments](#2-urgent-need-and-priority-user-segments)
3. [Feature analysis and MoSCoW by release](#3-feature-analysis-and-moscow-by-release)
4. [Mandatory design corrections](#4-mandatory-design-corrections)
5. [Technology choices](#5-technology-choices)
6. [Preparation and delivery work by role](#6-preparation-and-delivery-work-by-role)
7. [Estimates and staffing](#7-estimates-and-staffing)
8. [Risks](#8-risks)
9. [Decisions needed from the project owner](#9-decisions-needed-from-the-project-owner)
10. [Sources and unverified points](#10-sources-and-unverified-points)

## 1. Executive summary

The direction of the original design holds: one Go binary, PostgreSQL as the only required dependency, write first and process afterwards. The schedule and several reliability claims do not hold. The review found 35 design defects, added 18 requirements, and replaced the original estimate of 10 to 12 weeks for the paging core with a bottom-up backlog of 535.5 person-days for milestones M0 and M1.

Five findings matter most.

- **One engineer cannot meet the Opsgenie shutdown on 2027-04-05.** From the start date 2027-01-04 to 2027-04-02 there are 60 working days (after 5 assumed Lunar New Year days). M0 alone needs 129.5 person-days and contains no paging feature. The project does not commit to a replacement before that date, under any staffing scenario.
- **What can ship before the deadline is a standalone tool that saves Opsgenie data.** The raw capture tool (v0.1.0) has a target date of 2027-03-03 and a no-later-than date of 2027-03-11. The conversion step to a neutral JSON format (v0.1.1) has a target date of 2027-03-30. Conversion runs offline on captured files, so it remains useful after the deadline.
- **With one engineer, the alpha has a target date of 2028-08-15 and the beta 2029-10-09.** Confidence is low. With two engineers the target dates are 2028-02-01 and 2028-10-10; with three, 2027-11-23 and 2028-06-06. The two- and three-engineer columns assume the extra people start on 2027-04-05. Nobody has been hired.
- **The paging core must be redesigned around correctness before code is written.** The original idempotency key drops pages on the second loop of an escalation policy. The original silence flow leaves nothing to page when a silence expires. Phase 1 had a web UI and an API but no login. Section 4 lists all 35 corrections.
- **An OpenSSF criticality score of 0.4 is a goal. It has not been reached and may not be.** The project has no public repository and no score. A single engineer working alone is capped at 0.32 by the way the current tool scores. With the baseline staffing, the plan sets no date for 0.4. The conditional target is the end of Q1/2029, and it requires two full-time engineers, at least two maintainers, and a community that forms as assumed.

Fixed decisions that the rest of this report applies:

| Topic | Decision |
| --- | --- |
| License | Apache-2.0 for all code. Documentation under CC BY 4.0. Contributions under DCO 1.1, no CLA. No commercial directory. SSO, RBAC, audit log and Terraform always stay in the open-source edition |
| Baseline staffing | 1 full-time engineer from 2027-01-04. Community contributions are not counted in any estimate. Every schedule also shows 2 and 3 engineers |
| Dates | Each milestone has a target date, a no-later-than date, verifiable exit criteria and a confidence level |
| Vulnerability reports | GitHub Private Vulnerability Reporting |
| Criticality score | 0.4 is a goal, measured and published by the project itself every month |

## 2. Urgent need and priority user segments

### Why now

Two events put many teams in the position of re-evaluating their on-call tooling at the same time. Both are described, with sources, in [why-excubitor.md](../why-excubitor.md): Grafana OnCall OSS was archived, and Opsgenie shuts down on 2027-04-05.

The original documents use the Opsgenie date as the main reason for urgency. That argument has to be rewritten. The documents say "about 15 weeks"; from the start date to the deadline there are 13 weeks and 60 working days. A team also cannot cut over on the shutdown day: BA estimates it needs 2 to 4 weeks of parallel running. No staffing scenario up to three engineers produces a usable release before the deadline. Keeping the old message would be a public promise the project is certain to break at its first milestone.

### Segments, in priority order

BA ranked the segments by urgency multiplied by fit. Segment sizes have no data yet; the design-partner task records how many teams were approached and how many agreed, and the ranking is revisited after four weeks.

| Rank | Segment | Why it fits | What limits it |
| --- | --- | --- | --- |
| 1 | Teams running Grafana OnCall OSS | They already self-host. Their configuration model (integration, route, escalation chain, schedule) is close to this design. There is no hard deadline, and the self-hosted API keeps working, so an importer never expires | They need a wake-up channel (voice or ntfy), which arrives at beta and M1c |
| 2 | Teams that work in Telegram | No existing product serves two-way Telegram on-call. Their current tooling is often a one-way Alertmanager bot plus a spreadsheet, so a small release already replaces it. They are the easiest design partners to find | Size of the segment is unknown |
| 3 | Teams leaving Opsgenie | Most urgent | Hardest to convert: they are SaaS customers, most have never self-hosted, the vendor offers a default migration path, and their main wake-up channel is a mobile app, which this project does not have until M4 |

### What the project offers each segment

- **Opsgenie users, before the deadline:** a tool that captures users, teams, schedules, escalation policies, integrations and the "who was on call when" history, without installing a server. A migration page, published by 2027-01-15, also explains how to save the data without the tool. After 2027-04-05 the data can no longer be captured.
- **Opsgenie users, after the deadline:** a place to land later, for those who saved their configuration. The importer from the neutral JSON format is a Should at beta and does not block it.
- **Grafana OnCall OSS users:** the main migration target of M1. The Grafana OnCall importer is a Must at beta.
- **Telegram teams:** the design partners for the alpha, which supports Telegram and email only.

## 3. Feature analysis and MoSCoW by release

### What changed in the requirement set

The requirement codes A1 to F8 and N1 to N7 are unchanged. The set now has 49 original requirements plus 18 new ones (N8 to N25). The original labels P0, P1 and P2 were assigned per module and contradicted the phases (OIDC was P0 but scheduled for phase 3), so they are replaced by MoSCoW per release. Fifteen original requirements had no acceptance criteria, including five in phase 1 (A1, B1, B6, B9, F1); writing them is an M0 task.

Phase 1 of the original design lacked things a real team needs on day one. The new requirements fill those gaps:

| Code | Requirement | Raised by | First release |
| --- | --- | --- | --- |
| N8 | Local accounts, sessions, API tokens; deny-by-default authorization with 2 roles | BA, Dev, Security | M1a; token scopes and expiry at M1b |
| N9 | Verified linking of chat accounts; every chat action checks identity and permission | BA, Architecture, Security | M1a (Telegram), M1b (Slack) |
| N10 | Self-monitoring: a canary through the whole hot path every 30 seconds, a dead-man ping to an external check, `/metrics` | BA, SRE, Architecture | M1a (`/metrics`), M1b |
| N11 | A test-page command and a log of every send attempt | BA | M1a (command), M1c (web) |
| N12 | Upgrade, backup and restore: a `migrate` command, expand/contract rules, automated upgrade tests, a restore drill | BA, DevOps, QA | M1a (command), M1b |
| N13 | Behavior when PostgreSQL is down: 503, a break-glass channel, storm protection after an outage, `--after-restore` | SRE | M1b |
| N14 | A single outbound HTTP client that blocks SSRF | Security, Architecture | M1b |
| N15 | Ingest limits: body size, JSON depth, rate, trusted proxies | Security, SRE | M1a (body size), M1b |
| N16 | Secret and token handling: envelope encryption, hashed tokens, header transport, rotation, log masking | Security, Architecture | M1a |
| N17 | Per-channel message rendering and escaping; no raw markup from users | Security, Architecture | M1a |
| N18 | Immutable logs: `oncall_shift_log` and an alert group event log | Architecture | M1a |
| N19 | A signed fallback acknowledge link in every notification | SRE, Security | M1c (ntfy uses it at M1b) |
| N20 | Deployment profiles (Single, HA; S, M, L), reference SLOs, 5 SLIs built into the binary | SRE | M1b |
| N21 | Releases: a two-week train; artifacts signed with keyless cosign, SBOM, provenance; SLSA Build L2 claimed | DevOps, Security | M0 |
| N22 | No telemetry; no outbound request unless the installer configured one | BA, Security | M0 (commitment), M1b (network test) |
| N23 | The standalone Opsgenie tool: raw capture (v0.1.0), conversion to neutral JSON (v0.1.1) | BA, PM, QA | M0 |
| N24 | Declarative configuration in YAML and an `apply` command | BA | M1a |
| N25 | Audit writes from beta: append-only table, database role without UPDATE or DELETE | Security | M1b |

### How M1 is split

M1 is split into three milestones so that "it runs", "it passed the quality gates" and "it is feature complete" are separate claims, each with its own exit criteria.

| Milestone | Version and label | What the label means |
| --- | --- | --- |
| M1a Alpha | v0.2.0, pre-release | Run it in parallel for evaluation. Not for use as the only paging tool |
| M1b Beta | v0.3.0, pre-release | Run it alongside your existing tool. Not yet recommended as the only paging tool |
| M1c Full paging core | v0.4.0, stable 0.x | Usable in production on the Single profile, with a dead-man check and an independent fallback channel. It does not promise the HA profile's SLO, a stable API or rolling upgrades |

The word "production" is used only from v0.4.0, and only once an independent review by a second person is complete. v1.0.0 comes no earlier than M3.

### MoSCoW by release

The table lists what each release adds. An item in parentheses is a narrowed scope. Two requirements are a Must at every release and are not repeated in the rows: N21 (signed releases) from M0, and N3 (Slack and Telegram parity) from beta.

| Release | Must | Should | Could |
| --- | --- | --- | --- |
| M0 Foundation (v0.1.x, preview) | F1 (skeleton), F2, N6, N21, N22 (commitment), N23 | | |
| M1a Alpha (v0.2.0) | A1, A2, A3 (dedup), B1 (minimal), B2 (one layer), B3 (override), B4, B5 (default route per integration), B6 (Telegram, email), F1 (subset), F5 (2 roles), N8, N9 (Telegram), N11 (command), N15 (body limit), N16, N17, N18, N24 | N10 (`/metrics`), N12 (`migrate` command) | |
| M1b Beta (v0.3.0) | A3 (grouping), A4, B1, B2 (multiple layers), B5 (full routing), B6 (Slack), F1, F6 (writes, N25), N2 (Grafana OnCall importer), N3, N4 (ntfy), N8 (scopes, expiry), N9 (Slack), N10, N12, N13, N14, N15, N17 (Slack), N20 (S, M), N22 (network test) | B7, N2 (Opsgenie JSON importer), N7 (specification) | N4 (Gotify) |
| M1c Full paging core (v0.4.0) | A5, B3 (shift swap), B7, B8 (voice), F4 (login, linked by `iss` and `sub`), N5, N7, N11 (web), N17 (voice), N20 (measured numbers) | B8 (SMS), B9, N1, N19 | A6, F3 |
| M2 Incident coordination (v0.5.0) | A6, C1 to C3, C5 (engine), F3 | B9, C4, C5 (remaining actions), N1, N19 | C6, F8 |
| M3 Platform (v0.6.0) | C5, F4 (group mapping), F5 (4 roles), F6 (full), F7 | F8, N5 (second provider) | A7, B10, C6 |
| M4 Mobile | B11 | | A7, B10 |
| M5 Learning | C7, D1, D2 (GitHub), D3 | D2 (Jira) | D2 (Linear), D4 |
| M6 Extensions | | D5 | A8, E1 to E3 |

Changes that are easy to miss:

- **Alpha has no Slack.** N3 (Slack and Telegram parity) becomes an exit criterion from beta, checked by one abstract ChatOps test suite that runs on both adapters.
- **Alpha has no web UI.** Configuration is the API plus `apply` from YAML. The configuration web UI arrives at M1c.
- **Beta must have one channel that breaks through silent mode.** ntfy is a Must at beta; voice calls are a Must at M1c. Acknowledging by SMS reply is only a Could, because it needs a per-notification code and is still weak.
- **OIDC login moves forward from phase 3 to M1c**, because the web UI for a whole team arrives there. Accounts are linked by (`iss`, `sub`), never by email.
- **The Terraform provider (F7) is hand-written, lives in its own repository, and is a Must at M3.**
- **The Helm chart moves from phase 1 to M2.** NATS JetStream is removed from the published roadmap.
- **M3 comes before M4.** M4 starts only when there are at least 2 maintainers and a named owner for the Apple and Google accounts and the push relay.

## 4. Mandatory design corrections

Each row is a defect in [system-analysis.md](../system-analysis.md). The fixes are decided. Twelve of the matching architecture decision records (ADRs) are drafted in [adr/](adr/README.md) with status Proposed; the rest are written, and all are accepted or rejected, in M0 and later. Correcting the wording of the project documents is a separate M0 task (EXC-031); this report does not edit those files.

### Paging correctness

| # | Problem in the original design | Consequence | Fix | Found by |
| --- | --- | --- | --- | --- |
| D3 | The silence flow stops at step 5, before the alert group is created | Nothing is left to page when the silence expires, which requirement A4 demands | Always create the alert group. "Suppressed" is a flag on the group, evaluated when a notification is created. A timer fires at expiry | Architecture, Dev |
| D4 | The idempotency key has 4 parts (group, step, person, channel) | The unique constraint blocks the second loop of an escalation policy: a missed page | A 7-part key: alert group, escalation run, loop number, step, person, channel, position in the personal rule. States `pending`, `sending`, `sent` or `failed`. Re-check that the group is still firing just before sending | Architecture |
| D5 | "Never sends duplicates", stated without conditions | Not achievable: a process that dies between calling the provider and recording the result will send again | New commitment: created exactly once, delivered at least once. Steady state with 2 replicas: 0 duplicates. On a crash: 0 lost, and duplicates never exceed the requests in flight. Measured and published | Architecture, QA |
| D6 | Dedup checks for an open group and then creates one | Two workers create two groups for one fingerprint; firing and resolved can be processed out of order | A partial unique index on (`organization_id`, `integration_id`, `fingerprint`) for unresolved groups, with `INSERT ... ON CONFLICT`. The inbox is processed in arrival order per integration | Architecture, Dev |
| D9 | One River job per event on the hot path | 500 jobs per second, constant dead tuples, and state duplicated between the job and the notification row | Domain tables are the queues: `alert_event` is the inbox, `alert_group_timer` the timer, `notification` the outbox. Rows are claimed with `FOR UPDATE SKIP LOCKED`. River handles background work only | Architecture |
| D10 | Escalation timing and leader election use two mechanisms, neither chosen; session locks break behind PgBouncer | A stuck leader holds its lock; step 2 may never run | No leader is needed for correctness. A timer table is scanned every second. Periodic work uses `pg_try_advisory_xact_lock` per tick. The Telegram consumer holds a lease in the database | Architecture, Dev, SRE, QA |
| D11 | "Store and compute in UTC" for schedules; the `rrule-go` library is no longer maintained | Shifts drift by an hour after each daylight-saving change: the wrong person is paged | Rules are stored in local time with an IANA time zone; instants are stored in UTC. The recurrence logic is written in-house (DAILY, WEEKLY, INTERVAL, BYDAY). A nonexistent local time moves to the next valid instant; a repeated time takes the first occurrence. `time/tzdata` is embedded | Dev, QA, Architecture, stack research |
| D12 | "Schedules store rules, not shifts" | Editing a rule rewrites history; alert MTTA cannot be derived from the incident timeline | Add an append-only `oncall_shift_log` and an alert group event log | Architecture |
| D34 | A notification row can stay in `sending` when the notifier dies mid-send | The page is never delivered | A time-limited lease on `sending`; an expired row is claimed again. Exit criterion: kill the notifier mid-send and the page still arrives within 90 seconds | SRE, Architecture |
| D35 | A person with no verified contact method still counts as paged | A step is silently wasted | A step that targets a person with no usable channel moves to the next step immediately and reports to the team channel | SRE |

### Reliability and operations

| # | Problem in the original design | Consequence | Fix | Found by |
| --- | --- | --- | --- | --- |
| D7 | "Migrations run at startup" together with "2 replicas" and "99.95%" | Replicas race to migrate; an old replica runs on a new schema; DDL locks `alert_event` and blocks ingest during an upgrade | A separate `migrate` command, an advisory lock for migrations, a short `lock_timeout`, expand/contract rules. Binary N-1 must run correctly on schema N. The binary refuses to start on a schema that is too new or too old. Automatic migration only for the single-process install | DevOps, QA, Dev |
| D8 | An RPO under 1 minute contradicts "never loses an alert" | An alert that received 202 can be lost on failover with an asynchronous standby | A conditional commitment: nothing is lost as long as PostgreSQL does not lose committed data. The HA profile recommends one synchronous standby (RPO 0). The Single profile's RPO follows the WAL archive interval. Ingest never returns 202 before commit | SRE |
| D13 | `alert_event` has no partitioning; 90-day retention uses `DELETE` | Table bloat and rising latency | Daily partitions from the first migration, created 7 days ahead, removed by dropping the partition. No foreign keys point at the table. A repeated alert with identical content stores only a hash | Architecture, Dev, SRE |
| D14 | LISTEN/NOTIFY, connection pools and PgBouncer are not accounted for | One heavy query starves paging; the design fails behind a pooler | NOTIFY is only a hint, with a 1-second fallback poll. Each role has its own pool and `statement_timeout`. Proposed budget: 24 connections per replica, to be tuned by benchmark | Architecture, SRE |
| D20 | The self-monitoring heartbeat only proves the process is alive | It keeps beating while a worker is stuck | A canary: a synthetic alert every 30 seconds travels the whole hot path, and its last step calls an external check URL. A missing dead-man configuration warns in four places that need no web UI. The external check must alert through a channel that does not pass through this system | SRE, BA |
| D21 | No description of behavior when PostgreSQL is down, recovers, or is restored from backup | Silent failure, then a storm of stale pages | 503 with `Retry-After: 5`; a statically configured break-glass channel that reports after 60 seconds; overdue steps are merged; `--after-restore` quarantines work older than 15 minutes | SRE |
| D22 | A single availability figure of 99.95%; no SLI for on-time escalation | Availability is really bounded by PostgreSQL; the worst failure (step 2 never runs) is unmeasured | Two profiles, Single and HA; 5 SLIs; the timestamps are stored as columns so results can be recomputed | SRE |
| D23 | "1 vCPU, 512 MB" and "500 alerts per second" cannot both hold; unclear whether PostgreSQL is included | The first differentiator does not stand | Three capacity profiles S, M and L, published separately. Proposed: 512 MB applies to the binary on profile S. No figure becomes a commitment before the N7 benchmark | Architecture, SRE, DevOps, Dev, QA |
| D26 | NATS JetStream promised as a scaling path | Breaks the "one dependency" promise without evidence | Removed from the published roadmap. A broker is considered only if N7 shows a shortfall after roles and PostgreSQL have been split | Architecture |
| D27 | "Each phase ships a release usable in production" | An overclaim at every release | Replaced by maturity labels. Milestones are separated from releases | PM, Dev, QA, SRE |
| D29 | "One Docker Compose command" ignores the encryption key and default passwords | A silently generated key is lost with the volume; a default password ships | Two commands: `init`, then `up`. No default password, and the PostgreSQL port is not exposed | DevOps, Security |

### Security

| # | Problem in the original design | Consequence | Fix | Found by |
| --- | --- | --- | --- | --- |
| D1 | Phase 1 has a web UI and an API but no login; OIDC, RBAC and audit are in phase 3 | A system that holds chat and telephony tokens is open to anyone on the network; adding authorization later breeds IDOR bugs | N8: an initial admin created by CLI or one-time code, argon2id, cookie sessions, API tokens. Deny-by-default middleware with 2 roles. Token scopes, expiry and audit writes from beta | BA, Dev, Security |
| D2 | No way to link a chat account to a user | Anyone in the group can press acknowledge | N9: linking by one-time code or deep link. Every callback checks that `from.id` is linked and authorized. `callback_data` carries only an opaque 16-byte token | BA, Dev, Architecture, Security |
| D15 | The Telegram model misses real constraints: 64-byte `callback_data`, a single `getUpdates` consumer, no private message before Start, rate limits | Two replicas fail on long polling; pages are delayed in a storm | Long polling is the default, with a lease; webhook is optional and requires `secret_token`. A send queue per chat honors `retry_after`. Slack defaults to Socket Mode | Architecture, Dev |
| D16 | Tokens sit in URL paths and are stored readable; "secrets are encrypted" does not say where the key is | Tokens leak into proxy logs; anyone who reads them can inject or resolve alerts | 256-bit tokens with a type prefix, stored as SHA-256, accepted in a header, with the URL form kept for sources that cannot set headers. Rotation with overlap, masked in logs. Readable secrets use AES-256-GCM with a master key outside the database; no key, no start. `init` generates `.env` | Security, Architecture |
| D17 | SSRF is possible in at least 8 places and the design never mentions it | An attacker reaches internal and metadata addresses | One outbound HTTP client: IP checked at connect time, loopback, link-local and metadata always blocked, private ranges blocked by default and opened only in a configuration file, no redirects | Security, Architecture |
| D18 | "CEL is safe" holds only with budgets; its output is controlled by whoever sends the alert | Expensive expressions on the hot path; fake mentions and phishing links in pages | Limits on cost, size, depth and output; type-check on save; no functions with I/O. Messages are rendered by per-channel functions that escape. Users write no raw markup. `@channel` and `@here` are neutralized | Security, Architecture |
| D19 | The public endpoint "writes first, returns 202" with no limits | A storage denial-of-service surface | 1 MiB body limit (configurable), JSON depth limit, token bucket per IP before authentication and per integration after, a trusted-proxy list; 413 and 429 with `Retry-After` | Security, SRE |
| D24 | "Multi-tenancy later needs no migration" | An overstatement; `organization_id` alone does not isolate | One organization per installation until 1.0. `organization_id` in every unique key and composite foreign key. CI blocks queries without the filter | Architecture, Security |
| D30 | The status page shares an origin with the admin UI and depends on the hot path and PostgreSQL | XSS on a public page can reach an admin session; the page dies during the outage it should report | A separate listener and origin, no admin cookie, two-step subscription. The page is served from a static snapshot | Security, SRE |
| D33 | OIDC login links accounts by email | Account takeover through an identity provider that lets users set an email | Link by (`iss`, `sub`), never automatically by email. Discovery and JWKS go through the SSRF-safe client. A negative test suite | Security |

### Scope, API and data model

| # | Problem in the original design | Consequence | Fix | Found by |
| --- | --- | --- | --- | --- |
| D25 | "Generate the Terraform provider and CLI from one spec"; OpenAPI 3.1 is only partly supported by the generator | The effort saving is overstated | The provider and CLI are hand-written and call a Go client generated from the spec. The spec is limited to the subset the generator handles correctly, with the generator version pinned. Compatibility endpoints sit outside the spec and have golden tests | Stack research, Architecture, Dev |
| D28 | The data model is missing tables | Core flows cannot be implemented | Add: timer, escalation run, verified `contact_method`, `chat_identity`, the link between incident and alert group, `idempotency_key` | Architecture |
| D31 | The timing argument: "about 15 weeks" to the Opsgenie deadline | A public promise that will be missed | 13 weeks and 60 working days from the start date. Repositioned: a tool to save data before the deadline, and a later landing place | BA, PM |
| D32 | Priority labels per module contradict the phases; 15 requirements lack acceptance criteria | Nobody can tell what a release must contain | MoSCoW per release. Acceptance criteria added for A1, B1, B6, B9 and F1 | BA |

## 5. Technology choices

The stack research checked every component on 2026-12-24 against its repository, release feed or official documentation. Its changes are all accepted. Architecture rejected none of them and narrowed one: River stays, but only for background work (see D9). The "version" column is the latest stable release found on that date; versions are pinned in the repository and updated by Dependabot.

| Component | Choice | Version on 2026-12-24 | Why | Change from the original design | Source |
| --- | --- | --- | --- | --- | --- |
| Language | Go 1.27 toolchain; `go.mod` declares `go 1.26` | go1.27.5 | Several dependencies already require Go 1.26 | The original named no version | [go.dev](https://go.dev/doc/devel/release) |
| Database | PostgreSQL, minimum 16; CI matrix 16, 17, 18, 19 | 19.0; 16.16 | PostgreSQL 15 leaves support on 2027-11-11. River only tests the three latest majors, so the project tests 16 itself | Was "15 or later" | [postgresql.org](https://www.postgresql.org/support/versioning/) |
| Driver and queries | pgx v5 and sqlc; dynamic filters written by hand | pgx v5.13.0; sqlc v1.31.1 | No ORM; River and sqlc both build on pgx | Unchanged | [pgx](https://github.com/jackc/pgx), [sqlc](https://github.com/sqlc-dev/sqlc) |
| Hot-path queue | Domain tables (`alert_event`, `alert_group_timer`, `notification`) claimed with `FOR UPDATE SKIP LOCKED` | Not applicable | One source of truth for send state; no job per event | Was River for everything | Architecture review, D9 |
| Background jobs | River, behind an interface, no Pro features | v0.51.3 | Transactional enqueue and periodic jobs exist today; River is not yet 1.0, so its scope is kept small | Scope narrowed | [River](https://github.com/riverqueue/river) |
| HTTP router | chi | v5.5.0 | Low risk, maintained | Unchanged | [chi](https://github.com/go-chi/chi) |
| API contract | OpenAPI 3.1, limited to the subset the generator handles; oapi-codegen strict server, version pinned | oapi-codegen v2.9.0 | The generator's 3.1 support is described as initial, and its generated code will change in the next release | Subset and pinning added | [oapi-codegen](https://github.com/oapi-codegen/oapi-codegen) |
| Expression language | CEL through `cel.dev/cel-go`, for payload mapping and routing | v0.33.5 | Not Turing-complete, type-checked on save, has a cost budget. `github.com/google/cel-go` is now a read-only compatibility repository | Import path changed; CEL confirmed over Go templates | [cel-go](https://github.com/cel-expr/cel-go) |
| Schedule recurrence | Written in-house: DAILY, WEEKLY, INTERVAL, BYDAY in local time. An RRULE library only for iCal import and export, behind an interface | Not applicable | `teambition/rrule-go` had its last commit on 2023-04-01 and has unmerged daylight-saving fixes | Replaces `rrule-go` | [rrule-go](https://github.com/teambition/rrule-go) |
| Migrations | goose embedded in the binary, plus `rivermigrate` for River's tables | goose v3.30.2 | Usable as a Go library; no "dirty" state to repair by hand | New; the original named no tool | [goose](https://github.com/pressly/goose) |
| Telegram | `go-telegram/bot` | v1.32.0 | Bot API 10.5, no external dependencies, forum topics and inline keyboards | New; the original named no library | [go-telegram/bot](https://github.com/go-telegram/bot) |
| Slack | `slack-go/slack`, version pinned; Socket Mode by default | v0.36.0 | Slack has no official Go SDK; this community library is maintained but still 0.x | Unchanged | [slack-go](https://github.com/slack-go/slack) |
| SMS and voice | A `VoiceSMSProvider` interface; Twilio called over REST (two endpoints) | Not applicable | Meets N5 and avoids a large generated SDK | Was the Twilio Go SDK | Architecture review |
| OIDC | `coreos/go-oidc` | v3.22.0 | Relying-party only, which is all that is needed | Unchanged | [go-oidc](https://github.com/coreos/go-oidc) |
| Metrics and tracing | Prometheus `client_golang`; OpenTelemetry off by default | v1.25.0; v1.48.0 | Low risk | Unchanged | [client_golang](https://github.com/prometheus/client_golang), [OpenTelemetry Go](https://github.com/open-telemetry/opentelemetry-go) |
| Web | React, Vite, TanStack Query, shadcn/ui; built in CI and embedded in the binary | React 19.3.1; Vite 8.4.5 | One binary; no committed JavaScript bundle | Unchanged. The TypeScript client generator is not yet evaluated | [React](https://github.com/react/react), [Vite](https://github.com/vitejs/vite) |
| Terraform provider | Hand-written on `terraform-plugin-framework`, own repository, released for Terraform and OpenTofu | framework v1.19.0 | HashiCorp's OpenAPI code generator is a tech preview marked not for production use; its last release was 2024-01-19 | Was "generated from the spec" | [framework](https://github.com/hashicorp/terraform-plugin-framework), [codegen](https://github.com/hashicorp/terraform-plugin-codegen-openapi) |
| Build and release | GoReleaser, Docker buildx, keyless cosign, GitHub artifact attestation, SPDX SBOM | GoReleaser v2.20.7; cosign v3.1.7; buildx v0.39.1 | One tool chain for binaries, images, SBOM and signing. `slsa-github-generator` is archived | New; the original had no release chain | [GoReleaser](https://github.com/goreleaser/goreleaser), [cosign](https://github.com/sigstore/cosign), [attest-build-provenance](https://github.com/actions/attest-build-provenance) |
| Helm chart | `apiVersion: v2`, tested on Helm 3 and Helm 4; delivered at M2 | Helm v4.3.3; v3.22.2 | Helm 4 has been out since 2025-11-12; Helm 3 still gets patches | Moved from phase 1 to M2 | [Helm](https://github.com/helm/helm) |
| Mobile | Flutter, confirmed only after a 1-week spike on real devices at the start of M4 | Flutter 3.50.4 | Its notification library is maintained and documents critical alerts on iOS and full-screen intent on Android. Notifee, on the React Native side, was archived on 2026-04-07 | Kept, with a spike added | [Flutter](https://github.com/flutter/flutter), [Notifee](https://github.com/invertase/notifee) |
| Vector search | pgvector, optional | v1.0.0 | It is an extension that managed PostgreSQL services may not offer; feature E2 must switch off cleanly without it | Made optional | [pgvector](https://github.com/pgvector/pgvector) |
| License | Apache-2.0, DCO 1.1, CC BY 4.0 for documentation | Not applicable | No dependency conflicts with Apache-2.0. River is MPL-2.0, a file-level copyleft that is compatible when used unmodified as a library | Was undecided between Apache-2.0 and AGPL-3.0 | [LICENSE](../LICENSE), [CONTRIBUTING.md](../CONTRIBUTING.md) |

The cost of Apache-2.0 is stated openly: it does not stop another party from offering the software as a hosted service. The remaining protections are the trademark policy and the pace of development. Combined with DCO and no CLA, it also makes a later license change close to impossible, which is what makes the "no locked features" commitment credible.

## 6. Preparation and delivery work by role

Each role reviewed the design independently and estimated its own work. One person will carry all eight roles under the baseline staffing; the roles describe kinds of work, not head count. The preparation milestone M0 has 12 epics and 129.5 person-days. Its first two checkpoints are M0a (repository foundation and signing chain, target date 2027-02-18, no release) and M0x (the Opsgenie raw capture tool, v0.1.0).

| M0 epic | Person-days | Tasks |
| --- | ---: | ---: |
| E0.1 Decisions, governance, continuity | 8 | 11 |
| E0.2 Public repository, license, community files | 10.5 | 10 |
| E0.3 Minimal English documentation and launch announcement (to be re-scoped, see Q3) | 5.5 | 5 |
| E0.4 Requirement baseline and backlog | 8.5 | 6 |
| E0.5 Design partners and migration fixtures | 8.5 | 8 |
| E0.6 CI and baseline supply-chain security | 17 | 17 |
| E0.7 Signed release chain and the two-week train | 5 | 5 |
| E0.8 Architecture | 23.5 | 15 |
| E0.9 Code skeleton and vertical slice | 20 | 11 |
| E0.10 Test infrastructure | 6 | 5 |
| E0.11 Opsgenie tool | 14.5 | 10 |
| E0.12 Baseline score measurement | 2.5 | 3 |
| **M0** | **129.5** | **106** |

By the role each task is assigned to, M0 splits into: development 27.5 person-days, project management 24.5, DevOps 20.5, architecture 17, QA 14.5, business analysis 12.5, security 10, SRE 3. Development tasks are 27.5 of the 129.5 person-days.

### 6.1 Business analysis

**Key findings.**

- The Opsgenie deadline was miscounted and overvalued as a driver (section 2).
- Phase 1 lacked login, chat account linking, self-monitoring, a test page and any wake-up channel.
- Priority labels contradicted the phases, and 15 requirements had no acceptance criteria.
- The Opsgenie importer has an expiry date: once the API is gone, only saved files can be imported.

**Decisions.**

- No public commitment to replace Opsgenie before the deadline. The standalone tool is split into capture (v0.1.0) and conversion (v0.1.1).
- Telegram teams are the alpha design partners; Grafana OnCall OSS users are the main migration target of M1.
- MoSCoW per release replaces P0, P1 and P2. N8 to N12 are accepted.
- No telemetry. Adoption is measured by public signals and an `ADOPTERS.md` file.

**Work in M0.** Fix the M1a scope, write the missing acceptance criteria, specify N8 to N25, recruit 3 to 5 design-partner teams, and collect anonymized migration fixtures with an independent anonymization check.

**Quality gates.**

- M0 closes with at least 3 partner teams confirmed in writing. If that is not reached after 2 release trains, M0 closes with the real number and the roadmap records it.
- Alpha: 3 partner teams run the release candidate for 2 weeks alongside their old tool; 3 people complete the quickstart for the first time.
- Beta: every Grafana OnCall fixture imports without error and the next 30 days of schedule match the source data 100%; whatever cannot be imported is listed.

### 6.2 Architecture

**Key findings.** The overall direction is right, but nine points were wrong or vague exactly where paging reliability is decided: the idempotency key, the duplicate-send claim, the silence flow, check-then-act dedup, escalation timing and leader election, write load on the job table, missing partitioning, LISTEN/NOTIFY and connection limits, and the Telegram model. The data model lacked six tables, and the original four process roles left out the inbound chat gateway.

**Decisions.**

- One binary with four roles: `ingest`, `engine` (worker and scheduler merged), `notifier`, `api` (REST, web, inbound chat). A `--roles` flag; all roles run by default. Each role has its own connection pool.
- Domain tables as hot-path queues; River for background work only.
- No leader for correctness. PgBouncer transaction mode is supported, with a poll-only mode.
- One organization per installation until 1.0.
- A `Clock` interface. The real clock reads PostgreSQL time once per tick and passes it down as a parameter. Business SQL does not call `now()`, and a linter enforces it.
- Pure code for `schedule`, `escalation` and `routing`: no database import, so thousands of scenarios run per second.

**Work in M0.** ADRs for the hot path, a write-load spike on PostgreSQL with reproducible measurements, schema v0, the PostgreSQL failure-model ADR, the secret and token ADR, and the threat model (a baseline version is in [threat-model.md](threat-model.md)). The architecture epic is the largest in M0 at 23.5 person-days.

**Quality gates.**

- M0: the hot-path ADRs are accepted, and the write-load spike has numbers that can be re-run, with the payload size stated.
- Alpha: 1,000 events with the same fingerprint, sent in parallel through two replicas, create 1 alert group, 1 page and a counter of 1,000.
- M1c: the code is checked against the ADRs, and breaking changes to the API spec are detected in CI.

### 6.3 Development

**Key findings.**

- The original estimate of 10 to 12 weeks for phase 1 was optimistic by about a factor of two for code alone. The largest gaps were the configuration web UI, two-way ChatOps on two platforms, and the schedule calculator plus the escalation state machine with simulated-time tests.
- A chain of 31 person-days cannot be shortened by adding people: repository skeleton, vertical slice, sqlc, test harness, schedule calculator, escalation state machine, snooze and final step, two-replica tests, hardening.

**Decisions.**

- A monorepo with business-domain packages under `internal/` and no public Go packages. The Terraform provider and the mobile app live in separate repositories.
- Build a vertical slice first: webhook to database to Telegram. Each later step thickens one part of that path.
- Import rules enforced by lint: channel and importer packages cannot import `escalation` or the store.
- Spec first: CI regenerates code and fails if the diff is not empty.
- Conventional Commits, squash merge, one commit per pull request (see [CONTRIBUTING.md](../CONTRIBUTING.md)).

**Where outside contributors can start**, once the matching interface is stable: alert source presets (one CEL file and one golden test), new notifiers through a shared contract test suite, importer mappers, iCal export, CLI commands, simple web screens. The packages `escalation`, `schedule`, the queues, migrations and `auth` are not open to newcomers and are protected by `CODEOWNERS`.

**Quality gates.**

- M0: `curl` one alert and a message reaches Telegram; kill the process after the 202 response, restart it, and the message is still sent.
- M0: lint blocks `time.Now()` outside the `clock` package and any query without `organization_id`.
- Alpha: acknowledging in Telegram by a linked user cancels the pending step within 5 seconds; an unlinked user is refused and state does not change.

### 6.4 QA

**Key findings.**

- "Never sends duplicates" and at-least-once delivery contradict each other in the crash window.
- Simulated-time tests are impossible if time lives inside PostgreSQL through `now()`.
- Acceptance criteria such as "returns the right person for 90 days" need an independent oracle.
- Performance targets lacked the parameters needed to reproduce them.
- Four kinds of test were missing entirely: upgrade, minimum resources, drift of provider fakes from the real APIs, and organization isolation.
- Fixtures from a real Opsgenie account can only be collected before 2027-04-05.

**Decisions.**

- Real PostgreSQL in every test, one database per test created from a migrated template. PostgreSQL is never mocked: queues, locks and unique constraints are the product's logic.
- Property-based tests for the schedule calculator, routing and dedup, with a naive minute-by-minute reference calculator as an oracle.
- Fake provider servers in the repository, so pull requests from forks run without secrets. A weekly smoke test against real Telegram and Slack catches drift.
- A load generator written in Go in the repository, using an open arrival model. CI compares relative regressions only; published numbers come from a stated reference machine.
- Coverage is set per package, not globally.

**Quality gates.** QA defined 13 gates. Beta must pass gates 1 to 6; v0.4.0 must pass all 13.

| # | Gate |
| --- | --- |
| 1 | All unit, property and integration tests green on PostgreSQL 16 and 19 with `-race`; no quarantined test in a core package |
| 2 | Fuzz regression corpus green; no new crash in the last 7 nightly fuzz runs |
| 3 | Core package coverage at least 90% and not lower than the previous release |
| 4 | Two replicas: 0 duplicates and 0 lost in 100 consecutive runs |
| 5 | Migration tests: every fixture imports without error; 30 days of schedule match the source 100% |
| 6 | Upgrade from the previous release with sample data succeeds; two replicas starting together do not corrupt the migration |
| 7 | PostgreSQL 16, 17, 18, 19 and PgBouncer matrix green |
| 8 | Load: 500 alerts per second for 10 minutes with p99 ingest under 200 ms and 0 events lost; p99 from alert to notification under 10 seconds at 50 alerts per second, on the reference machine |
| 9 | Chaos: 20 kill rounds and 20 database-cut rounds, 0 lost, duplicates within the defined bound |
| 10 | Soak without monotonic memory growth (72 hours at M1c) |
| 11 | Slack and Telegram parity suite green; smoke test against real providers green in the last 7 days |
| 12 | No known unresolved vulnerability of high severity or above |
| 13 | Benchmark report and gate results published with the release notes |

Gates 8 to 10 are design targets until measured. If the 1 vCPU, 512 MB job fails at M1c, the published figure is corrected in the same pull request.

### 6.5 Security

**Key findings.**

- The "production" release of phase 1 had no authentication, authorization or audit. This was the largest gap in the original roadmap.
- Tokens in URL paths, stored readable, with no rotation.
- A public write-first endpoint with no limits.
- SSRF in at least eight places, CEL without budgets, and unescaped attacker-controlled content in pages.
- Acknowledge spoofing through chat and SMS was not designed against.
- With one maintainer, some OpenSSF Scorecard checks will stay low. Results are published per check as measured, not as expected. Code-Review will be low. The level Branch-Protection can reach with zero required approvals is unverified. Maintained is 0 for the first 90 days.

**Decisions.** The fixes are rows D1, D2, D16 to D19, D24, D30 and D33 in section 4. In addition:

- Supply chain: keyless cosign for images and checksum files, SPDX SBOM, build provenance attached to every GitHub Release. The project claims SLSA Build L2 and nothing higher until verified.
- Every GitHub Action is pinned by SHA. Dependabot waits 7 days after a new upstream release, except for security fixes. CodeQL, vulnerability scanning and secret scanning run on `main`.
- Vulnerability reports go through GitHub Private Vulnerability Reporting. Before 1.0 only the latest minor version receives fixes.
- A reduced threat model for the Opsgenie tool is merged before its code is written. The tool reads the API key from an environment variable, never logs it, writes files readable only by the owner, has no flag to disable TLS checks, and sends requests only to the Opsgenie API.

**Quality gates.**

- M0a: direct pushes to `main` are refused; a pull request without `Signed-off-by` is blocked; 2FA is on for the organization; a rehearsal release on a test tag produces a binary, checksum, signature, SBOM and provenance, and `cosign verify` and `gh attestation verify` both pass on a clean machine.
- Alpha: a test that walks the whole OpenAPI spec finds no admin endpoint returning 2xx without authentication; a database dump contains no raw token or secret.
- Beta: the security checklist is complete, with tests for authorization, IDOR and token leakage, and no known vulnerability of high severity or above.
- Before the word "production" is used: an independent review of the 5 sensitive packages by a second person, and the branch ruleset raised to 1 required approval.

### 6.6 DevOps

**Key findings.**

- Startup migrations, two replicas and 99.95% availability cannot coexist as written. For a paging system this was the largest operational gap.
- The name blocks more than the design admits: the Go module path, image name and chart name all contain `<org>/<repo>`. Renaming after adoption breaks the module path.
- Requiring one approval while there is one maintainer forces admin bypass, which is worse than not requiring it.
- The design had no upgrade tests, nightly builds, version support policy, SBOM or arm64 images.

**Decisions.**

- Milestones mark scope. Releases follow a two-week train on Tuesdays, starting 2027-02-02; a train that falls on a holiday moves to the next working day. No release is cut when nothing changed. A milestone is reached at the first train that meets its exit criteria.
- MINOR versions follow milestones; PATCH versions are trains. Preview, alpha and beta carry GitHub's pre-release flag.
- Alpha, beta and M1c each have a release candidate that runs for at least 14 calendar days before the final release.
- Trunk-based development on `main`, squash merge, DCO check. The ruleset requires pull requests and status checks with 0 approvals while there is one maintainer, and 1 approval as soon as there is a second.
- Images at `ghcr.io/<org>/<repo>`, amd64 and arm64, distroless and non-root.
- Upgrades: stop-and-restart may skip versions; rolling upgrades only between adjacent MINOR versions; rollback means binary N-1, and data rollback means restoring a backup.

**Quality gates.**

- M0: CI under 10 minutes on PostgreSQL 16 and 19.
- Alpha: on a clean machine, `init` then `up` reaches a test page within 15 minutes; a minimal upgrade test is green from the release candidate.
- Beta: binary N-1 runs correctly on schema N; two replicas start at the same time 50 times without corrupting the migration; a restore drill passes and is recorded.

### 6.7 SRE

**Key findings.**

- 99.95% came with no error budget and ignored PostgreSQL, which bounds availability whatever the replica count.
- The most dangerous failure, a later escalation step that never runs, was not measured at all.
- A heartbeat from the process loop proves nothing about the hot path.
- The design was silent on what happens when PostgreSQL is down and when a backup is restored.
- The published targets "1 vCPU, 512 MB" and "500 alerts per second" describe different installations.

**Decisions.**

- The project publishes reference SLOs and measures them on its own installation. People who self-host own their SLO.

| Profile | Setup | Reference target |
| --- | --- | --- |
| Single | 1 process, 1 PostgreSQL | 99.5% per month, not a commitment |
| HA | 2 or more replicas, PostgreSQL with a standby and automatic failover | 99.95% per month |

- Five SLIs, built into the binary: ingest success; time from `received_at` to the first notification attempt (99% under 10 seconds); escalation step lateness; notification accepted by at least one channel within 60 seconds; the end-to-end canary every 30 seconds.
- An error budget policy with consequences: when the budget is spent on the project's own installation, feature merges into the hot path stop until a public postmortem exists.
- Operators are paged on direct symptoms (canary failed twice in a row, oldest notification too old), not on burn rate, which does not work with sparse samples.
- Capacity is published as three profiles. The storage figures assume a 2 KB average payload, which is an assumption and not a measurement.

| Profile | Baseline load | Proposed minimum machine (not benchmarked) |
| --- | --- | --- |
| S | 0.1 alerts per second | 1 vCPU, 512 MB for the binary; PostgreSQL separate, 1 GB |
| M | 5 alerts per second | 2 vCPU, 2 GB; PostgreSQL 2 vCPU, 4 GB |
| L | 50 alerts per second, peaks of 500 per second for 10 minutes | Roles split; PostgreSQL from 4 vCPU, 16 GB |

**Quality gates.**

- Beta: stop the engine or the notifier and the external ping stops within 90 seconds. Turn off PostgreSQL and ingest returns 503 and the break-glass message arrives within 90 seconds. SLIs 1 to 5 have measured values on the release candidate. The first 8 runbooks have been exercised.
- Beta: chaos with 20 rounds of `kill -9`, 0 alerts lost, duplicates never above the requests in flight; the number is published.
- M1c: a 72-hour soak without monotonic memory growth; 20 rounds of database disconnection; the project's own Single-profile installation runs for 7 consecutive days with a public SLO page showing real numbers.
- v1.0.0: the reference SLO is met for 30 consecutive days on the project's own installation, on the profile being published.

### 6.8 Project management

**Key findings.**

- The original design had an effort table but no roadmap: no dates, no owner, no capacity assumption, no holidays, no community work.
- Summing all roles gives several times the original phase 1 figure.
- Ten open decisions had no owner and no deadline; three of them block the first commit.
- A bus factor of 1 was not listed as a risk.
- The mobile milestone brings a service that must be operated (push relay, store accounts) and should not start with one maintainer.

**Decisions.**

- The roadmap file in the repository is the official source, because it has git history. Every date change goes through a pull request that states the reason and adds a row to the date-change log. Dates are never changed silently.
- Four maturity labels: preview, alpha, beta, stable.
- Exit criteria come in two kinds. Technical criteria are proven by the project with a test or an artifact. Adoption criteria need outside people, and each has a fallback rule so that a milestone cannot hang forever: after 2 release trains the release ships and the release notes state the real numbers. Technical criteria are never lowered.
- Governance is written as it is today: one lead maintainer decides. It moves to a maintainer group when there are 3 maintainers from at least 2 organizations.
- No vanity metrics: no targets for the number of pull requests, commits or releases, and no empty releases.

**Work in M0.** The decision page for the project owner, a name search, `GOVERNANCE.md`, `MAINTAINERS.md`, `SECURITY.md`, `SUPPORT.md`, the roadmap, the public project board and labels, the Opsgenie migration page, removal of personal identifiers before anything is pushed, and a monthly workflow that measures the criticality score and Scorecard.

**Quality gates.**

- Velocity is measured after the first 6 weeks. If it differs from the assumption by more than 15%, the date script is re-run and every date is corrected.
- Alpha: 15 issues labeled `good first issue` are open.
- Beta: a second person has review rights in `CODEOWNERS`, has cut one release train alone, and has reviewed the 5 sensitive packages. Without that person, the beta ships with the note "no independent review yet" and M1c may not use the word "production".

## 7. Estimates and staffing

### Effort

The backlog is the single source for effort. The eight roles' raw totals for M0 and M1 add up to 657.5 person-days. The backlog is 18.6% lower at 535.5, although it includes work the raw totals did not (the Opsgenie tool, the `apply` command, tasks added after review). The reduction comes from removing overlap between roles, package by package. It is a judgment and has not been measured.

| Milestone | Person-days | Tasks |
| --- | ---: | ---: |
| M0 Foundation | 129.5 | 106 |
| M1a Alpha | 136.5 | 65 |
| M1b Beta | 168.5 | 78 |
| M1c Full paging core | 101 | 43 |
| **M0 + M1** | **535.5** | **292** |
| M2 Incident coordination | 140 | 29 |
| M3 Platform | 137 | 28 |
| M4 Mobile | 121 | 20 |
| M5 Learning | 98.5 | 17 |
| M6 Extensions | 112.5 | 20 |
| **M2 to M6** | **609** | **115** |
| **Whole program** | **1,144.5** | **407** |

The M2 to M6 task counts include one task that spans those milestones. **M2 to M6 have no independent estimate.** No role estimated their code bottom-up; the figures are a frame set by the backlog group and are a lower bound. They are re-estimated from measured velocity after beta and at the start of each milestone.

Within M0, the chain to M0a is 19 person-days, to v0.1.0 is 25, and to v0.1.1 is 36.5. These are cumulative and already inside the 129.5.

### Target dates

Target dates use a 20% buffer for M0 to M1c and 35% for M2 to M6. No-later-than dates use 40% for M0 to M1c. All three scenarios start on 2027-01-04 with one engineer; the second and third engineers are assumed to start on 2027-04-05, so the columns are identical until then. Confidence is never rated "high". The full table through M6, the no-later-than dates and the release-candidate dates are in [ROADMAP.md](../ROADMAP.md).

| Milestone | Version | 1 engineer: target | 1 engineer: no later than | 2 engineers: target | 3 engineers: target | Confidence (1 / 2 / 3 engineers) |
| --- | --- | --- | --- | --- | --- | --- |
| M0a Repository foundation and signing chain | no release | 2027-02-18 | 2027-02-25 | 2027-02-18 | 2027-02-18 | Medium / Medium / Medium |
| M0x Opsgenie raw capture tool | v0.1.0 | 2027-03-03 | 2027-03-11 | 2027-03-03 | 2027-03-03 | Medium / Medium / Medium |
| Conversion step (part of M0) | v0.1.1 | 2027-03-30 | 2027-04-13 | 2027-03-30 | 2027-03-30 | Medium / Medium / Medium |
| M0 Foundation | v0.1.x | 2027-10-26 | 2027-12-07 | 2027-08-03 | 2027-07-06 | Medium / Low / Low |
| M1a Alpha | v0.2.0 | 2028-08-15 | 2028-11-21 | 2028-02-01 | 2027-11-23 | Low / Very low / Very low |
| M1b Beta | v0.3.0 | 2029-10-09 | 2030-03-26 | 2028-10-10 | 2028-06-06 | Low / Very low / Very low |
| M1c Full paging core | v0.4.0 | 2030-07-30 | 2031-03-11 | 2029-03-27 | 2028-10-10 | Very low for all |

What the numbers say about the Opsgenie deadline:

- v0.1.0 has a target date 33 calendar days and 22 working days before the deadline, with two bug-fix trains left (2027-03-16 and 2027-03-30). Its no-later-than date, 2027-03-11, is still before the deadline.
- The no-later-than date of v0.1.1, 2027-04-13, is after the deadline. That is acceptable because conversion does not call the API.
- The alpha arrives about 16 months after the deadline with one engineer, 10 months with two and 8 months with three. The beta: 30, 18 and 14 months. No scenario replaces Opsgenie before the deadline.

### Staffing

The roles asked for extra help in different forms: half an SDET (QA), half a DevOps engineer, 0.3 to 0.5 of a person for analysis and documentation (BA), part-time security review, and a second full-time engineer (PM, Dev, Architecture). The plan reduces these to three scenarios.

| Scenario | Team | Capacity factor |
| --- | --- | ---: |
| Baseline | 1 full-time engineer from 2027-01-04 | 1.0 |
| 2 engineers | A backend lead plus one person combining SDET and DevOps | 1.7 |
| 3 engineers | The above plus one backend or frontend engineer | 2.25 |

Capacity is reduced further for community work (10% before alpha, 20% after), running the release train (5%), leave and illness (5%) and maintenance after beta (10%). The last two are assumptions awaiting approval. The effective factor is 0.8 before alpha, 0.7 from alpha to beta and 0.6 after beta.

Two sensitivities are worth knowing:

- **If the project owner takes the PM and BA tasks of M0 and M1a** (37 and 25 person-days), the one-engineer alpha moves to 2028-04-11, 18 weeks earlier. This holds only if the owner has the time and keeps to the task order.
- **If the extra engineers start later than 2027-04-05**, the alpha moves accordingly: a start on 2027-07-05 gives 2028-03-14 (2 engineers) and 2028-01-04 (3 engineers).

Limits of the estimate: there is no measured velocity yet, no factor for one person working outside their main skill, and the roles themselves report an error of plus or minus 25 to 30%, which is larger than the 20% buffer. That is why every milestone is published as a pair of dates.

### Criticality score

The 0.4 threshold is treated as a goal to measure against, not a forecast. No official source of updated scores exists any more: the tool's public infrastructure stopped in May 2026, so the project runs the tool itself each month and publishes the score, the raw signals and the measurement method under `docs/metrics/`.

- **Earliest in theory.** The OpenSSF research finds month 12 after the first commit to be the earliest realistic point, and only with roughly 20 to 30 contributors, 4 organizations among the top contributors, 12 commits a week, a release every two weeks and 25 to 40 mentions from other repositories.
- **Baseline staffing.** One engineer alone is capped at 0.32. At the research's "low" activity level the score is 0.287 at month 12, 0.334 at month 24 and 0.355 at month 36. The plan sets no date for 0.4.
- **Conditional target.** At least 0.4, as scored by the current tool, by the end of Q1/2029. Conditions: two full-time engineers from 2027-04-05, at least two maintainers, the alpha on 2028-02-01, and contributors, organizations and mentions growing as the roadmap's table assumes. The last three are outside the project's control.
- **Not gamed.** Pull requests are not split, and releases are not cut, to raise the count.

## 8. Risks

| # | Risk | Consequence | Mitigation |
| --- | --- | --- | --- |
| R1 | The scope exceeds one engineer: alpha target 2028-08-15, M6 target 2036-01-08 | The project loses momentum before it has users; the migration window closes | Decide the staffing scenario by 2027-01-05; the owner takes PM and BA work; publish the one-engineer column plainly if no one is added; ordered cut lists for M1a and M1b |
| R2 | Bus factor of 1: one person holds every permission, account and piece of knowledge | The project stops when that person leaves; nobody will put paging on it | A second organization owner before v0.1.0; accounts in the organization's name; ADRs; a release rehearsal by a second person before beta |
| R3 | The Opsgenie message promises more than can be delivered | Credibility lost at the first public milestone | Correct the README and the three design documents before they are pushed; publish the migration page by 2027-01-15; no sentence promises a replacement before the deadline |
| R4 | The capture tool ships close to or after the deadline; no real Opsgenie account to test on | Users who only wait for the tool lose data; the tool is written from documentation | 22 working days of margin at the target date; the migration page explains how to save data without the tool; without a real account the release is labeled "experimental" |
| R5 | Missed or duplicate pages with several replicas | A real incident where nobody is called; lost trust | The 7-part key; the timer table; the lease on `sending`; two-replica tests from M0; chaos tests as a beta exit criterion |
| R6 | The system itself fails silently (PostgreSQL down, canary not configured) | Exactly the failure the product promises to prevent | Canary, dead-man and break-glass are Musts at beta; four warnings when they are not configured |
| R7 | No community forms because nothing runs yet | Contributors, organizations and mentions stay flat; 0.4 is not reached | Ship the Opsgenie tool and the vertical slice early; presets as the entry point; no 0.4 date for the one-engineer scenario |
| R8 | The schedule rests on unmeasured estimates and overlap judgments; one person does eight roles | Dates are wrong from the start | Publish two dates per milestone; measure velocity after 6 weeks and recompute beyond a 15% gap; every date change through a pull request with a reason |
| R9 | Basic vulnerabilities in the first releases (token in logs, IDOR, SSRF, spoofed acknowledge, OIDC linked by email) | An attacker silences real alerts or takes over accounts | Minimum security is inside the alpha; a security gate and an independent review before the word "production"; OIDC linked by (`iss`, `sub`) |
| R10 | An upgrade breaks paging (a migration locks a table, two replicas race) | Alerts lost during the upgrade | The `migrate` command, lock, `lock_timeout`, expand/contract; a minimal upgrade test from the alpha release candidate, a full one from beta |
| R11 | The targets 512 MB, 500 alerts per second and p99 of 10 seconds have no measurements | The first differentiator does not stand | A write-load spike in M0; the N7 benchmark and the 1 vCPU, 512 MB job at M1c; correct the published figure to the measured one |
| R12 | The name, organization or repository is chosen late or changed after going public; personal identifiers reach the public repository | Every milestone slips; mentions restart from zero; paths break | Choose by 2027-01-05; push nothing before the name is fixed and identifiers are removed |
| R13 | The second and third engineers do not start on 2027-04-05 | The two- and three-engineer columns are wrong | The assumed start date is printed in the roadmap; a sensitivity table; a slip is corrected through a pull request |
| R14 | Adoption criteria are not met: no partner teams, no second maintainer | A milestone hangs; the "production" label cannot be used | Fallback rules written in advance; real numbers in the release notes; technical criteria are not lowered |

Recorded outside the table: River is not yet 1.0; M2 to M6 have no independent estimate; Telegram and Slack rate limits are unverified; burnout of a sole maintainer; SMS toll fraud; the push relay; the holiday calendar after 2027 is an assumption.

## 9. Decisions needed from the project owner

The plan is final after three internal reviews and waits for the owner's approval of the decisions below. Until Q1, Q2 and Q14 are answered, every milestone slips day for day.

| # | Decision | Recommendation | Needed by |
| --- | --- | --- | --- |
| Q1 | Which staffing scenario the schedule is published under, and when extra people start | 2 engineers until the end of beta. If it stays at 1, publish the one-engineer column. The roadmap always prints all three | 2027-01-05 |
| Q2 | Project name, GitHub organization and repository | Check for name collisions (GitHub, domain, Go module, image, a first trademark search), then decide once. Use `<org>/<repo>` until then | 2027-01-05 |
| Q3 | Documentation language | See the note under this table | 2027-01-08 |
| Q4 | Approve the Opsgenie message: only the capture tool is targeted before the deadline | Approve. State the target date 2027-03-03 with the no-later-than date 2027-03-11, and do not use the word "commit". Say whether a real Opsgenie account is available | Message 2027-01-15; account 2027-01-22 |
| Q5 | Whether the owner takes the PM and BA tasks of M0 and M1a | Take them if time allows. The one-engineer alpha moves 18 weeks earlier | 2027-01-08 |
| Q6 | The 0.4 criticality threshold: which program sets it, how it is measured, whether it has a deadline, whether a self-run score is accepted | Measure by the current tool, self-run monthly. Conditional target at the end of Q1/2029 with 2 engineers. No date for 1 engineer | 2027-01-31 |
| Q7 | Approve the corrected commitments: conditional "no lost alerts" (D8), at-least-once delivery (D5), two availability profiles (D22), 512 MB for the binary on profile S (D23), one organization per installation until 1.0 (D24), NATS removed (D26) | Approve as a package. The M0 ADRs depend on it | 2027-01-15 |
| Q8 | Who is the second organization owner, the successor named in `GOVERNANCE.md`, the second recipient of vulnerability reports and of code-of-conduct reports | One person for all four at first, not the lead. Written as "(to be added)" until decided | Before v0.1.0 |
| Q9 | Sustainability model and budget: benchmark machine, the project's own installation, demo, Apple and Google accounts, an independent security review before 1.0 | Community-only at first, with a sponsorship channel open. Pay only for an hourly benchmark machine and a Single-profile installation | 2027-10-26 |
| Q10 | Alpha scope: Telegram only, parity from beta; M4 has prerequisites | Approve | 2027-01-15 |
| Q11 | Whether dead-man and break-glass are mandatory or recommended at install time | Do not block startup, but warn in four places, and fail the production-ready checklist for an installation without them | 2027-01-15 |
| Q12 | Who holds the secrets for smoke tests against real Telegram, Slack and voice providers, and who pays | Accounts in the organization's name; secrets in a GitHub environment with a required reviewer | Before the beta release candidate |
| Q13 | The two capacity deductions set by the planner: 5% leave and illness, 10% maintenance after beta | Approve as initial assumptions; replace with measurements after 6 weeks and after beta | 2027-01-15 |
| Q14 | Personal identifiers in the project folder (author lines, `CONTRIBUTING.md`, `CODEOWNERS`, git history) | Remove them from files and do not push the existing git history to the public repository. Maintainers stay "(to be added)" until each person agrees in writing | 2027-01-05 |

**Note on Q3.** The internal plan was written under the rule "documents are in Vietnamese, and English versions are tasks in M0 and M1". The repository has since adopted a different rule: the English version of every document is canonical and is the only one committed; the Vietnamese version stays local. This report follows the repository rule. The owner still needs to confirm it, because the plan's translation tasks (EXC-019, 022, 030, 033, 034 in M0 and EXC-284 in M1a) were sized for the old rule and must be re-scoped either way.

## 10. Sources and unverified points

### Sources

Statements about anything outside the project come from the department's three research reports (stack, license, OpenSSF), each of which checked its sources on 2026-12-24. Component sources are linked in section 5. The others:

- Criticality score formula and default configuration: [README](https://github.com/ossf/criticality_score/blob/main/README.md), [default_config.yml](https://github.com/ossf/criticality_score/blob/main/internal/scorer/default_config.yml).
- End of the public scoring infrastructure: [issue 833](https://github.com/ossf/criticality_score/issues/833).
- Scorecard checks: [checks.md](https://github.com/ossf/scorecard/blob/main/docs/checks.md).
- Best Practices Badge, passing level: [criteria](https://www.bestpractices.dev/criteria/0).
- SLSA build levels: [slsa.dev](https://slsa.dev/spec/v1.1/levels).
- Opsgenie shutdown date: the vendor's [end-of-service schedule](https://www.atlassian.com/licensing/opsgenie), as cited in the project documents. The research reports did not re-check it.

### Unverified points

These are known gaps. Each has a task or an owner decision attached.

- Whether the Opsgenie API stops on the same day as the service.
- Vietnamese public holidays, for the years after 2027. The days of 2027 were checked on 2026-12-25 ([versioning](versioning.md#train-calendar-for-2027)).
- That the current criticality tool scores the three issue signals as 0 (inferred from source code and published data; the real binary has not been run), and whether it counts releases flagged as pre-release. If it does not, the release signal stays at 0 until v0.4.0 and the conditional target moves to about Q1/2030.
- Which program sets the 0.4 threshold and whether it accepts a self-run score.
- The Branch-Protection level Scorecard gives with zero required approvals.
- Rate limits of Telegram and Slack; River's default rescue time for stuck jobs.
- Apple's review process and timing for the Critical Alerts entitlement, which M4 depends on.
- OpenAPI 3.1 support in alternative generators; the TypeScript client generator.
- The maintenance status of the test tools QA named (property testing, containers, fault injection); checked in M0 before they are adopted.
- The trademark status of the working name. The license research is a technical analysis, not legal advice.
