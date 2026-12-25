# ADR-0008: Alert group state machine, silence and snooze

## Status

Proposed, 2026-12-24. Acceptance is tracked by task EXC-094 (milestone M0) and requires the project owner's approval of decision Q7, due 2027-01-15. The alert group and its event log exist in code since EXC-158 and EXC-160, acknowledgement and snooze since EXC-191 and EXC-192 (`internal/store/respond.go`); silence does not yet.

## Context

In the original processing flow, step 5 marked a silenced event as suppressed and stopped. The alert group was only created in step 7. Requirement A4 says that when a silence expires and the alert is still firing, someone must be paged within 60 seconds. With the original flow nothing exists to page: no group was created, so there is no state to return to.

Maintenance windows have the same problem. Snooze and acknowledgement expiry also need a defined way back to firing.

## Decision

Silence and maintenance are states of an alert group, not a filter in front of it.

- An alert group is always created, including for a silenced alert.
- `suppressed` is a flag on the group. It is evaluated at the moment a notification would be created, not at ingest.
- A suppressed group stays visible in lists and in the API.
- Expiry of a silence or a maintenance window is a timer row of its own kind in `alert_group_timer` (see [ADR-0005](0005-leaderless-timers-and-periodic-work.md)). When it fires and the group is still firing, escalation starts.
- Snooze expiry and acknowledgement expiry use the same timer table and return the group to firing.
- The ADR is accepted only with a complete state transition table for alert group and notification. Every edge of that table gets a test.

Delivery by milestone: the suppressed flag is in the model from M1a (EXC-158). Silence and maintenance windows (A4) ship in M1b (EXC-305).

## Consequences

- A4 becomes testable with a fake clock: silence expires while the group is firing, and a page goes out within 60 seconds.
- Silenced alerts still create rows. The saving is in notifications, not in storage.
- An append-only event log per alert group records every transition with actor and time, so time to acknowledge can be computed with one query (EXC-160).
  - The first page of each time that a group fires is logged too, when it is sent. Time to acknowledge runs from there to the first acknowledgement, and a reopened group can have several. A message that the alert is over is not a page.
  - Events that only raise the counter are not logged. They are in `alert_event`.
- When an escalation step points to a person with no usable paging channel, the engine moves to the next step at once and tells the team's shared channel.
- No edge of the state machine may send a duplicate; this is checked together with [ADR-0006](0006-notification-delivery-semantics-and-idempotency-key.md).

## Alternatives considered

| Alternative | Why it was not chosen |
| --- | --- |
| Stop before creating the group (original step 5) | Nothing is left to page when the silence expires; A4 cannot be met |
| Drop silenced events at ingest | Loses the record that the alert happened; same A4 failure |
