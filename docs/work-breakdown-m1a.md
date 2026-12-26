# Work breakdown: M1a Alpha

This page breaks every task of milestone M1a in the [backlog](backlog.md) into subtasks of half a day. M1a is the first release that pages people: alert ingest, single-layer schedules, escalation, Telegram and email, local accounts and configuration from YAML. The breakdown of M0 is in [work-breakdown.md](work-breakdown.md).

> **Status: design phase.** No task has started. A task is done only when its "Done when" criteria in the backlog are met.

## How to read this page

- The backlog stays the source of truth for task IDs, estimates, dependencies and acceptance criteria. This page adds subtasks and changes none of those.
- A subtask ID is the task ID plus a number: `EXC-151.2` is the second subtask of EXC-151.
- Every subtask is half a person-day, so the subtasks of a task add up exactly to its estimate.
- Sections follow the epics of the backlog; use the "Depends on" line to order the work.
- The split into subtasks is a proposal derived from the acceptance criteria. No developer has confirmed it yet.

## Summary

| Epic | Tasks | Subtasks | Person-days |
| --- | ---: | ---: | ---: |
| E1a.1 Ingest and alert groups | 11 | 53 | 26.5 |
| E1a.2 Directory and on-call schedules | 6 | 29 | 14.5 |
| E1a.3 Escalation and notification outbox | 8 | 39 | 19.5 |
| E1a.4 Two-way Telegram and email | 9 | 30 | 15 |
| E1a.5 Authentication, tokens, secrets | 5 | 20 | 10 |
| E1a.6 YAML configuration and `apply` | 3 | 11 | 5.5 |
| E1a.7 Packaging and installation | 8 | 27 | 13.5 |
| E1a.8 Basic observability, end-to-end tests, alpha hardening | 7 | 29 | 14.5 |
| E1a.9 Community and alpha program | 8 | 35 | 17.5 |
| **Total** | **65** | **273** | **136.5** |

## E1a.1 Ingest and alert groups

### EXC-150 Shared row-claim library

Role: SA. Estimate: 3 person-days. Depends on: M0: E0.8, M0: E0.9.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-150.1 | Claim loop with `FOR UPDATE SKIP LOCKED` | 0.5 |
| EXC-150.2 | NOTIFY hints as a wake-up | 0.5 |
| EXC-150.3 | 1-second fallback poll and poll-only mode for PgBouncer transaction mode | 0.5 |
| EXC-150.4 | Graceful shutdown | 0.5 |
| EXC-150.5 | Test: two processes never handle the same row | 0.5 |
| EXC-150.6 | Test: the loop runs in poll-only mode | 0.5 |

### EXC-151 Alert ingest endpoints: generic, Alertmanager, Grafana

Role: Dev. Estimate: 4 person-days. Depends on: M0: E0.9.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-151.1 | Generic webhook endpoint | 0.5 |
| EXC-151.2 | Alertmanager endpoint | 0.5 |
| EXC-151.3 | Grafana endpoint | 0.5 |
| EXC-151.4 | Token check that returns 401 on a wrong token | 0.5 |
| EXC-151.5 | Broken payload handling: no 5xx, nothing lost | 0.5 |
| EXC-151.6 | Add the endpoints to the OpenAPI spec | 0.5 |
| EXC-151.7 | Tests with real Alertmanager payloads | 0.5 |
| EXC-151.8 | Tests with real Grafana payloads | 0.5 |

### EXC-152 Micro-batch inbox, 202 only after commit

Role: SA. Estimate: 3 person-days. Depends on: EXC-150, EXC-151.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-152.1 | Batch writer for `alert_event` | 0.5 |
| EXC-152.2 | Batch size and flush interval settings | 0.5 |
| EXC-152.3 | Reply 202 only after the commit | 0.5 |
| EXC-152.4 | Error path: a failed commit returns an error to the source | 0.5 |
| EXC-152.5 | Test: `kill -9` right after a 202, the event is still there | 0.5 |
| EXC-152.6 | Measure ingest p99 on a development machine and record it | 0.5 |

### EXC-153 Integration tokens

Role: Sec. Estimate: 2 person-days. Depends on: EXC-151.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-153.1 | 256-bit token with a prefix, stored as SHA-256 | 0.5 |
| EXC-153.2 | Accept the token in a header and in the URL; mask it in logs | 0.5 |
| EXC-153.3 | Rotation with an overlap period | 0.5 |
| EXC-153.4 | Tests: no raw token in logs or database; the old token stops after the overlap | 0.5 |

### EXC-154 1 MiB body limit, JSON depth limit, read timeouts

Role: Sec. Estimate: 1 person-days. Depends on: EXC-151.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-154.1 | Configurable body limit that returns 413 and writes nothing; JSON depth limit | 0.5 |
| EXC-154.2 | Header and body read timeouts, with tests | 0.5 |

### EXC-155 CEL mapping: compile on save, expression test API

Role: Dev. Estimate: 3 person-days. Depends on: EXC-151.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-155.1 | Compile and type-check an expression on save | 0.5 |
| EXC-155.2 | Error with the position in the expression | 0.5 |
| EXC-155.3 | Cache of compiled programs | 0.5 |
| EXC-155.4 | Expression test API on a sample payload | 0.5 |
| EXC-155.5 | A payload that cannot be mapped is stored and visible | 0.5 |
| EXC-155.6 | Tests | 0.5 |

### EXC-156 CEL sandbox: limits on cost, size, depth and output

Role: Sec. Estimate: 1.5 person-days. Depends on: EXC-155.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-156.1 | Limits on cost, input size, depth and output; no function performs I/O | 0.5 |
| EXC-156.2 | Set of hostile expressions, each rejected or interrupted within the budget | 0.5 |
| EXC-156.3 | Measure the time threshold with a 1 MiB payload and write it into the documentation | 0.5 |

### EXC-157 Preset framework and the first three presets with golden tests

Role: Dev. Estimate: 2 person-days. Depends on: EXC-155.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-157.1 | Preset loader and file layout | 0.5 |
| EXC-157.2 | Golden test harness | 0.5 |
| EXC-157.3 | Generic and Alertmanager presets | 0.5 |
| EXC-157.4 | Grafana preset; confirm that a new preset needs no Go change | 0.5 |

### EXC-158 Alert groups and dedup

Role: Dev. Estimate: 4 person-days. Depends on: EXC-152.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-158.1 | Alert group table with the partial unique index | 0.5 |
| EXC-158.2 | `INSERT … ON CONFLICT` that increments the counter | 0.5 |
| EXC-158.3 | Process the inbox in arrival order within each integration | 0.5 |
| EXC-158.4 | Suppressed flag in the model | 0.5 |
| EXC-158.5 | Resolve handling | 0.5 |
| EXC-158.6 | Reopen within 5 minutes | 0.5 |
| EXC-158.7 | Test: firing and resolved events out of order give the right state | 0.5 |
| EXC-158.8 | Test: concurrent events with one fingerprint create one group | 0.5 |

### EXC-159 Daily partitions for `alert_event`

Role: SRE. Estimate: 2 person-days. Depends on: EXC-152.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-159.1 | Create partitions 7 days ahead | 0.5 |
| EXC-159.2 | Drop partitions at the retention limit | 0.5 |
| EXC-159.3 | Store only a hash for repeated alerts with the same content | 0.5 |
| EXC-159.4 | Test that advances time by 100 days; metric for a missing partition | 0.5 |

### EXC-160 Alert group event log (N18)

Role: SA. Estimate: 1 person-days. Depends on: EXC-158.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-160.1 | Append-only table of group state transitions with the person and the time | 0.5 |
| EXC-160.2 | One query that computes the MTTA of a group, with a test | 0.5 |

## E1a.2 Directory and on-call schedules

### EXC-175 Specification of single-layer schedules and overrides

Role: BA. Estimate: 1 person-days. Depends on: M0: E0.5, M0: E0.10.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-175.1 | Specification: one layer, daily or weekly rotation, local handover time, IANA zones, overrides | 0.5 |
| EXC-175.2 | Test case for each branch, pointing to EXC-179 | 0.5 |

### EXC-176 Organization, users, teams, services: tables and CRUD API

Role: Dev. Estimate: 4 person-days. Depends on: M0: E0.9.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-176.1 | Tables: organization and users | 0.5 |
| EXC-176.2 | Tables: teams and team roles | 0.5 |
| EXC-176.3 | Tables: services | 0.5 |
| EXC-176.4 | `contact_method` and time zones | 0.5 |
| EXC-176.5 | CRUD API for users | 0.5 |
| EXC-176.6 | CRUD API for teams | 0.5 |
| EXC-176.7 | CRUD API for services | 0.5 |
| EXC-176.8 | Test: a complete team with a service is created through the API; `organization_id` rule check | 0.5 |

### EXC-177 Core on-call schedule calculator (single layer)

Role: Dev. Estimate: 4 person-days. Depends on: EXC-175.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-177.1 | Pure function `Shifts(schedule, from, to)` and its types | 0.5 |
| EXC-177.2 | Recurrence: DAILY and WEEKLY | 0.5 |
| EXC-177.3 | Recurrence: INTERVAL and BYDAY | 0.5 |
| EXC-177.4 | Handover time in local time with an IANA zone | 0.5 |
| EXC-177.5 | Nonexistent and repeated local times | 0.5 |
| EXC-177.6 | Embed `time/tzdata` | 0.5 |
| EXC-177.7 | Property test: no overlap and no gap | 0.5 |
| EXC-177.8 | Compare against the M0 oracle | 0.5 |

### EXC-178 Overrides and the "who is on call" API

Role: Dev. Estimate: 2.5 person-days. Depends on: EXC-176, EXC-177.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-178.1 | Override model and API | 0.5 |
| EXC-178.2 | An override takes effect immediately | 0.5 |
| EXC-178.3 | "Who is on call" API for any instant in the next 90 days | 0.5 |
| EXC-178.4 | Warning for a shift in the next 24 hours with no verified paging channel | 0.5 |
| EXC-178.5 | Tests | 0.5 |

### EXC-179 Hand-written table of 40 DST and time zone cases

Role: QA. Estimate: 2 person-days. Depends on: EXC-177.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-179.1 | Cases: US and EU clock changes | 0.5 |
| EXC-179.2 | Cases: southern hemisphere, 30- and 45-minute offsets, Asia/Ho_Chi_Minh | 0.5 |
| EXC-179.3 | Cases: nonexistent and repeated times | 0.5 |
| EXC-179.4 | Second independent check, by a person or by the oracle; record which | 0.5 |

### EXC-180 Append-only `oncall_shift_log`

Role: Dev. Estimate: 1 person-days. Depends on: EXC-178.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-180.1 | Record shifts that have taken place; rule changes do not change history | 0.5 |
| EXC-180.2 | Database role that cannot UPDATE or DELETE the table, with a test | 0.5 |

## E1a.3 Escalation and notification outbox

### EXC-190 Timer table and 1-second scan loop

Role: SA. Estimate: 2 person-days. Depends on: EXC-150.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-190.1 | `alert_group_timer` with `due_at` and `executed_at` | 0.5 |
| EXC-190.2 | 1-second scan loop built on the row-claim library | 0.5 |
| EXC-190.3 | Periodic work with `pg_try_advisory_xact_lock` per tick | 0.5 |
| EXC-190.4 | Test: one replica dies mid-tick, the other handles the timer in the next cycle | 0.5 |

### EXC-191 Escalation state machine

Role: Dev. Estimate: 3 person-days. Depends on: EXC-158, EXC-177, EXC-190.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-191.1 | Pure core of the state machine | 0.5 |
| EXC-191.2 | Store | 0.5 |
| EXC-191.3 | Step targets: schedule, person, team, channel | 0.5 |
| EXC-191.4 | Waits of 1–60 minutes and at most 5 repeats | 0.5 |
| EXC-191.5 | An ack cancels pending steps; a person with no usable channel moves to the next step | 0.5 |
| EXC-191.6 | Simulated-time tests for every step and every repeat | 0.5 |

### EXC-192 Snooze, automatic un-ack, last step

Role: Dev. Estimate: 3 person-days. Depends on: EXC-191.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-192.1 | Snooze returns to firing | 0.5 |
| EXC-192.2 | Automatic un-ack after the time limit | 0.5 |
| EXC-192.3 | Last step: notify the team's shared channel when repeats run out | 0.5 |
| EXC-192.4 | Tests for the edges of the state table, first half | 0.5 |
| EXC-192.5 | Tests for the edges of the state table, second half | 0.5 |
| EXC-192.6 | Check that no edge sends a duplicate | 0.5 |

### EXC-193 Default route per integration

Role: Dev. Estimate: 1 person-days. Depends on: EXC-158, EXC-191.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-193.1 | Each integration points to one escalation policy | 0.5 |
| EXC-193.2 | Test: every alert has a route and none is dropped silently | 0.5 |

### EXC-194 Notifier framework and shared contract test suite

Role: Dev. Estimate: 3 person-days. Depends on: M0: E0.9, M0: E0.10.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-194.1 | `notify.Channel` interface | 0.5 |
| EXC-194.2 | Retry with backoff | 0.5 |
| EXC-194.3 | Per-channel rate limits | 0.5 |
| EXC-194.4 | Fake channel that records sends | 0.5 |
| EXC-194.5 | Shared contract test suite; the fake channel passes it | 0.5 |
| EXC-194.6 | One-page guide for authors of new channels | 0.5 |

### EXC-195 `notification` outbox with a 7-part key

Role: SA. Estimate: 2.5 person-days. Depends on: EXC-191, EXC-194.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-195.1 | `notification` table with the 7-part key | 0.5 |
| EXC-195.2 | States `pending → sending → sent/failed` | 0.5 |
| EXC-195.3 | Hold time limit on `sending`; another replica claims an expired row | 0.5 |
| EXC-195.4 | Check that the group is still firing right before the send | 0.5 |
| EXC-195.5 | Tests: ack before send, crash midway, second repeat | 0.5 |

### EXC-196 Separate connection pools and `statement_timeout` per role

Role: SRE. Estimate: 2 person-days. Depends on: M0: E0.9.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-196.1 | Separate pools for ingest, engine, notifier and api | 0.5 |
| EXC-196.2 | `statement_timeout` per role | 0.5 |
| EXC-196.3 | Connection budget table by number of replicas | 0.5 |
| EXC-196.4 | Test: a 60-second query on the api pool does not slow ingest | 0.5 |

### EXC-197 Alpha two-replica test suite

Role: Dev. Estimate: 3 person-days. Depends on: EXC-192, EXC-193, EXC-195.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-197.1 | Test: 1,000 events with one fingerprint through two replicas | 0.5 |
| EXC-197.2 | Assert 1 group, 1 page and a counter of 1,000 | 0.5 |
| EXC-197.3 | Test: kill one replica during an escalation | 0.5 |
| EXC-197.4 | Test: kill the notifier during a send; the page arrives within 90 seconds | 0.5 |
| EXC-197.5 | Run the suite in CI | 0.5 |
| EXC-197.6 | Remove flakiness found in repeated runs | 0.5 |

## E1a.4 Two-way Telegram and email

### EXC-210 Telegram chat model spike and ADR-0018

Role: SA. Estimate: 2 person-days. Depends on: M0: E0.8.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-210.1 | Test bot with an ack button | 0.5 |
| EXC-210.2 | Two processes with a lease and no duplicates | 0.5 |
| EXC-210.3 | Measure and record the send rate limit | 0.5 |
| EXC-210.4 | Finalize and merge ADR-0018 | 0.5 |

### EXC-211 Specification of Telegram and email messages

Role: BA. Estimate: 1.5 person-days. Depends on: M0: E0.4.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-211.1 | Message content, buttons and the state after a button press | 0.5 |
| EXC-211.2 | Error messages and the unlinked-user case | 0.5 |
| EXC-211.3 | Approval of the templates by 2 design partner teams | 0.5 |

### EXC-212 Telegram send adapter

Role: Dev. Estimate: 2 person-days. Depends on: EXC-194, EXC-210.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-212.1 | Adapter on `net/http` (planned: `go-telegram/bot`; ADR-0018) | 0.5 |
| EXC-212.2 | One send queue per chat | 0.5 |
| EXC-212.3 | Honor `retry_after` | 0.5 |
| EXC-212.4 | Pass the contract tests against the fake Telegram | 0.5 |

### EXC-213 Long polling with a database lease; optional webhook

Role: Dev. Estimate: 1.5 person-days. Depends on: EXC-210.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-213.1 | Long polling with a database lease | 0.5 |
| EXC-213.2 | Test: two replicas, no `getUpdates` error, no update processed twice | 0.5 |
| EXC-213.3 | Webhook mode that refuses to start without `secret_token` | 0.5 |

### EXC-214 Verified Telegram account linking (N9)

Role: Sec. Estimate: 1.5 person-days. Depends on: EXC-176, EXC-213.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-214.1 | One-time code or deep link that records `chat_identity` | 0.5 |
| EXC-214.2 | Code expiry and single use | 0.5 |
| EXC-214.3 | Unlinking takes effect immediately; tests | 0.5 |

### EXC-215 Ack, resolve and snooze buttons on Telegram

Role: Dev. Estimate: 2 person-days. Depends on: EXC-192, EXC-212, EXC-214.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-215.1 | `callback_data` with a 16-byte opaque token | 0.5 |
| EXC-215.2 | Check on every callback that `from.id` is linked and has permission | 0.5 |
| EXC-215.3 | Ack, resolve and snooze actions; the message is updated | 0.5 |
| EXC-215.4 | Tests: an ack cancels steps within 5 seconds; an unlinked user is refused | 0.5 |

### EXC-216 Build and escape content for Telegram and email (N17)

Role: Sec. Estimate: 1.5 person-days. Depends on: EXC-212.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-216.1 | Per-channel content functions for Telegram and email | 0.5 |
| EXC-216.2 | Escaping and length truncation | 0.5 |
| EXC-216.3 | Set of 30 hostile payloads: no mention, fake link or HTML tag | 0.5 |

### EXC-217 Email notifier over SMTP

Role: Dev. Estimate: 2 person-days. Depends on: EXC-194.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-217.1 | SMTP sender | 0.5 |
| EXC-217.2 | Classification of temporary and permanent errors | 0.5 |
| EXC-217.3 | Contract tests against a fake SMTP server | 0.5 |
| EXC-217.4 | Delivery to a test mailbox | 0.5 |

### EXC-218 Test page command and per-send log (N11)

Role: Dev. Estimate: 1 person-days. Depends on: EXC-195.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-218.1 | CLI command that sends a test page without creating an alert group | 0.5 |
| EXC-218.2 | Per-send log: channel, result, error | 0.5 |

## E1a.5 Authentication, tokens, secrets

### EXC-225 Initial admin, argon2id passwords, login sessions

Role: Dev. Estimate: 3 person-days. Depends on: EXC-176.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-225.1 | Initial admin by CLI or one-time code; no default password | 0.5 |
| EXC-225.2 | argon2id password hashing | 0.5 |
| EXC-225.3 | Login sessions | 0.5 |
| EXC-225.4 | Cookies: HttpOnly, Secure, SameSite | 0.5 |
| EXC-225.5 | CSRF protection | 0.5 |
| EXC-225.6 | Rate limit on login attempts; tests | 0.5 |

### EXC-226 API tokens: hashing and revocation (N8, alpha part)

Role: Dev. Estimate: 1.5 person-days. Depends on: EXC-225.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-226.1 | Tokens with a prefix per type, stored hashed | 0.5 |
| EXC-226.2 | Revocation | 0.5 |
| EXC-226.3 | Test: an integration token cannot call the configuration API | 0.5 |

### EXC-227 Secret encryption module (N16)

Role: Sec. Estimate: 2.5 person-days. Depends on: M0: E0.8.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-227.1 | AES-256-GCM with a key ID | 0.5 |
| EXC-227.2 | Master key outside the database; no key, no start | 0.5 |
| EXC-227.3 | Key rotation command | 0.5 |
| EXC-227.4 | The API never returns a secret | 0.5 |
| EXC-227.5 | Test: key rotation on test data succeeds | 0.5 |

### EXC-228 Deny-by-default authorization framework, 2 roles

Role: Sec. Estimate: 2 person-days. Depends on: EXC-225.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-228.1 | Middleware that denies by default | 0.5 |
| EXC-228.2 | Policy function called in every handler; 2 roles | 0.5 |
| EXC-228.3 | CI check: an endpoint without a permission declaration turns CI red | 0.5 |
| EXC-228.4 | `contact_method` returned only to the owner and to admins | 0.5 |

### EXC-229 Authentication test over the whole API and secret leak test

Role: Sec. Estimate: 1 person-days. Depends on: EXC-226, EXC-227, EXC-228.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-229.1 | Test that walks the OpenAPI spec: no administrative endpoint returns 2xx without authentication | 0.5 |
| EXC-229.2 | Database dump after the test suite holds no raw token or secret | 0.5 |

## E1a.6 YAML configuration and `apply`

### EXC-240 Specification of the YAML configuration file and the `apply` command

Role: BA. Estimate: 1.5 person-days. Depends on: M0: E0.4.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-240.1 | Configuration blocks | 0.5 |
| EXC-240.2 | Validation rules and error messages | 0.5 |
| EXC-240.3 | A design partner team writes its own configuration from the examples | 0.5 |

### EXC-241 `apply` command from YAML (N24)

Role: Dev. Estimate: 3 person-days. Depends on: EXC-178, EXC-193, EXC-226, EXC-240.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-241.1 | Parse and validate the file; report the failing line | 0.5 |
| EXC-241.2 | Compute the changes against the API | 0.5 |
| EXC-241.3 | Preview mode | 0.5 |
| EXC-241.4 | Apply through the API, with nothing applied partially | 0.5 |
| EXC-241.5 | Test: running the same file again changes nothing | 0.5 |
| EXC-241.6 | Warning for a person on call with no verified paging channel | 0.5 |

### EXC-242 Example configuration for a 5-person team, with a golden test

Role: Dev. Estimate: 1 person-days. Depends on: EXC-241.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-242.1 | Working example: 1 team, 1 schedule, 1 policy, Alertmanager | 0.5 |
| EXC-242.2 | CI applies every example | 0.5 |

## E1a.7 Packaging and installation

### EXC-250 Distroless, non-root Dockerfile

Role: DevOps. Estimate: 1 person-days. Depends on: M0: E0.7.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-250.1 | Distroless image pinned by digest, non-zero UID, no shell | 0.5 |
| EXC-250.2 | Healthcheck through a subcommand of the binary | 0.5 |

### EXC-251 Signed multi-architecture image on `ghcr.io/<org>/<repo>`

Role: DevOps. Estimate: 1.5 person-days. Depends on: EXC-250.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-251.1 | buildx for amd64 and arm64 | 0.5 |
| EXC-251.2 | Keyless cosign signature and attestation | 0.5 |
| EXC-251.3 | Tag convention document; `docker pull` works on both architectures | 0.5 |

### EXC-252 Complete `migrate` command: migration lock, schema version check

Role: DevOps. Estimate: 3 person-days. Depends on: M0: E0.9.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-252.1 | Advisory lock and a short `lock_timeout` | 0.5 |
| EXC-252.2 | goose together with `rivermigrate` | 0.5 |
| EXC-252.3 | Auto-run only for the single-process setup | 0.5 |
| EXC-252.4 | Schema version check: stop with a clear message when too new or too old | 0.5 |
| EXC-252.5 | Test: two processes start at once, the migration runs exactly once | 0.5 |
| EXC-252.6 | Test: the version check messages | 0.5 |

### EXC-253 Expand/contract migration policy and DDL lint

Role: DevOps. Estimate: 1.5 person-days. Depends on: EXC-252.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-253.1 | Evaluate the DDL lint tool | 0.5 |
| EXC-253.2 | Rules document | 0.5 |
| EXC-253.3 | CI check for `DROP COLUMN` in the same release and for an index without `CONCURRENTLY` | 0.5 |

### EXC-254 Compose file and an `init` command that generates `.env`

Role: DevOps. Estimate: 2 person-days. Depends on: EXC-227, EXC-251, EXC-252.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-254.1 | `init` command that generates the encryption key and random passwords into `.env` | 0.5 |
| EXC-254.2 | Compose file | 0.5 |
| EXC-254.3 | Healthchecks and memory limits | 0.5 |
| EXC-254.4 | Run `init` then `up` on a clean machine | 0.5 |

### EXC-255 Container and Compose hardening

Role: Sec. Estimate: 1 person-days. Depends on: EXC-254.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-255.1 | Read-only file system; Postgres publishes no external port; no fixed credentials | 0.5 |
| EXC-255.2 | Image scan with no high-severity finding | 0.5 |

### EXC-256 Installation documentation

Role: DevOps. Estimate: 2 person-days. Depends on: EXC-254.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-256.1 | Binary plus systemd | 0.5 |
| EXC-256.2 | Compose and configuration | 0.5 |
| EXC-256.3 | Signature verification and the Renovate example | 0.5 |
| EXC-256.4 | A person who does not know the project follows it and receives a test alert | 0.5 |

### EXC-257 15-minute quickstart and its measurement

Role: BA. Estimate: 1.5 person-days. Depends on: EXC-218, EXC-256.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-257.1 | Quickstart text | 0.5 |
| EXC-257.2 | Measure on 3 first-time users, or record the actual number | 0.5 |
| EXC-257.3 | Record the measurement in the repository and fix what slowed them down | 0.5 |

## E1a.8 Basic observability, end-to-end tests, alpha hardening

### EXC-265 User stories and acceptance criteria for the alert-to-page flow

Role: BA. Estimate: 1.5 person-days. Depends on: M0: E0.4.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-265.1 | US-01 and US-02 as test scenarios | 0.5 |
| EXC-265.2 | US-03 and US-04 as test scenarios | 0.5 |
| EXC-265.3 | Review with a test author | 0.5 |

### EXC-266 Escalation decision table

Role: BA. Estimate: 1.5 person-days. Depends on: EXC-265.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-266.1 | Table: ack, no ack, a step with nobody, a person with no usable channel | 0.5 |
| EXC-266.2 | Table: steps exhausted, repeat, resolve from the source, automatic un-ack | 0.5 |
| EXC-266.3 | Point each row to a test of EXC-191 or EXC-192; no cell reads "undefined" | 0.5 |

### EXC-267 Hot path metrics on `/metrics`

Role: SRE. Estimate: 4 person-days. Depends on: EXC-152, EXC-191, EXC-195, EXC-196.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-267.1 | Metrics registry that follows the conventions | 0.5 |
| EXC-267.2 | Ingest metrics | 0.5 |
| EXC-267.3 | Inbox and queue metrics | 0.5 |
| EXC-267.4 | Engine and timer metrics | 0.5 |
| EXC-267.5 | Outbox and notifier metrics | 0.5 |
| EXC-267.6 | Channel metrics | 0.5 |
| EXC-267.7 | Test that checks names and labels | 0.5 |
| EXC-267.8 | Serve `/metrics` only on the internal listener | 0.5 |

### EXC-268 End-to-end smoke test on Compose

Role: QA. Estimate: 3 person-days. Depends on: EXC-215, EXC-254.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-268.1 | Compose test environment with a real Alertmanager and the fake Telegram | 0.5 |
| EXC-268.2 | Scenario: an alert reaches Telegram in under 10 seconds | 0.5 |
| EXC-268.3 | Scenario: ack | 0.5 |
| EXC-268.4 | Scenario: escalation | 0.5 |
| EXC-268.5 | Scenario: resolve | 0.5 |
| EXC-268.6 | Run on every PR that touches the hot path, in under 5 minutes | 0.5 |

### EXC-269 Hardening and alpha release candidate

Role: Dev. Estimate: 2 person-days. Depends on: EXC-197, EXC-229, EXC-241, EXC-257, EXC-268.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-269.1 | Close the open P0 bugs, first pass | 0.5 |
| EXC-269.2 | Close the open P0 bugs, second pass | 0.5 |
| EXC-269.3 | Release notes: "Upgrading", "back up before upgrading", the label "do not use as the only paging tool" | 0.5 |
| EXC-269.4 | Tag the alpha release candidate, flagged pre-release | 0.5 |

### EXC-270 Fix trial findings and release v0.2.0

Role: Dev. Estimate: 1 person-days. Depends on: EXC-269, EXC-271, EXC-283, EXC-285.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-270.1 | Fix the trial findings and write the go/no-go record | 0.5 |
| EXC-270.2 | Release v0.2.0 with binary, image, signature, SBOM and provenance | 0.5 |

### EXC-271 Minimal upgrade test from the alpha release candidate

Role: DevOps. Estimate: 1.5 person-days. Depends on: EXC-252, EXC-269.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-271.1 | Script: install the previous release and load sample data | 0.5 |
| EXC-271.2 | Run `migrate` and check the counts of alert groups, schedules and users | 0.5 |
| EXC-271.3 | Run on every PR that contains a migration | 0.5 |

## E1a.9 Community and alpha program

### EXC-280 Community operating cadence

Role: PM. Estimate: 1 person-days. Depends on: M0: E0.2.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-280.1 | `docs/community/cadence.md`, the monthly update template and saved replies | 0.5 |
| EXC-280.2 | Post the first monthly update | 0.5 |

### EXC-281 Guides for writing a preset and a notifier

Role: PM. Estimate: 2 person-days. Depends on: EXC-157, EXC-194.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-281.1 | Guide for writing a preset, with a working example | 0.5 |
| EXC-281.2 | Guide for writing a notifier, with a working example | 0.5 |
| EXC-281.3 | A tester finishes a preset within 1 hour | 0.5 |
| EXC-281.4 | Fix what blocked the tester | 0.5 |

### EXC-282 15 `good first issue` issues

Role: PM. Estimate: 2 person-days. Depends on: EXC-281.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-282.1 | Issues 1 to 5 | 0.5 |
| EXC-282.2 | Issues 6 to 10 | 0.5 |
| EXC-282.3 | Issues 11 to 15 | 0.5 |
| EXC-282.4 | An outside person completes one without asking further questions | 0.5 |

### EXC-283 Go/no-go criteria for alpha, beta and M1c

Role: PM. Estimate: 1 person-days. Depends on: M0: E0.10.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-283.1 | Criteria file that copies the roadmap exit criteria, split into technical and adoption criteria | 0.5 |
| EXC-283.2 | Who signs, and the decision record template | 0.5 |

### EXC-284 English design summary

Role: PM. Estimate: 3 person-days. Depends on: M0: E0.3.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-284.1 | Outline | 0.5 |
| EXC-284.2 | Scope | 0.5 |
| EXC-284.3 | Architecture after the design corrections | 0.5 |
| EXC-284.4 | Requirements A–F and N | 0.5 |
| EXC-284.5 | Hot path principles | 0.5 |
| EXC-284.6 | Review by a reader who does not read Vietnamese | 0.5 |

### EXC-285 Alpha trial program with design partner teams

Role: BA. Estimate: 5.5 person-days. Depends on: EXC-257, EXC-269.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-285.1 | Trial plan and onboarding guide | 0.5 |
| EXC-285.2 | Onboard team 1 | 0.5 |
| EXC-285.3 | Onboard team 2 | 0.5 |
| EXC-285.4 | Onboard team 3 | 0.5 |
| EXC-285.5 | Check-in, week 1 | 0.5 |
| EXC-285.6 | Check-in, week 2 | 0.5 |
| EXC-285.7 | Collect the numbers of pages sent, missed and duplicated | 0.5 |
| EXC-285.8 | Turn feedback into labeled issues, first half | 0.5 |
| EXC-285.9 | Turn feedback into labeled issues, second half | 0.5 |
| EXC-285.10 | Write the public report | 0.5 |
| EXC-285.11 | Apply the fallback rule if 3 teams are not reached | 0.5 |

### EXC-286 Alpha announcement

Role: PM. Estimate: 2 person-days. Depends on: EXC-270.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-286.1 | Post in English | 0.5 |
| EXC-286.2 | Post in Vietnamese | 0.5 |
| EXC-286.3 | 3-minute recorded demo | 0.5 |
| EXC-286.4 | Answer first-week questions within 2 working days | 0.5 |

### EXC-287 Per-release production-ready checklist

Role: SRE. Estimate: 1 person-days. Depends on: EXC-283.

| ID | Subtask | Est. |
| --- | --- | ---: |
| EXC-287.1 | Checklist with rows for dead-man, break-glass, backup and SLIs 1–5 | 0.5 |
| EXC-287.2 | Attach it to the release template | 0.5 |
