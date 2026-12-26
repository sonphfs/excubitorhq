# Requirements N8 to N25: specification and acceptance criteria

**Status: Proposed; needs approval by the project owner.** Written on 2026-12-24 to prepare backlog tasks EXC-043 (N8 to N12) and EXC-044 (N13 to N25), both in milestone M0. The project is in the design stage and has no code, so no criterion below has been run.

## How to read this page

- Part 1 specifies N8 to N12 in full, as EXC-043 asks: a specification and acceptance criteria for each.
- Part 2 gives each of N13 to N25 a description, a source, a milestone and at least one acceptance criterion, as EXC-044 asks.
- Criteria use the Given/When/Then form and the columns of [acceptance-criteria.md](acceptance-criteria.md): ID, Release, Given, When, Then, Source, Task.
- "Proposed" in the Source column marks a detail that the sources do not decide. It needs the owner's approval with this page.
- Every number (30 seconds, 90 seconds, 1 MiB and so on) is a design target copied from the sources. None is a measurement.
- The time limits are tested with the fake clock of the test framework (EXC-116) unless a criterion says "real".

Sources used: [implementation-analysis.md](../implementation-analysis.md) sections 3, 4, 6 and 9; [backlog.md](../backlog.md); [ROADMAP.md](../../ROADMAP.md); [threat-model.md](../threat-model.md); [system-analysis.md](../../system-analysis.md); [requirements-and-differentiators.md](../../requirements-and-differentiators.md); ADR-0018, ADR-0030 and ADR-0031 in [adr/](../adr/README.md).

## Where the requirements are defined

All 18 requirements are defined in implementation-analysis.md section 3, "What changed in the requirement set". The table below copies the definition and adds the backlog tasks that name the requirement in their title or text.

| Code | Definition (implementation-analysis.md, section 3) | Raised by | First release | Tasks that name it |
| --- | --- | --- | --- | --- |
| N8 | Local accounts, sessions, API tokens; deny-by-default authorization with 2 roles | BA, Dev, Security | M1a; token scopes and expiry at M1b | EXC-226 |
| N9 | Verified linking of chat accounts; every chat action checks identity and permission | BA, Architecture, Security | M1a (Telegram), M1b (Slack) | EXC-214 |
| N10 | Self-monitoring: a canary through the whole hot path every 30 seconds, a dead-man ping to an external check, `/metrics` | BA, SRE, Architecture | M1a (`/metrics`), M1b | EXC-355 |
| N11 | A test-page command and a log of every send attempt | BA | M1a (command), M1c (web) | EXC-218, EXC-456 |
| N12 | Upgrade, backup and restore: a `migrate` command, expand/contract rules, automated upgrade tests, a restore drill | BA, DevOps, QA | M1a (command), M1b | None by code; EXC-252, EXC-253, EXC-271, EXC-411, EXC-414 by content |
| N13 | Behavior when PostgreSQL is down: 503, a break-glass channel, storm protection after an outage, `--after-restore` | SRE | M1b | EXC-356 |
| N14 | A single outbound HTTP client that blocks SSRF | Security, Architecture | M1b | EXC-330, EXC-101, EXC-515 |
| N15 | Ingest limits: body size, JSON depth, rate, trusted proxies | Security, SRE | M1a (body size), M1b | EXC-357 |
| N16 | Secret and token handling: envelope encryption, hashed tokens, header transport, rotation, log masking | Security, Architecture | M1a | EXC-227 |
| N17 | Per-channel message rendering and escaping; no raw markup from users | Security, Architecture | M1a | EXC-216, EXC-318 |
| N18 | Immutable logs: `oncall_shift_log` and an alert group event log | Architecture | M1a | EXC-160 |
| N19 | A signed fallback acknowledge link in every notification | SRE, Security | M1c (ntfy uses it at M1b) | EXC-545 |
| N20 | Deployment profiles (Single, HA; S, M, L), reference SLOs, 5 SLIs built into the binary | SRE | M1b | EXC-430 |
| N21 | Releases: a two-week train; artifacts signed with keyless cosign, SBOM, provenance; SLSA Build L2 claimed | DevOps, Security | M0 | None by code; EXC-075, EXC-080 to EXC-084, EXC-950 by content |
| N22 | No telemetry; no outbound request unless the installer configured one | BA, Security | M0 (commitment), M1b (network test) | EXC-003, EXC-333, EXC-935 |
| N23 | The standalone Opsgenie tool: raw capture (v0.1.0), conversion to neutral JSON (v0.1.1) | BA, PM, QA | M0 | None by code; EXC-135 to EXC-144 by content |
| N24 | Declarative configuration in YAML and an `apply` command | BA | M1a | EXC-241 |
| N25 | Audit writes from beta: append-only table, database role without UPDATE or DELETE | Security | M1b | EXC-375 |

## MoSCoW by release for N8 to N25

EXC-044 asks that the MoSCoW table per release be in the repository. The full table is in implementation-analysis.md section 3, "MoSCoW by release". This extract keeps only N8 to N25; an entry in parentheses is the narrowed scope stated there.

| Release | Must | Should |
| --- | --- | --- |
| M0 Foundation (v0.1.x) | N21, N22 (commitment), N23 | |
| M1a Alpha (v0.2.0) | N8, N9 (Telegram), N11 (command), N15 (body limit), N16, N17, N18, N24 | N10 (`/metrics`), N12 (`migrate` command) |
| M1b Beta (v0.3.0) | N8 (scopes, expiry), N9 (Slack), N10, N12, N13, N14, N15, N17 (Slack), N20 (S, M), N22 (network test), N25 (as "F6 (writes, N25)") | |
| M1c Full paging core (v0.4.0) | N11 (web), N17 (voice), N20 (measured numbers) | N19 |
| M2 Incident coordination (v0.5.0) | | N19 |

N21 is a Must at every release from M0 and is not repeated in the rows (implementation-analysis.md, section 3).

## Part 1: N8 to N12 (EXC-043)

### N8 Local accounts, sessions and API tokens

Reason for the requirement: design correction D1. Phase 1 of the original design had a web UI and an API but no login.

**Specification.**

| No. | Rule | Release | Source |
| --- | --- | --- | --- |
| 1 | The first admin is created by a CLI command or by a one-time code. There is no default password and no "first visitor becomes admin" | M1a | EXC-225; [ADR-0030](../adr/0030-authentication-in-first-releases.md); threat-model.md, "Login, authorization and organization isolation" |
| 2 | Passwords are hashed with argon2id | M1a | EXC-225 |
| 3 | A sign-in creates a session. The session cookie is HttpOnly, Secure and SameSite. Requests that change state are protected against CSRF. Sign-in attempts are rate limited | M1a | EXC-225 |
| 4 | An API token has a prefix that names its type, is stored as a hash and can be revoked. Revocation takes effect on the next request | M1a | EXC-226; threat-model.md, "Integration, heartbeat and iCal tokens" |
| 5 | An integration token can only send alerts. It cannot call the configuration API | M1a | EXC-226 |
| 6 | Authorization denies by default. A policy function is called in every handler. An endpoint without a permission declaration fails CI. There are 2 roles | M1a | EXC-228 |
| 7 | A contact method (phone number) is returned only to the account owner and to admins | M1a | EXC-228 |
| 8 | No administrative endpoint returns 2xx without authentication | M1a | EXC-229; ROADMAP.md, "M1a Alpha" |
| 9 | The alpha has no web UI. Sign-in protects the API and the CLI | M1a | ADR-0030, "Consequences" |
| 10 | Personal tokens and service tokens have a scope, an expiry and a last-used time. A read-only token cannot write. An expired token is rejected | M1b | EXC-376 |
| 11 | Local accounts keep working when OIDC sign-in arrives | M1c | EXC-515 |

**Criteria.**

| ID | Release | Given | When | Then | Source | Task |
| --- | --- | --- | --- | --- | --- | --- |
| AC-N8-01 | M1a | A fresh installation made with `init` then `up` | Sign-in is tried with an empty password and with a list of common default passwords | Every attempt fails; no account exists until the admin is created by the CLI command or the one-time code | EXC-225; EXC-255 | EXC-225 |
| AC-N8-02 | M1a | A one-time code that has created the first admin | The same code is used again | It is refused and no second admin is created | EXC-225. Proposed: single use, by analogy with the linking code of EXC-214 | EXC-225 |
| AC-N8-03 | M1a | An admin with a known password | The `users` data is read from a database dump | The stored value is an argon2id hash and the raw password is not in the dump | EXC-225; EXC-229 | EXC-225, EXC-229 |
| AC-N8-04 | M1a | A successful sign-in | The response headers are inspected | The session cookie has the attributes HttpOnly, Secure and SameSite | EXC-225 | EXC-225 |
| AC-N8-05 | M1a | A valid session cookie | A state-changing request is sent with the cookie and without the CSRF proof | The request is refused and nothing changes | EXC-225 | EXC-225 |
| AC-N8-06 | M1a | An existing account | Wrong passwords are submitted repeatedly from one client | After 5 attempts the client is refused for up to 15 minutes, also with the right password | EXC-225. Proposed: the number and the period are constants (ADR-0030) | EXC-225 |
| AC-N8-07 | M1a | The whole OpenAPI spec | A test calls every operation without credentials | No administrative operation returns 2xx | EXC-229 | EXC-229 |
| AC-N8-08 | M1a | A pull request that adds an endpoint with no permission declaration | CI runs | CI fails | EXC-228 | EXC-228 |
| AC-N8-09 | M1a | An API token that works | The token is revoked and used again | The second call is refused | EXC-226 | EXC-226 |
| AC-N8-10 | M1a | An integration token | It is used on any configuration operation | The call is refused | EXC-226 | EXC-226, EXC-229 |
| AC-N8-11 | M1a | The test suite has created tokens and sessions | A database dump and the logs are searched for the raw values | No raw token and no raw session value is found | EXC-229; EXC-153 | EXC-229 |
| AC-N8-12 | M1a | Two users, neither an admin, one with a phone number | The other reads that user through the API | The phone number is not returned; the owner and an admin do receive it | EXC-228 | EXC-228 |
| AC-N8-13 | M1b | A read-only token and an expired token | The first sends a write; the second sends any request | Both are refused; a valid token's last-used time is updated after a call | EXC-376 | EXC-376; tested in EXC-435 |
| AC-N8-14 | M1b | The 2-role permission matrix and every operation of the spec | A test calls each operation as each role, and with the ID of an object the caller may not see | Each result equals the matrix; no object of another user or team is returned by guessing its ID | EXC-435 | EXC-435 |

### N9 Verified linking of chat accounts

Reason for the requirement: design correction D2. Without linking, anyone in a group can press acknowledge.

**Specification.**

| No. | Rule | Release | Source |
| --- | --- | --- | --- |
| 1 | A chat account is linked to a user by a one-time code or by a deep link. The link is recorded in `chat_identity` | M1a | EXC-214; [ADR-0018](../adr/0018-chat-model-telegram-and-slack.md) |
| 2 | The code expires and works once | M1a | EXC-214 |
| 3 | Unlinking takes effect immediately | M1a | EXC-214 |
| 4 | A button carries only an opaque 16-byte token in `callback_data`. The token is looked up in the database | M1a | EXC-215; ADR-0018 |
| 5 | Every callback checks that the sender (`from.id`) is linked and has permission | M1a | EXC-215; implementation-analysis.md, D2 |
| 6 | A press by an unlinked or unpermitted sender gets a refusal. Nothing changes and the attempt is recorded | M1a | EXC-215; ADR-0018, sequence diagram |
| 7 | An action by a linked user records that user as the actor | M1a | EXC-215 |
| 8 | A warning is raised when a person with a shift in the next 24 hours has no verified paging channel. Email does not count | M1a | EXC-178; EXC-241 |
| 9 | The same rules hold for Slack | M1b | EXC-317 |

**Criteria.**

| ID | Release | Given | When | Then | Source | Task |
| --- | --- | --- | --- | --- | --- | --- |
| AC-N9-01 | M1a | A user U and a fresh one-time code issued for U | A Telegram account sends the code to the bot | One `chat_identity` row links that Telegram account to U | EXC-214 | EXC-214 |
| AC-N9-02 | M1a | A code that has linked an account | A second Telegram account sends the same code | The link is refused and no row is created | EXC-214 ("works once") | EXC-214 |
| AC-N9-03 | M1a | A code issued and never used | The fake clock passes the code's lifetime and the code is sent | The link is refused | EXC-214 ("The code expires"). Proposed: the lifetime is 15 minutes and not a setting | EXC-214 |
| AC-N9-04 | M1a | A firing alert group and an unlinked Telegram account | The account presses ack | The account gets a refusal, the group stays firing, pending steps stay, and the attempt is recorded | ROADMAP.md, "M1a Alpha"; EXC-215; ADR-0018 | EXC-215; tested in EXC-320 |
| AC-N9-05 | M1a | A firing alert group and a linked, permitted user | The user presses ack | Pending steps are cancelled within 5 seconds and the event log names that user | ROADMAP.md, "M1a Alpha"; EXC-215 | EXC-215; tested in EXC-320 |
| AC-N9-06 | M1a | A linked user | The link is removed and the user presses a button on an earlier page | The press is refused and nothing changes | EXC-214 ("Unlinking takes effect immediately") | EXC-214 |
| AC-N9-07 | M1a | A page sent to Telegram | A callback arrives with a token that was never issued, or with `callback_data` longer than 16 bytes | The callback is refused and nothing changes | EXC-215. Proposed: derived from "holds only a 16-byte opaque token" | EXC-215 |
| AC-N9-08 | M1a | A schedule where the person on call in the next 24 hours has only email | The "who is on call" API is called, and `apply` runs on that configuration | Both return a warning that names the person | EXC-178; EXC-241 | EXC-178, EXC-241 |
| AC-N9-09 | M1b | The fake Slack, a linked user and an unlinked user | Each presses ack | Same results as AC-N9-04 and AC-N9-05 | EXC-317 | EXC-317; tested in EXC-319 |
| AC-N9-10 | M1b | The parity list of EXC-321 | It runs on both adapters with a linked and an unlinked account | The refusal and the recorded actor are the same on Slack and on Telegram | EXC-321 | EXC-321 |

### N10 Self-monitoring

Reason for the requirement: design correction D20. A heartbeat from the process loop only proves that the process is alive.

**Specification.**

| No. | Rule | Release | Source |
| --- | --- | --- | --- |
| 1 | Every metric of the observability conventions appears on `/metrics`. `/metrics` is served only on the internal listener | M1a | EXC-267; EXC-102; EXC-332 |
| 2 | A canary, a synthetic alert, travels the whole hot path every 30 seconds | M1b | EXC-355; implementation-analysis.md, D20 |
| 3 | The last step of the canary calls an external check URL (the dead-man ping) | M1b | EXC-355 |
| 4 | The canary causes no real page | M1b | EXC-355 |
| 5 | When the engine or the notifier stops, the outbound ping stops within 90 seconds | M1b | EXC-355; ROADMAP.md, "M1b Beta" |
| 6 | A missing dead-man configuration raises a warning in four places: a warning-level log at startup and periodically, a metric, the output of the configuration check CLI command, and a periodic reminder in the team's shared channel | M1b | EXC-355 |
| 7 | The external check must alert through a channel that does not pass through this system. This is a rule for the operator and is stated in the documentation | M1b | implementation-analysis.md, D20 |
| 8 | A missing dead-man configuration does not block startup. It fails the production-ready checklist. **Proposed**: this is the recommendation of the open owner decision Q11 | M1b | implementation-analysis.md, section 9, Q11; EXC-287 |
| 9 | Prometheus alert rules for a failed canary, outbox backlog and a PostgreSQL disk close to full are in the repository, each with a test and a runbook link | M1b | EXC-362 |
| 10 | The canary is also the fifth SLI of N20, and the measure of availability | M1b | implementation-analysis.md, section 6.7; system-analysis.md, "Non-functional requirements" |

| Topic | Source A | Source B | Followed here |
| --- | --- | --- | --- |
| What is sent to the external check | system-analysis.md, "Non-functional requirements": "Exposes `/metrics`; sends a heartbeat to an external check" | implementation-analysis.md, D20: "A canary: a synthetic alert every 30 seconds travels the whole hot path, and its last step calls an external check URL." | Source B. The ping is the last step of the canary, not a timer in the process loop |
| Level of `/metrics` at M1a | implementation-analysis.md, section 3: "N10 (`/metrics`)" in the Should column of M1a | backlog.md: EXC-267 has priority P0 | Source B for the scope of the alpha; see [m1a-scope.md](m1a-scope.md) |

**Criteria.**

| ID | Release | Given | When | Then | Source | Task |
| --- | --- | --- | --- | --- | --- | --- |
| AC-N10-01 | M1a | The list of metric names and labels in the observability conventions | `/metrics` is read on the internal listener after one alert has been paged | Every listed metric is present with exactly the allowed labels | EXC-267; EXC-102 | EXC-267 |
| AC-N10-02 | M1a | A running installation | `/metrics` is requested on the public listener | The request does not return the metrics | EXC-267; EXC-332 | EXC-267 |
| AC-N10-03 | M1b | A dead-man URL that points to a fake external check | The fake clock advances 10 minutes | The fake check has received one ping per 30-second cycle | EXC-355 | EXC-355 |
| AC-N10-04 | M1b | The same setup, with fake channels for every configured person | The fake clock advances 10 minutes | The fake channels have recorded no notification to any person | EXC-355 ("It causes no real page") | EXC-355 |
| AC-N10-05 | M1b | Pings arriving at the fake check | The engine role is stopped; in a second run the notifier role is stopped | In both runs the last ping arrives no later than 90 seconds after the stop | ROADMAP.md, "M1b Beta"; EXC-355 | EXC-355; tested in EXC-391 |
| AC-N10-06 | M1b | An installation with no dead-man URL | The process starts and the fake clock advances past one reminder period | The process runs, and the warning is found in the startup log, in the periodic log, in a metric, in the output of the configuration check command and in the team's shared channel | EXC-355; Q11 (Proposed: startup is not blocked) | EXC-355 |
| AC-N10-07 | M1b | The alert rule file of the repository | `promtool test rules` runs in CI | The rule for a failed canary fires in its test, and every rule has a runbook link | EXC-362 | EXC-362 |
| AC-N10-08 | M1b | The production-ready checklist | It is run on an installation with no dead-man URL | The dead-man row fails | EXC-287; EXC-418; Q11 (Proposed) | EXC-287, EXC-418 |

### N11 Test page and delivery log

**Specification.**

| No. | Rule | Release | Source |
| --- | --- | --- | --- |
| 1 | A CLI command sends a test page to one person through a configured channel | M1a | EXC-218 |
| 2 | A test page creates no real alert group | M1a | EXC-218 |
| 3 | A log records every send attempt: the channel, the result and the error. It covers real pages and test pages | M1a | EXC-218; implementation-analysis.md, section 3 ("a log of every send attempt") |
| 4 | The quickstart ends with a test page that arrives | M1a | EXC-257; ROADMAP.md, "M1a Alpha" |
| 5 | The web UI shows the log and can send a test page | M1c | EXC-456 |

**Criteria.**

| ID | Release | Given | When | Then | Source | Task |
| --- | --- | --- | --- | --- | --- | --- |
| AC-N11-01 | M1a | A person P with a linked Telegram account and the fake Telegram | The test-page command is run for P on the Telegram channel | The fake Telegram receives one message addressed to P, and the number of alert groups is the same before and after | EXC-218 | EXC-218 |
| AC-N11-02 | M1a | The test page of AC-N11-01 | The log is read | It has one record for the send, with the channel and a successful result | EXC-218 | EXC-218 |
| AC-N11-03 | M1a | A fake channel that fails twice and then accepts | A page is sent | The log has three records, two with the error and one successful | implementation-analysis.md, section 3 ("every send attempt"); EXC-218; EXC-194 | EXC-218 |
| AC-N11-04 | M1a | A person with no configured channel | The test-page command is run for that person | The command exits with a non-zero status and a message that names the missing channel; nothing is sent | Proposed; derived from EXC-218 ("through a configured channel") | EXC-218 |
| AC-N11-05 | M1a | A test page and a real page have been sent | The log is read | A reader can tell the test page from the real page | Proposed; derived from EXC-218 ("without creating a real alert group") | EXC-218 |
| AC-N11-06 | M1a | The log after the test suite | It is searched for raw tokens and secrets | None is found | EXC-229 | EXC-229 |
| AC-N11-07 | M1c | The web UI and an admin | The admin sends a test page from the web UI and opens the send log | The page arrives on the fake channel and the log shows the send and its result | EXC-456 | EXC-456 |

Measured with people, not automated: on a clean machine `init` then `up` reaches a test page within 15 minutes, for 3 first-time users (EXC-257).

### N12 Upgrade, backup and restore

Reason for the requirement: design correction D7. Migrations at startup, two replicas and a high availability target cannot hold together. The decisions are in [ADR-0031](../adr/0031-database-migrations.md).

**Specification.**

| No. | Rule | Release | Source |
| --- | --- | --- | --- |
| 1 | Migrations run with an explicit `migrate` command. `serve` does not migrate, except in the single-process installation | M1a | EXC-252; ADR-0031 |
| 2 | `migrate` takes an advisory lock and uses a short `lock_timeout` | M1a | EXC-252 |
| 3 | A binary that finds a schema too new or too old stops with a clear message | M1a | EXC-252 |
| 4 | Expand and contract: a release may add; removal comes in a later release. CI blocks `DROP COLUMN` in the same release and an index created without `CONCURRENTLY` | M1a | EXC-253 |
| 5 | From the alpha release candidate, every pull request with a migration runs a minimal upgrade test from the previous release | M1a | EXC-271; ROADMAP.md, "M1a Alpha" |
| 6 | Release notes carry an "Upgrading" section and a "back up before upgrading" section | M1a | EXC-269 |
| 7 | Binary N-1 runs correctly on schema N. Alerts sent during an upgrade are not lost | M1b | EXC-411 |
| 8 | A step-by-step procedure covers `pg_dump` for profile S, base backup plus WAL archiving, backup of the encryption key, and rollback | M1b | EXC-414 |
| 9 | A point-in-time restore drill meets the RTO of the profile, and the result is recorded in the repository | M1b | EXC-414; ROADMAP.md, "M1b Beta" |
| 10 | Rollback means binary N-1. Data rollback means restoring a backup. Rolling upgrades are not promised before M3 | M1b | implementation-analysis.md, section 6.6; ROADMAP.md, "Versions and labels" |

| Topic | Source A | Source B | Followed here |
| --- | --- | --- | --- |
| Level of the `migrate` command at M1a | implementation-analysis.md, section 3: "N12 (`migrate` command)" in the Should column of M1a | backlog.md: EXC-252 has priority P0. ROADMAP.md, "M1a Alpha": "A minimal upgrade test passes from the release candidate onward (EXC-271)" | Source B for the scope of the alpha; see [m1a-scope.md](m1a-scope.md) |
| Recovery targets | system-analysis.md, "Non-functional requirements": "RPO under 1 minute, RTO under 5 minutes with a Postgres standby" | implementation-analysis.md, D8: "The HA profile recommends one synchronous standby (RPO 0). The Single profile's RPO follows the WAL archive interval." | Source B. The RTO that the drill must meet is the one the SLO document states per profile (EXC-430); see the open points |

**Criteria.**

| ID | Release | Given | When | Then | Source | Task |
| --- | --- | --- | --- | --- | --- | --- |
| AC-N12-01 | M1a | An empty database and two `migrate` processes | Both start at the same moment | Every migration is applied exactly once and both processes exit successfully | EXC-252 | EXC-252 |
| AC-N12-02 | M1a | A database whose schema version is newer than the binary supports; in a second run, older | `serve` starts | The process exits with a non-zero status and a message that names both versions | EXC-252. Proposed: the content of the message | EXC-252 |
| AC-N12-03 | M1a | An installation with more than one process and a pending migration | `serve` starts | `serve` does not apply the migration | EXC-252 ("Auto-run is enabled only for the single-process setup") | EXC-252 |
| AC-N12-04 | M1a | A pull request that adds `DROP COLUMN` for a column still used in the same release, or an index without `CONCURRENTLY` | CI runs | CI fails | EXC-253 | EXC-253 |
| AC-N12-05 | M1a | The previous release installed, with sample data | `migrate` of the new release runs | The counts of alert groups, schedules and users are the same before and after | EXC-271 | EXC-271 |
| AC-N12-06 | M1a | A session that holds a lock on `alert_event` | `migrate` runs a statement that needs that lock | `migrate` fails after the `lock_timeout`, and ingest requests sent meanwhile still receive 202 | ADR-0031 ("A DDL statement fails fast instead of queueing ingest behind it"); EXC-252 | EXC-252 |
| AC-N12-07 | M1b | Schema N and binary N-1 | The hot path test suite runs with binary N-1 | The suite passes | EXC-411; ROADMAP.md, "M1b Beta" | EXC-411 |
| AC-N12-08 | M1b | A steady stream of alerts through two replicas | The installation is upgraded: `migrate`, then the binaries one at a time | Every alert that received 202 has its event in the database and its notification at the fake channel | EXC-411 | EXC-411 |
| AC-N12-09 | M1b | A pending migration and two replicas | Both replicas start at the same time, 50 times | The migration is never applied twice and never left half applied | EXC-411; ROADMAP.md, "M1b Beta" | EXC-411 |
| AC-N12-10 | M1b | A base backup with WAL archiving of an installation under load | The database is restored to a chosen point in time and the binary starts | The installation serves again within the RTO of the profile, and the result is recorded | EXC-414 | EXC-414 |
| AC-N12-11 | M1b | A restored database and no master key | `serve` starts | The process refuses to start | EXC-227 ("Without the key the process does not start"); EXC-414 (backup of the encryption key) | EXC-227, EXC-414 |

## Part 2: N13 to N25 (EXC-044)

### N13 Behavior when PostgreSQL is down

| Item | Content |
| --- | --- |
| Description | When PostgreSQL is unavailable, ingest answers 503 with `Retry-After: 5`. A break-glass channel, configured statically and needing no database, reports the outage and the recovery. After an outage each firing group produces one notification per person, not one per missed step. After a restore from backup, the `--after-restore` flag quarantines pending work older than 15 minutes. There is no disk buffer for ingest |
| Source | implementation-analysis.md, section 3 (N13) and D21; ROADMAP.md, "Not on the roadmap" (disk buffer) |
| Milestone | M1b, Must |
| Tasks | EXC-099 (ADR, M0), EXC-356, EXC-360, EXC-391 |

| ID | Release | Given | When | Then | Source | Task |
| --- | --- | --- | --- | --- | --- | --- |
| AC-N13-01 | M1b | A running installation with a break-glass channel | PostgreSQL is stopped and an alert is sent | Ingest returns 503 with `Retry-After: 5`, and the break-glass message arrives within 90 seconds | EXC-356; ROADMAP.md, "M1b Beta" | EXC-356; tested in EXC-391 |
| AC-N13-02 | M1b | The state after AC-N13-01 | PostgreSQL is started again | A second break-glass message reports the recovery | EXC-356 | EXC-356 |
| AC-N13-03 | M1b | Firing alert groups with pending steps | PostgreSQL stops for 10 minutes and comes back | Each group that is still firing produces exactly one notification per person | EXC-360 | EXC-360 |
| AC-N13-04 | M1b | A backup that is 2 hours old, with pending timers and notifications | The backup is restored and the binary starts with `--after-restore` | Pending work older than 15 minutes is quarantined and none of it is sent | EXC-360 | EXC-360 |

Two numbers describe the break-glass delay: D21 says the channel "reports after 60 seconds", and EXC-356 says the message "arrives within 90 seconds". They do not conflict. The test asserts the 90-second bound.

### N14 Single outbound HTTP client

| Item | Content |
| --- | --- |
| Description | Every outgoing HTTP request to a URL entered by a user goes through one client. It checks the IP at connect time, always blocks loopback, link-local and metadata addresses, blocks private ranges by default (opened only in the configuration file), and follows no redirect |
| Source | implementation-analysis.md, section 3 (N14) and D17; threat-model.md, "Outgoing HTTP" |
| Milestone | M1b, Must. Later users of the client: OIDC at M1c (EXC-515), outgoing webhooks at M2 (EXC-665, EXC-666) |
| Tasks | EXC-330 |

| ID | Release | Given | When | Then | Source | Task |
| --- | --- | --- | --- | --- | --- | --- |
| AC-N14-01 | M1b | The shared client with the default configuration | It is asked to call a loopback, a link-local, a metadata and a private address | All four calls are refused | EXC-330 | EXC-330 |
| AC-N14-02 | M1b | A host name that first resolves to a public address and then to a private one | The client connects | The connection to the private address is refused | EXC-330 ("DNS rebinding") | EXC-330 |
| AC-N14-03 | M1b | A public server that answers with a redirect into a private range | The client calls it | The redirect is not followed | EXC-330 | EXC-330 |
| AC-N14-04 | M1b | A source file outside the client package that uses `http.DefaultClient` | Lint runs | Lint fails | EXC-330 | EXC-330 |

### N15 Ingest limits

| Item | Content |
| --- | --- |
| Description | The public ingest endpoint bounds what one request and one source can cost: body size (1 MiB by default, configurable), JSON depth, read timeouts, a token bucket per IP before authentication and per integration after it, a trusted-proxy list, and a daily byte quota per integration. Refusals use 413 and 429 with `Retry-After` |
| Source | implementation-analysis.md, section 3 (N15) and D19; threat-model.md, "Public alert ingest endpoint" |
| Milestone | M1a for the body limit, the JSON depth limit and the read timeouts (EXC-154); M1b for the rest (EXC-357). The MoSCoW table names only "N15 (body limit)" at M1a; see [m1a-scope.md](m1a-scope.md) |
| Tasks | EXC-154, EXC-357 |

| ID | Release | Given | When | Then | Source | Task |
| --- | --- | --- | --- | --- | --- | --- |
| AC-N15-01 | M1a | The default limit of 1 MiB | A larger body is sent | The response is 413 and nothing is written to the database | EXC-154 | EXC-154 |
| AC-N15-02 | M1a | The JSON depth limit | A body nested deeper than the limit is sent | The request is rejected | EXC-154 | EXC-154 |
| AC-N15-03 | M1b | Two integration tokens, A and B, each sending at a normal rate | A sends at 10 times its limit | A receives 429 with `Retry-After`, a metric counts the rejected requests, and the ingest p99 of B stays within its bound | EXC-357 | EXC-357 |
| AC-N15-04 | M1b | A daily byte quota for an integration | The integration sends more bytes than the quota in one day | Further requests receive 429 and a metric reports it | EXC-357; ROADMAP.md, "M1b Beta" | EXC-357 |
| AC-N15-05 | M1b | A trusted-proxy list that does not contain the sender | A request arrives with a forwarded-address header | The rate limit uses the connection's address, not the header | EXC-357 ("A trusted proxy list"); threat-model.md, "Public alert ingest endpoint". Proposed: the tested behavior | EXC-357 |

### N16 Secret and token handling

| Item | Content |
| --- | --- |
| Description | Secrets that must be read back (bot tokens, provider keys, SMTP credentials) are encrypted with AES-256-GCM under a master key kept outside the database; without the key the process does not start. Tokens that only need comparison are 256-bit values with a type prefix, stored as SHA-256, accepted in a header, rotated with an overlap period and masked in logs. The API never returns a secret |
| Source | implementation-analysis.md, section 3 (N16) and D16; threat-model.md, "Secret storage" and "Integration, heartbeat and iCal tokens" |
| Milestone | M1a, Must |
| Tasks | EXC-100 (ADR-0020, M0), EXC-153, EXC-226, EXC-227, EXC-229, EXC-254 |

| ID | Release | Given | When | Then | Source | Task |
| --- | --- | --- | --- | --- | --- | --- |
| AC-N16-01 | M1a | No master key in the environment | `serve` starts | The process refuses to start with a message that names the missing key | EXC-227 | EXC-227 |
| AC-N16-02 | M1a | A stored secret, for example a bot token | The object is read through the API | The secret is not in the response | EXC-227 ("The API never returns a secret") | EXC-227 |
| AC-N16-03 | M1a | Test data with secrets encrypted under key K1 | The key rotation command runs with a new key K2 | Every secret decrypts with K2 and no row still refers to K1 | EXC-227 ("Key rotation on test data succeeds"). Proposed: the tested result | EXC-227 |
| AC-N16-04 | M1a | The whole test suite has run | A database dump and the logs are searched | No raw token and no raw secret is found | EXC-229; EXC-153 | EXC-229 |
| AC-N16-05 | M1a | A rotated integration token | The old token is used after the overlap period | It is refused | EXC-153 | EXC-153 |

### N17 Per-channel message rendering

| Item | Content |
| --- | --- |
| Description | The content of a notification is built by a function per channel that escapes for that channel. Users write no raw markup and no message template. Mass mentions are neutralized and length is cut |
| Source | implementation-analysis.md, section 3 (N17) and D18; threat-model.md, "User-written CEL expressions and message content"; [ADR-0016](../adr/0016-expression-language-and-sandbox.md) |
| Milestone | M1a for Telegram and email; M1b for Slack; M1c for voice. All Must |
| Tasks | EXC-216, EXC-318, EXC-485 |

| ID | Release | Given | When | Then | Source | Task |
| --- | --- | --- | --- | --- | --- | --- |
| AC-N17-01 | M1a | The set of 30 hostile payloads | Each is paged through Telegram and through email | No rendered message contains a mention, a fake link or an HTML tag taken from the payload | EXC-216 | EXC-216 |
| AC-N17-02 | M1a | A payload whose title is longer than the channel's limit | It is paged | The message is truncated to the limit and is still accepted by the fake channel | EXC-216 ("Length is truncated") | EXC-216 |
| AC-N17-03 | M1b | The same 30 payloads, and payloads with `@channel` and `@here` | Each is paged through Slack | No mass mention is triggered and the 30 payloads pass | EXC-318 | EXC-318 |
| AC-N17-04 | M1c | A payload that contains TwiML tags | It is paged by voice | The rendered TwiML contains no voice command from the payload | EXC-485 | EXC-485 |

### N18 Immutable logs

| Item | Content |
| --- | --- |
| Description | Two append-only records exist from the alpha. `oncall_shift_log` records the shifts that took place, so editing a schedule rule does not rewrite history. The alert group event log records every state transition with the person and the time |
| Source | implementation-analysis.md, section 3 (N18) and D12 |
| Milestone | M1a, Must |
| Tasks | EXC-096 (ADR-0013, M0), EXC-160, EXC-180 |

| ID | Release | Given | When | Then | Source | Task |
| --- | --- | --- | --- | --- | --- | --- |
| AC-N18-01 | M1a | An alert group that fires, is acked by user U and is resolved | The event log of the group is read | It has one record per transition, each with the time, and the ack record names U | EXC-160 | EXC-160 |
| AC-N18-02 | M1a | The group of AC-N18-01 | One query computes the time from the first notification to the ack | The result equals the time the test set up | EXC-160 ("The MTTA of a group can be computed with one query"); requirements-and-differentiators.md, D3 (definition of MTTA) | EXC-160 |
| AC-N18-03 | M1a | A schedule with shifts already recorded in `oncall_shift_log` | The rotation rule of the schedule is changed | The recorded shifts are unchanged | EXC-180 | EXC-180 |
| AC-N18-04 | M1a | A database connection that uses the application's role | It runs UPDATE and DELETE on `oncall_shift_log` | Both statements are refused | EXC-180 | EXC-180 |

| Topic | Source A | Source B | Followed here |
| --- | --- | --- | --- |
| Where the MTTA of an alert group is computed from | requirements-and-differentiators.md, D3: "Both metrics can be reproduced with one query on `timeline_event`" | implementation-analysis.md, D12: "alert MTTA cannot be derived from the incident timeline"; fix: "an alert group event log" | Source B (EXC-160) |

### N19 Signed fallback acknowledge link

| Item | Content |
| --- | --- |
| Description | A notification carries a signed link as a second way to acknowledge when the chat platform cannot deliver the button press. The link is bound to one person and one alert group, expires, works once, can only acknowledge, and needs a confirming POST |
| Source | implementation-analysis.md, section 3 (N19); threat-model.md, "Signed ack links" |
| Milestone | Should at M1c for every notification (EXC-545, priority P1); listed again as Should at M2. The ntfy notifier uses the link from M1b (EXC-331) |
| Tasks | EXC-331, EXC-545 |

| ID | Release | Given | When | Then | Source | Task |
| --- | --- | --- | --- | --- | --- | --- |
| AC-N19-01 | M1b | A page sent through ntfy with its ack link | The link is opened with GET | No state changes | EXC-331 ("a GET changes no state") | EXC-331 |
| AC-N19-02 | M1b | The same link | The confirming POST is sent, and then sent again | The first POST acknowledges the group for the person the link is bound to; the second is refused | EXC-331 ("single use") | EXC-331 |
| AC-N19-03 | M1b | A link whose expiry has passed, and a link of another alert group | Each is confirmed with POST | Both are refused, and no group other than the link's own can ever change | EXC-331 | EXC-331 |
| AC-N19-04 | M1b | A valid link | A request tries to resolve the group through it | The group is not resolved | EXC-331 ("ack only (no resolve)") | EXC-331 |
| AC-N19-05 | M1c | Inbound traffic from Slack and Telegram is blocked | A person acknowledges through the link of a Telegram page | The group is acknowledged | EXC-545 | EXC-545 |

### N20 Deployment profiles, reference SLOs and SLIs

| Item | Content |
| --- | --- |
| Description | Two availability profiles are published: Single (1 process, 1 PostgreSQL; reference target 99.5% per month, not a commitment) and HA (2 or more replicas, PostgreSQL with a standby and automatic failover; reference target 99.95% per month). Three capacity profiles S, M and L are published separately. Five SLIs are built into the binary: ingest success; time from `received_at` to the first notification attempt (99% under 10 seconds); escalation step lateness; notification accepted by at least one channel within 60 seconds; the end-to-end canary every 30 seconds. The timestamps are stored as columns so that results can be recomputed. People who self-host own their SLO |
| Source | implementation-analysis.md, section 3 (N20), D22, D23 and section 6.7 |
| Milestone | M1b, Must, for the profiles S and M; M1c, Must, for measured numbers |
| Tasks | EXC-430, EXC-431, EXC-433, EXC-416, EXC-418 (M1b); EXC-521, EXC-543 (M1c) |

| ID | Release | Given | When | Then | Source | Task |
| --- | --- | --- | --- | --- | --- | --- |
| AC-N20-01 | M1b | A database with 30 days of generated events and notifications whose timestamps are known | The SLI print command runs | It prints the five SLIs, and each value matches the histogram of the same data within one bucket | EXC-433 | EXC-433 |
| AC-N20-02 | M1b | The schema of the release | The columns are listed | `received_at`, `first_attempt_at`, `due_at` and `executed_at` exist | EXC-433 | EXC-433 |
| AC-N20-03 | M1b | The reference HA deployment under load | The PostgreSQL primary fails over | Ingest is interrupted for under 2 minutes and no alert that received 202 is lost | EXC-416 | EXC-416 |
| AC-N20-04 | M1b | The beta release candidate | The production-ready checklist is run | The row "SLIs 1–5 have measurements on the release candidate" passes | EXC-418; ROADMAP.md, "M1b Beta" | EXC-418 |
| AC-N20-05 | M1c | The benchmark command and the hardware of profile S, and then of M | The command runs once | It produces a result file with the measured numbers, whether they meet the targets or not | EXC-521; EXC-526 | EXC-521 |

| Topic | Source A | Source B | Followed here |
| --- | --- | --- | --- |
| Where the latency SLI starts | requirements-and-differentiators.md, "Non-functional requirements": "From the moment 202 is returned to the moment the request is sent to the channel provider" | system-analysis.md, "Non-functional requirements": "p99 latency is measured from `received_at`"; backlog.md, EXC-430: "measured from `received_at`" | Source B |

### N21 Releases

| Item | Content |
| --- | --- |
| Description | Releases follow a two-week train on Tuesdays from 2027-02-02. No release is cut when nothing changed. Every release carries a checksum file, a keyless cosign signature, an SPDX SBOM and build provenance. The project claims SLSA Build L2 and nothing higher |
| Source | implementation-analysis.md, section 3 (N21), sections 6.5 and 6.6; ROADMAP.md, "How the dates are calculated" |
| Milestone | M0, Must, and a Must at every later release |
| Tasks | EXC-075, EXC-080 to EXC-084, EXC-950 |

| ID | Release | Given | When | Then | Source | Task |
| --- | --- | --- | --- | --- | --- | --- |
| AC-N21-01 | M0 | A test tag `v*` pushed to the repository | The release workflow runs | The release has binaries for four platforms, a checksum file, `*.sigstore.json`, an SPDX SBOM and `*.intoto.jsonl` | EXC-080; EXC-081 | EXC-080, EXC-081; rehearsed in EXC-083 |
| AC-N21-02 | M0 | The artifacts of that release on a clean machine | `cosign verify` and `gh attestation verify` run as the verification guide says | Both pass | EXC-082; EXC-083; ROADMAP.md, "M0a" | EXC-082, EXC-083 |
| AC-N21-03 | M0 | The release documentation | It is searched for SLSA claims | It claims SLSA Build L2 and no higher level | EXC-081 | EXC-081 |

| Topic | Source A | Source B | Followed here |
| --- | --- | --- | --- |
| What happens in a train with no change | ROADMAP.md, "How the dates are calculated": "No release when nothing changed" | backlog.md, EXC-950: "More than 16 days without a release raises a warning." | Both. The warning is a signal to look, not a reason to cut an empty release; the project "does not inflate signals: no empty releases" (ROADMAP.md, "Project health targets") |

### N22 No telemetry

| Item | Content |
| --- | --- |
| Description | The software sends no telemetry. It makes no outbound request that the operator has not configured. Adoption is measured by public signals and an `ADOPTERS.md` file |
| Source | implementation-analysis.md, section 3 (N22) and section 6.1; threat-model.md, "Deployment defaults" |
| Milestone | M0 for the written commitment in `GOVERNANCE.md`; M1b, Must, for the network test; M6 for the same test with AI off |
| Tasks | EXC-003, EXC-333, EXC-935 |

| ID | Release | Given | When | Then | Source | Task |
| --- | --- | --- | --- | --- | --- | --- |
| AC-N22-01 | M1b | A default installation in a network that blocks and records outbound traffic | It runs for 10 minutes | No outbound connection is attempted | EXC-333 | EXC-333 |
| AC-N22-02 | M6 | The same setup with AI features present and off, which is the default | It runs for 10 minutes | No outbound connection is attempted | EXC-935 | EXC-935 |

### N23 Standalone Opsgenie tool

| Item | Content |
| --- | --- |
| Description | A command that needs no server and no PostgreSQL. Version v0.1.0 captures the raw Opsgenie API responses for users, teams, schedules, escalations, integrations and the "who was on call when" history. Version v0.1.1 converts a capture to a neutral, versioned JSON format, offline |
| Source | implementation-analysis.md, section 3 (N23); ROADMAP.md, "M0x Opsgenie raw capture tool" and "Conversion step" |
| Milestone | M0, Must: v0.1.0 (M0x) and v0.1.1 |
| Tasks | EXC-104, EXC-135 to EXC-144, EXC-057, EXC-084 |

| ID | Release | Given | When | Then | Source | Task |
| --- | --- | --- | --- | --- | --- | --- |
| AC-N23-01 | M0x (v0.1.0) | A fake Opsgenie API, an API key in an environment variable, no PostgreSQL | The capture command runs | The output directory holds the unmodified responses for the six kinds of data and a manifest file, and the files are readable by the owner only | EXC-137; ROADMAP.md, "M0x" | EXC-137 |
| AC-N23-02 | M0x (v0.1.0) | The same run with all network traffic recorded | The record and the command's output are inspected | Every request went to the Opsgenie API host, and the API key appears in no log line | EXC-137; EXC-104 | EXC-137 |
| AC-N23-03 | M0x (v0.1.0) | The command's flags | They are listed | No flag turns off TLS verification | EXC-137; ROADMAP.md, "M0x" | EXC-137 |
| AC-N23-04 | v0.1.1 | A raw capture and a blocked network | The conversion step runs | It succeeds without network, and the output validates against the JSON schema of EXC-135 | EXC-138 to EXC-140; EXC-143 | EXC-138, EXC-139, EXC-140 |
| AC-N23-05 | v0.1.1 | A capture that contains an object the converter cannot map | The conversion step runs | The report has one line for that object with the reason | EXC-141 | EXC-141 |

### N24 Declarative configuration and `apply`

| Item | Content |
| --- | --- |
| Description | The configuration of an installation can be written as YAML files and applied with one command. `apply` works through the API, is idempotent, has a preview mode, and rejects an invalid file as a whole. It is the way to configure the alpha, which has no web UI |
| Source | implementation-analysis.md, section 3 (N24) and "MoSCoW by release" (alpha has no web UI; configuration is the API plus `apply` from YAML) |
| Milestone | M1a, Must |
| Tasks | EXC-240, EXC-241, EXC-242 |

| ID | Release | Given | When | Then | Source | Task |
| --- | --- | --- | --- | --- | --- | --- |
| AC-N24-01 | M1a | An empty organization and a valid file | `apply` runs twice | The first run creates the objects; the second run reports no change and changes nothing | EXC-241 | EXC-241 |
| AC-N24-02 | M1a | An applied file with one value edited | `apply` runs in preview mode | The output shows that one change, and the stored configuration is unchanged | EXC-241 | EXC-241 |
| AC-N24-03 | M1a | A file with one invalid entry after several valid ones | `apply` runs | The command fails, names the failing line, and none of the valid entries is applied | EXC-241 | EXC-241 |
| AC-N24-04 | M1a | A file that puts on call a person with no verified paging channel | `apply` runs | The file is applied and a warning names the person | EXC-241 | EXC-241 |
| AC-N24-05 | M1a | Every file in `examples/` | CI applies each one to a fresh installation | Every apply succeeds | EXC-242 | EXC-242 |

### N25 Audit writes

| Item | Content |
| --- | --- |
| Description | From the beta, every change made through the API writes one record to an append-only audit table: configuration, sign-in, token and secret events. The application's database role cannot update or delete the records. Each record is also printed as JSON to stdout. No secret is written. The hash chain and the audit UI come at M3 |
| Source | implementation-analysis.md, section 3 (N25) and D1; threat-model.md, "Audit log" |
| Milestone | M1b, Must, as "F6 (writes, N25)". Full audit (F6) at M3 |
| Tasks | EXC-375 (M1b); EXC-730 (M3) |

| ID | Release | Given | When | Then | Source | Task |
| --- | --- | --- | --- | --- | --- | --- |
| AC-N25-01 | M1b | Every write operation of the OpenAPI spec | A test calls each one once | Each call has produced exactly one audit record, and the same record was printed as JSON to stdout | EXC-375; threat-model.md, "Security requirements that gate each milestone", M1b | EXC-375 |
| AC-N25-02 | M1b | A database connection that uses the application's role | It runs UPDATE and DELETE on the audit table | Both statements are refused | EXC-375 | EXC-375 |
| AC-N25-03 | M1b | Writes that create a token and store a secret | The audit records are read | The records name the event and contain neither the token nor the secret | EXC-375 ("No secret is written") | EXC-375 |
| AC-N25-04 | M1b | A successful and a failed sign-in | The audit records are read | Both events are recorded | EXC-375 ("Events for configuration, login, tokens and secrets"). Proposed: the failed sign-in | EXC-375 |

## Undefined in the sources

A requirement number belongs in this table when a document refers to it and no document defines it.

| Code | Where it is mentioned | Result |
| --- | --- | --- |
| None | | Every code from N8 to N25 is defined in implementation-analysis.md section 3, "What changed in the requirement set" |

The search covered every Markdown file of the repository for the codes N8 to N25. Outside implementation-analysis.md the codes appear in backlog.md, work-breakdown.md, work-breakdown-m1a.md, design-highlights.md (N10) and requirements-and-differentiators.md (N8, N23, N25), always with the meaning of the definition table.

## Details the sources leave undefined

The requirements are defined, but these details are not. Each needs a decision before the code is written.

| No. | Requirement | Detail | What the sources say | Who decides |
| --- | --- | --- | --- | --- |
| O1 | N8 | Names and permissions of the 2 roles | "admin" is named; EXC-435 speaks of "regular members". ADR-0030 proposes `admin` and `user` with a table of permissions, built with EXC-228 | ADR on authentication (EXC-100) |
| O2 | N8 | argon2id parameters, session lifetime, sign-in rate limit | Proposed in ADR-0030, with EXC-225. There is no one-time code: the command creates the admin | ADR on authentication (EXC-100); EXC-225 |
| O3 | N8 | How a user who is not the first admin gets a first password | Not given | EXC-225 |
| O4 | N9 | Who is "permitted" to act on a page: any linked user of the organization, or only members of the owning team | ADR-0018 and EXC-215 say "linked and has permission" | ADR on authentication (EXC-100) |
| O5 | N9 | Lifetime of the linking code; how a user requests a code when the alpha has no web UI | Proposed and built: 15 minutes; `POST /telegram_link_codes` with a session | EXC-211, EXC-214 |
| O6 | N10 | Whether dead-man and break-glass are mandatory at install time | Owner decision Q11 is open; this page follows its recommendation | Project owner (Q11) |
| O7 | N10 | Period of the reminder in the team's shared channel | EXC-355 says "periodic" | EXC-355 |
| O8 | N11 | Retention of the delivery log; whether it is read through the API at M1a | Built in EXC-218: every row is kept, and the log is read with SQL. Proposed: the API comes with the web UI, and a retention period before beta | EXC-456 |
| O9 | N12 | The RTO per profile that the restore drill must meet | EXC-414 says "the RTO of the profile"; the SLO document (EXC-430) is not written | EXC-430 |
| O10 | N14 | Whether the SMTP server an admin configures falls under the outbound policy | threat-model.md lists it as a known gap; EXC-101 must state it | Threat model (EXC-101) |
| O11 | N15 | Default values of the rate limits, the JSON depth limit and the daily byte quota | Proposed and built: 100 requests a second for each integration, and for each address without a valid token, in each process, with a burst of 20 seconds; a depth of 100; 1 GiB for each integration on a UTC day, one value for all integrations | EXC-154, EXC-357 |
| O12 | N16 | Whether "envelope encryption" means a data key per secret | N16 and EXC-100 say "envelope encryption"; EXC-227 says "AES-256-GCM, with the master key outside the database, a key ID". The draft of ADR-0020 proposes a data key per secret | [ADR-0020](../adr/0020-secret-and-token-management.md) (EXC-100) |
| O13 | N18 | Whether the alert group event log is protected by the database role, like `oncall_shift_log` | EXC-180 states the role restriction; EXC-160 says only "append-only" | Schema v0 (EXC-103) |
| O14 | N19 | Lifetime of the link; behavior of link previewers on Slack and Telegram | EXC-545 marks the previewer behavior "unverified" | EXC-545 |
| O15 | N20 | Whether profile L is ever measured | EXC-431 models S, M and L; EXC-521 benchmarks S and M only | Project owner, with the benchmark specification (EXC-432) |
| O16 | N25 | The list of audited events beyond "configuration, login, tokens and secrets"; retention | Built in EXC-375: every operation of the API that changes something, a wrong password, and three commands ([ADR-0030](../adr/0030-authentication-in-first-releases.md)). Proposed: no retention period yet | Project owner |

## Changes this page suggests elsewhere

This page edits no other file. These points are reported for the owners of those files.

| File | Suggested change | Reason |
| --- | --- | --- |
| requirements-and-differentiators.md | Add N8 to N25, or link to this page from "Additional requirements" | EXC-044 asks for N13 to N25 "in the requirements document"; that document lists N1 to N7 only |
| implementation-analysis.md, section 3 | Decide whether N10 (`/metrics`) and N12 (`migrate` command) stay Should at M1a | The backlog marks their tasks P0 and the roadmap has an exit criterion on the upgrade test |
| backlog.md | Name N12, N21 and N23 in the titles of their tasks | Those three codes appear in no task title, so a search by code finds nothing |

## Approval

| Approver | Decision | Date |
| --- | --- | --- |
| Project owner (to be added) | Pending | |
