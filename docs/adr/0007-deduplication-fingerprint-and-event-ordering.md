# ADR-0007: Deduplication, fingerprint and event ordering

## Status

Proposed, 2026-12-24. This ADR prepares backlog task EXC-094 (milestone M0), which accepts it together with ADR-0006 and ADR-0008 after the project owner approves decision Q7, due 2027-01-15. The implementation came with task EXC-158 (2026-12-25): `internal/store/group.go` and `internal/store/queries/group.sql`. Nothing below is measured.

## Context

Requirement A3 says that alerts with the same fingerprint are merged into one alert group and only raise a counter, so 1,000 identical alerts give one page.

The original flow checked whether an open group existed and then created one. The architecture review found two faults (design correction D6):

- **Check, then act.** Two workers that handle two events with the same fingerprint at the same moment both see no open group. Both create one. Two groups mean two pages.
- **No order.** Independent workers can process a `resolved` event before the `firing` event it answers. The group then stays open after the source has closed it.

A3 also says that an alert with the same fingerprint that arrives within 5 minutes after a resolve reopens the old group, to guard against flapping. After that, a new group is created. The state diagram in the [system analysis](../../system-analysis.md) does not show this edge yet.

## Decision

**Fingerprint.**

- The `engine` role computes the fingerprint when it normalizes the event with the integration's mapping ([ADR-0032](0032-alert-source-integration-model.md)). Ingest does not compute it.
- By default it is a hash of the set of labels the mapping selects (A3). A mapping may produce its own value.
- Proposed, because the sources do not fix it: SHA-256 over the label names and values, sorted by name and length-prefixed, written as lowercase hex. The integration is not part of the hash, because the unique index already has it.
- An alert without labels is identified by its title. Otherwise all such alerts of an integration would be one group, and only the first would page (EXC-155).
- A fingerprint from a mapping that is longer than 256 bytes is replaced by its SHA-256. To cut it could make two alerts one.
- A fingerprint has meaning only inside one integration. The same value from two integrations gives two groups.

**One open group per fingerprint.** A partial unique index makes a second open group impossible, whatever the workers do. Table and column names are fixed by schema v0 (EXC-103); the shape is:

```sql
CREATE UNIQUE INDEX alert_group_open_fingerprint_key
    ON alert_group (organization_id, integration_id, fingerprint)
    WHERE status <> 'resolved';

INSERT INTO alert_group
    (organization_id, integration_id, fingerprint, status, event_count, last_event_at)
VALUES ($1, $2, $3, 'firing', 1, $4)
ON CONFLICT (organization_id, integration_id, fingerprint) WHERE status <> 'resolved'
DO UPDATE SET event_count  = alert_group.event_count + 1,
              last_event_at = EXCLUDED.last_event_at;
```

"Open" means firing, acknowledged or snoozed. For a firing event the engine applies the reopen rule below first and runs this statement when no group is reopened. A group shows the title, the severity and the labels of its last firing event. The first event sets `event_count` to 1, so 1,000 events give 1,000. Timestamps are parameters, never `now()` ([ADR-0012](0012-time-source-and-simulated-time.md)).

**What one event does.** The engine handles an event, its group and its notification in one transaction, together with up to 99 other events of the integration. The outcome depends on the event status and on the newest group with that fingerprint.

| Event status | An open group exists | Newest group resolved less than 5 minutes before | Otherwise |
| --- | --- | --- | --- |
| `firing` | `event_count` + 1. The state does not change. No new page | Reopen: the same row returns to firing, `event_count` + 1, a new escalation run starts | Create a group in firing. Step 1 notifications are created in the same transaction ([ADR-0005](0005-leaderless-timers-and-periodic-work.md)) |
| `resolved` | The group goes to resolved and its pending timers are deleted | Nothing changes | No group is created (proposed) |

In every cell the event row is kept and marked as processed, and each state change adds a row to the group event log (EXC-160).

```mermaid
flowchart TD
    ev(["Next event of the integration,<br/>in arrival order"]) --> st{"Event status?"}
    st -->|"resolved"| rs{"Open group with<br/>this fingerprint?"}
    rs -->|"yes"| close(["Group to resolved.<br/>Delete pending timers"])
    rs -->|"no"| noop(["Keep the event.<br/>Change nothing"])
    st -->|"firing"| old{"Newest group resolved<br/>less than 5 minutes before?"}
    old -->|"yes"| reopen(["Reopen the same group.<br/>New escalation run"])
    old -->|"no"| up["INSERT ... ON CONFLICT<br/>on the partial unique index"]
    up --> hit{"Open group<br/>already there?"}
    hit -->|"yes"| count(["event_count + 1.<br/>No new page"])
    hit -->|"no"| create(["New group in firing.<br/>Step 1 in the same transaction"])
```

**Reopen within 5 minutes.**

- The window runs from the group's `resolved_at` to the `received_at` of the new firing event. For a resolve by the source, `resolved_at` is the `received_at` of its event, so an engine that is behind changes nothing.
- A group is reopened only if no other group with the fingerprint is open. Two would be against the index.
- Reopening changes the existing row back to firing. The partial unique index then covers it again, so a concurrent insert for the same fingerprint cannot create a second group.
- A reopened group starts a new escalation run. The escalation run is part 2 of the idempotency key, so the new page is not blocked ([ADR-0006](0006-notification-delivery-semantics-and-idempotency-key.md)).
- The window applies to a resolve by the source and to a resolve by a responder alike.
- 5 minutes is the default from A3. It is a design value. Task EXC-562 reviews it with design partner teams.
- The edge `resolved -> firing` is added to the full transition table that [ADR-0008](0008-alert-group-state-machine-silence-snooze.md) requires.

**Ordering per integration.** Three rules that tests can check:

1. At any moment at most one engine worker processes events of a given integration. Different integrations are processed in parallel.
2. Within an integration, events are processed in arrival order: by event id, which the database gives when it stores an event. Two events whose ingest transactions overlapped in time have no defined order.
3. An event that was committed is never skipped, including one whose ingest transaction committed late.

Mechanism for rule 1: the engine locks the row of the integration with `FOR NO KEY UPDATE SKIP LOCKED` at the start of each batch transaction. It works behind PgBouncer in transaction mode. An advisory lock was proposed first; the row lock needs no key and takes the integration and its settings in one query.

Arrival order is the only order. The engine does not reorder events by timestamps inside the payload, because source clocks are not trusted ([ADR-0012](0012-time-source-and-simulated-time.md)).

**A payload that cannot be read** has no fingerprint and no group. Each one pages. In a group, only the first would page until somebody closes the group, and a source with a broken mapping could then hide a real alarm.

**Out of scope here.** Grouping alerts with different fingerprints by label and time window (the second half of A3) is task EXC-306 in M1b. Silences do not change deduplication: `suppressed` is a flag checked when a notification would be created ([ADR-0008](0008-alert-group-state-machine-silence-snooze.md)).

### Open points

- **How a processed event is marked.** Two candidates. (a) A marker on the event row: no committed event can be skipped, but every event costs one update on `alert_event`. (b) A cursor per integration: one update per batch, but a transaction that commits late can fall behind the cursor and be skipped unless the reader also waits for older transactions to finish. Proposed: (a), because it meets rule 3 with no extra condition. EXC-091 measures the batched inbox; the choice is confirmed or changed with those numbers, which do not exist yet.
- **Batch size.** A setting. Its default comes from EXC-091.
- **An event that keeps failing.** It blocks only its own integration. Whether it is set aside after a number of attempts is not decided.
- **A source that never sends a resolve.** Its group stays open, so the same alert does not page again. Until people can resolve a group (EXC-215), nothing else closes it.
- **Many payloads that cannot be read.** Each pages, so a broken source can send many messages. EXC-357 limits a source, not these messages.
- **Reopen window per integration.** The sources give one default and do not say whether it can be set per integration.

## Consequences

- The alpha gate becomes testable: 1,000 events with one fingerprint, sent in parallel through two replicas, give 1 group, 1 page and a counter of 1,000 (EXC-197).
- The unique index is the guarantee. Ordering is a second layer on top of it. If the ordering lock fails, a duplicate group is still impossible.
- A slow or failing integration delays only its own events.
- One very busy integration is processed by one worker at a time. Its throughput is bounded by the batch speed, which is not measured.
- A source that sends `resolved` before `firing` leaves a firing group until the next `resolved`. The test of EXC-158 ("events out of order still give the right state") is read here as: events given to workers in any order are still processed in arrival order.
- A flapping alert reopens one group instead of opening many. It still pages on each reopen.
- A resolved group can return to firing, so "resolved" is final only after the window has passed. Reports that count groups must take this into account.
- The state diagram and the note "a later event with the same fingerprint opens a new alert group" in the system analysis need the 5-minute edge. That edit belongs to task EXC-031.

## Alternatives considered

| Alternative | Why it was not chosen |
| --- | --- |
| Look for an open group, then insert (original design) | Two workers create two groups: two pages for one alert |
| An advisory lock per fingerprint, no unique index | Correctness would depend on every code path taking the lock. An index cannot be forgotten |
| A unique index over all groups, resolved ones included | A fingerprint could have only one group ever. History of earlier occurrences would be lost |
| One engine worker for all integrations | Gives order, but one slow integration delays every other one |
| Reorder by the timestamps in the payload | Source clocks are not trusted, and not every source sends a timestamp |
| Always open a new group after a resolve | A flapping alert produces a new group and a new page each time; contradicts A3 |
| Always reopen the old group, with no time limit | Unrelated occurrences weeks apart would merge, and time to acknowledge would be wrong |
| Unique per organization, without `integration_id` | Two sources that produce the same value would merge. The default fingerprint already includes the integration |
| Compute the fingerprint in ingest | Puts mapping cost before the 202 reply. Ingest only writes and commits ([ADR-0003](0003-hot-path-queue-on-domain-tables.md)) |
