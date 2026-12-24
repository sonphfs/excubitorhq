# ADR-0012: Time source and simulated time

## Status

Proposed, 2026-12-24. This ADR prepares backlog task EXC-097 (milestone M0), which depends on EXC-093 ([ADR-0005](0005-leaderless-timers-and-periodic-work.md)). The package and the lint rules are built in EXC-116 (M0). The project has no code and no figure below is measured.

## Context

Paging is made of waits: an escalation step waits 1 to 60 minutes, a snooze expires, a lease on a notification runs out. Whether a row is due depends on what "now" is, and three clocks could answer:

- **The process clock** of each replica. Two replicas can disagree, and a container clock can be wrong by seconds or more.
- **The PostgreSQL clock.** There is one per installation, and every replica can read it.
- **Timestamps sent by an alert source.** They come from machines the project does not control.

The reviews found two problems:

- If SQL calls `now()`, a test cannot move time. Tests that say "the right person at the right minute at every step" (EXC-191) would have to wait in real time. QA stated that simulated-time tests are impossible when time lives inside PostgreSQL through `now()`.
- The architecture review decided: a `Clock` interface; the real clock reads PostgreSQL time once per tick and passes it down as a parameter; business SQL does not call `now()`; a linter enforces it.

The ingest path does not run on ticks. It stamps `received_at` on every request, and the latency target (p99 under 10 seconds) is measured from that column. EXC-097 therefore asks for the time source of every timestamp column, with `received_at` and clock skew stated explicitly.

## Decision

**One timeline.** Business time is PostgreSQL time. Every instant that is compared with another instant, or stored in a business column, is on that timeline. The process wall clock is never read for business time.

**The `Clock` interface.** A sketch for EXC-116, not an accepted API:

```go
package clock

// Clock is the only way business code learns the time or waits.
type Clock interface {
	// Sync reads PostgreSQL time once and returns it. Loops call it
	// at the start of every tick.
	Sync(ctx context.Context) (time.Time, error)
	// Now returns the last reading, carried forward by the process's
	// monotonic clock. It does not call the database.
	Now() time.Time
	// Sleep and NewTicker replace time.Sleep, time.After and time.NewTicker.
	Sleep(ctx context.Context, d time.Duration) error
	NewTicker(d time.Duration) Ticker
}
```

**How each role gets the time.**

| Caller | How | Why |
| --- | --- | --- |
| Loops of `engine` and `notifier`: timer scan, inbox batch, outbox claim, periodic work | `Sync` once at the start of the tick. The value is passed down as an argument and into SQL as a bind parameter, for example `due_at <= $1` | One instant for the whole tick; all replicas compare against the same clock |
| `ingest`, for `received_at` | `Now` at the moment the request body has been read | No database round trip per request; see the skew table |
| `api`, for a write request | `Now` once per request; the same value for every row the request writes | One instant per action |
| `notifier`, when it records a provider result | `Now` at that moment | The send can take seconds; the tick value would be stale |
| Pure packages: `schedule`, `escalation`, `routing` | They receive the instant as an argument and never ask a `Clock` for the time | Thousands of scenarios per second, with no clock at all |

The real clock refreshes its reading on every `Sync`, on every ingest batch flush, and otherwise at least once per second (proposed). The reading is placed at the midpoint of the query's round trip.

**Rules that a machine can check.**

| Rule | Statement | Source |
| --- | --- | --- |
| T1 | Lint blocks `time.Now`, `time.Sleep` and `time.After` outside the `clock` package | EXC-116 |
| T2 | Lint also blocks `time.Since`, `time.Until`, `time.Tick`, `time.NewTimer`, `time.NewTicker` and `time.AfterFunc` | Proposed here |
| T3 | CI fails when business SQL contains `now()` or `CURRENT_TIMESTAMP` | EXC-116 |
| T4 | The same check covers `clock_timestamp()`, `statement_timestamp()`, `transaction_timestamp()`, `LOCALTIMESTAMP`, `CURRENT_DATE` and `CURRENT_TIME`, and it covers column defaults and triggers in migrations | Proposed here |
| T5 | Every column that holds an instant is `timestamptz` and has a declared source from the table below. A schema check fails on a column without one | Proposed here |

The one statement that reads the database clock lives in the `clock` package. Deadlines for I/O (context timeouts, HTTP and database timeouts) and the timestamps of logs, metrics and traces use the Go runtime clock. They are not business time.

**Time source of each timestamp column.** Column names are fixed by schema v0 (EXC-103). The table lists the columns the design documents name and the classes every other column must fall into.

| Column | Written by | Time source |
| --- | --- | --- |
| `alert_event.received_at` | `ingest` | `Now` when the request body has been read: PostgreSQL time carried forward |
| Processed marker on `alert_event` | `engine` | Tick time of the batch |
| `alert_group` first and last event times | `engine` | Copied from `received_at` of the event |
| `alert_group` acknowledged, snoozed and resolved times | `api` or `engine` | Request time for a responder's action; tick time for a transition made by the engine |
| `alert_group_timer.due_at` | `engine` or `api` | Computed: the time of the transition that creates the timer, plus the wait |
| `alert_group_timer.executed_at` | `engine` | Tick time of the scan that claimed the row |
| `notification` created time | `engine` | Tick time; the same value as the transition that caused it |
| `notification.lease_expires_at` | `notifier` | Computed: tick time of the claim, plus the lease length |
| `notification` attempt, sent and failed times | `notifier` | `Now` when the provider's answer is recorded |
| `notification` next attempt time | `notifier` | Computed: the time above, plus the backoff or the provider's `retry_after`, which is a duration |
| Group event log (EXC-160) and `oncall_shift_log` ([ADR-0013](0013-on-call-schedule-algorithm-and-shift-log.md)) | `engine` or `api` | The same value as the change the row records |
| Start and end of a silence, maintenance window or override | User | Given by the user as an instant, validated, stored as given |
| Expiry of a session, API token, chat link code or `idempotency_key` | `api` | Computed: request time, plus the lifetime |
| Lease of the Telegram consumer ([ADR-0018](0018-chat-model-telegram-and-slack.md)) | `api` | Computed: tick time, plus the lease length |
| `audit_log` time; created and updated times of configuration rows | `api` | Request time. No column default and no trigger |
| Timestamps inside a payload or a normalized alert | Alert source | Stored as data. Never used for ordering, timers or measurements |
| Timestamps returned by a channel provider | Provider | Stored as data, for reconciliation only |
| Tables of River and goose | The library | The library's own. Exempt from the rules |

Schedule rules are stored in local time with an IANA time zone (design correction D11). They are not instants and belong to [ADR-0013](0013-on-call-schedule-algorithm-and-shift-log.md).

**Clock skew.**

| Situation | Effect on stored times | Handling |
| --- | --- | --- |
| The process clock differs from PostgreSQL | None | The process clock is not read for business time. Task EXC-544 (M1c) compares the two and warns above 2 seconds |
| Two `ingest` replicas with different clocks | None | Both stamp `received_at` on the PostgreSQL timeline |
| The monotonic clock drifts between two readings | An error that grows with the age of the reading | The reading is refreshed at least once per second. A reading older than a limit (proposed: 10 seconds) is not used; the caller syncs first |
| The reading itself is late because of the network | Uncertain by at most half the round trip | Midpoint rule. A reading whose round trip exceeds a limit is thrown away (limit set in EXC-116) |
| PostgreSQL cannot be reached | No reading | Ingest cannot commit either and returns 503 (PostgreSQL failure model, EXC-099) |
| The PostgreSQL clock steps back, for example after a failover to a host with a different clock | Timers fire late by the size of the step, and leases last longer | Not corrected. A process never returns an instant earlier than one it already returned (proposed). Database hosts must keep their clocks synchronized; the installation documents say so |
| A source sends a wrong timestamp | None | Source timestamps are data only |

Two events stamped by different replicas within the error of their readings have no defined order. [ADR-0007](0007-deduplication-fingerprint-and-event-ordering.md) states the same limit.

**Simulated time.** The package has a fake clock with `Set` and `Advance`. `Sync` and `Now` return the fake instant, and tickers fire when the test advances it. Because no SQL reads a clock, advancing the fake clock makes rows due in a real test database. EXC-116 requires a sample test that advances 30 minutes and runs in under 1 second; EXC-159 advances 100 days. No configuration setting selects the fake clock in `serve` (proposed).

### Open points

- The refresh period, the maximum age of a reading and the round-trip limit are proposals. EXC-116 sets them.
- The cost of one `Sync` per tick per loop is not measured. EXC-091 does not cover it.
- Whether `received_at` should be taken earlier, when the first byte of the request arrives, instead of after the body is read. The latency target is measured from this column, so the choice changes the published number slightly.
- The table above names classes, not every column. The draft [schema v0](../design/schema-v0.md) has 85 `timestamptz` columns. Some have no row here yet, for example `escalation_run.started_at` and `ended_at`, `chat_identity.linked_at`, `contact_method.verified_at`, the `revoked_at` and `disabled_at` columns, `silence.cancelled_at`, and `starts_at`, `ends_at` and `recorded_at` of `oncall_shift_log`, where the first two come from the schedule calculator and not from the change. The check of rule T5 needs the complete mapping; it is written with EXC-116.

## Consequences

- Escalation, snooze, silence expiry and partition maintenance can be tested with simulated time, at the speed of the test and not of the wall clock.
- A replica with a wrong clock still pages at the right time. The skew shows up only in its logs and in the EXC-544 metric.
- The latency target runs from `received_at` to the send, and both ends are on one timeline.
- Every query that needs the time takes one more parameter, and every function between the loop and the query passes it down.
- Correct time now depends on the database host's clock. A step of that clock delays timers and is not hidden by the application.
- SQL written by hand in a console, or a future migration, can still call `now()`. Only the CI checks prevent it in the repository.
- An idle process sends one small query per second to keep its reading fresh.

## Alternatives considered

| Alternative | Why it was not chosen |
| --- | --- |
| `now()` inside business SQL | Tests cannot move time (QA finding) |
| The process clock everywhere | Replicas disagree. A lease judged by a fast clock is taken over early, which sends a duplicate |
| `received_at` as a column default set by PostgreSQL | The one column that ingest tests, latency tests and the 100-day partition test must control would be outside the `Clock` |
| One database query per ingest request to read the time | A round trip on every request of the path with the highest rate |
| Faking the clock under the database or the operating system in tests | Slow, global to the test run, and fragile across PostgreSQL versions |
| Ordering by the timestamps a source sends | Source clocks are not under the project's control |
| Logical or hybrid clocks | Solve ordering across several databases; there is one PostgreSQL |
