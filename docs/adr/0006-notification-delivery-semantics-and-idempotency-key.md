# ADR-0006: Notification delivery semantics and idempotency key

## Status

Proposed, 2026-12-24. Acceptance is tracked by task EXC-094 (milestone M0) and requires the project owner's approval of decision Q7, due 2027-01-15. The outbox has its states, lease and retries (EXC-113); the idempotency key exists since EXC-191 (2026-12-25) as the unique index `notification_idempotency_key`, and the check before a send since EXC-195.

## Context

The original design promised "no duplicate sends" and enforced it with a unique key of four parts: alert group, escalation step, person, channel. The architecture review found two faults.

**The key causes missed pages.** An escalation policy may repeat up to 5 times, and an alert group can return to firing after an acknowledgement or a snooze expires. With a four-part key, the unique constraint blocks the notification of the second loop. Nobody is paged the second time.

**The promise cannot be kept as written.** A unique constraint only prevents creating the same `notification` row twice. If the process dies after calling the provider and before recording the result, the retry sends again.

## Decision

**Guarantee.** A notification is created exactly once and sent at least once.

| Situation | Commitment |
| --- | --- |
| Steady state, 2 replicas | 0 duplicates |
| Crash | 0 lost notifications; duplicates do not exceed the number of requests in flight at the time of the crash |

Both figures are to be measured and published at beta (M1b). They are targets until then.

**Idempotency key.** Seven parts:

1. alert group
2. escalation run
3. loop number
4. escalation step
5. person
6. channel
7. position in the person's notification rules

**State and sending.**

- States: `pending -> sending -> sent` or `failed`. A page that nobody needs any more ends as `cancelled` (added with EXC-195).
- The `sending` state carries a lease with an expiry. When it expires, another replica claims the row again.
- Just before sending, `notifier` checks that the alert group is still firing.
- For voice and SMS, the provider's status callback is reconciled before a retry.

The sequence below shows why a crash can produce a duplicate but never a loss.

```mermaid
sequenceDiagram
    participant A as notifier replica A
    participant DB as PostgreSQL
    participant P as Channel provider
    participant B as notifier replica B

    A->>DB: claim row N, pending to sending, lease until t + L
    A->>DB: check the alert group is still firing
    A->>P: send message
    alt normal case
        P-->>A: accepted
        A->>DB: mark N sent
    else A crashes after the provider accepted, before marking sent
        P-->>A: accepted
        Note over A: crash
        Note over DB: lease on N expires
        B->>DB: claim row N again
        B->>P: send message
        P-->>B: accepted
        B->>DB: mark N sent
        Note over P: 1 duplicate, bounded by the requests in flight at the crash
    else A crashes before sending
        Note over A: crash
        Note over DB: lease on N expires
        B->>DB: claim row N again
        B->>P: send message
        P-->>B: accepted
        B->>DB: mark N sent
        Note over P: 0 lost, 0 duplicates
    end
```

**When a provider fails** (proposed, EXC-359).

- A person is paged on every verified paging channel and account at once, and each channel has a loop of its own. So the next channel does not wait for the first one to fail. A fallback in sequence comes with the personal notification rules (M1c).
- Failover and "nothing is sent twice" conflict after a timeout, because the provider may have the message. A lost page is worse than a second one. Therefore a page is tried again as long as it has not reached the person. If it has, on another paging channel or account, it is given up after 3 failed tries, or after the first one that ended without an answer. A copy by email does not count.
- A request to a provider has 5 seconds, and email 10. A send with its record has 15, and the lease is 20. A send does not begin when less than 12 seconds of its lease are left, so a process that was frozen does not repeat what another one has sent.
- After 5 failures in a row, a process holds the messages of this provider back for 10 seconds, and then lets one message try it.

## Consequences

- The second loop of a policy pages again. Task EXC-195 tests this, together with "acknowledged before sending means no send" and "a crash produces no duplicate row".
- Killing `notifier` in the middle of a send must still deliver the page within 90 seconds.
- The public wording "no duplicate sends" in the design documents must be replaced. That edit is task EXC-031.
- A person can receive the same page twice after a crash. The documentation must say so.
- The schema needs an escalation run table and a loop counter (EXC-103).
- The full state transition table of alert group and notification is part of acceptance (see [ADR-0008](0008-alert-group-state-machine-silence-snooze.md)).

## Alternatives considered

| Alternative | Why it was not chosen |
| --- | --- |
| The original four-part key | Blocks the second loop of a policy: a missed page |
| Promising exactly-once delivery | Not achievable when a crash can fall between the provider call and the database write |
| No unique key, deduplicate at the provider | Not every channel supports it; duplicates in steady state |
