# ADR-0013: On-call schedule algorithm and shift log

## Status

Accepted, 2026-12-25, by the project owner (EXC-096). The calculator (EXC-177) and the shift log (EXC-180) exist. The open point about the key of the log was settled with EXC-180.

## Context

The original design said that schedules are "stored and computed in UTC" and named the library `teambition/rrule-go` for recurrence. The reviews found three problems (design corrections D11 and D12):

- **Drift.** A handover fixed in UTC moves by one hour on the local clock after every daylight-saving change. The wrong person is paged for that hour.
- **Library.** `rrule-go` had its last commit on 2023-04-01 and has unmerged daylight-saving fixes ([rrule-go](https://github.com/teambition/rrule-go)).
- **History.** "Schedules store rules, not shifts" means that editing a rule changes the answer to "who was on call last month". Time to acknowledge and on-call load cannot be derived from data that changes after the fact.

Requirement B2 asks for the correct on-call responder at any point in the next 90 days, including across daylight-saving changes. Requirement N18 asks for an immutable log of shifts.

## Decision

**Storage.**

- A schedule rule is stored in local time together with an IANA time zone name, for example `09:00` and `Europe/Berlin`.
- Every instant is stored in UTC: override start and end, and shift log rows. The anchor of a rotation is a rule, not an instant: a local date and the handover time.
- `time/tzdata` is embedded in the binary, so the result does not depend on the time zone files of the host.

**Recurrence.** The project writes its own recurrence code. It supports four elements and nothing else. The sources name the four elements; the field definitions in this table are proposed and are fixed by the specifications EXC-129 and EXC-175.

| Element | Meaning (proposed) |
| --- | --- |
| DAILY | A handover on every calendar day at the handover time |
| WEEKLY | A handover once a week, on the weekday of the anchor date, at the handover time |
| INTERVAL | A whole number N of at least 1. With DAILY the handover is every N days, with WEEKLY every N weeks, counted from the anchor date |
| BYDAY | A set of weekdays. A handover happens only on the listed weekdays |

**Algorithm.**

1. Handover dates are produced by calendar arithmetic on the local date. The code adds days to a date; it never adds 24 hours to an instant.
2. Each pair of local date and handover time is resolved to one instant in the zone of the rule:
   - a local time that exists once resolves to that instant;
   - a local time that does not exist (the clock jumps over it) resolves to the next valid instant, which is the first instant after the jump;
   - a local time that occurs twice (the clock is set back) resolves to the first occurrence, which is the earlier instant.
3. A shift runs from one resolved handover to the next. Its length is whatever follows from step 2, so a daily shift can last 23 or 25 hours.
4. The person on a shift is chosen by counting handovers from the anchor, not by dividing elapsed hours.
5. The resolution in step 2 inspects the zone offsets explicitly. It does not rely on what `time.Date` returns for a nonexistent or repeated local time, because the Go documentation does not guarantee which of the two offsets is used.
6. The calculator is a pure function `Shifts(schedule, from, to)` in the package `schedule`. It reads no database and no clock (ADR-0012, ADR-0015).
7. An RRULE library is used only for iCal import and export (B9), behind an interface. It is never on the paging path.

Rules with more than one handover per day are out of scope. Time-of-day windows and multiple layers (M1b) use the same resolution rule of step 2 for every boundary.

**Shift log.**

- The table `oncall_shift_log` holds one row for each period in which a person was on call for a schedule, after overrides are applied. Start and end are instants in UTC.
- The table is append-only (EXC-180). A trigger refuses UPDATE, DELETE and TRUNCATE for every database role, also for the owner of the table. An owner could still remove the trigger; a separate role for the server, without that right, is part of the deployment work (schema v0, open point 11).
- A row is written when its period ends. The `engine` role does it: every schedule knows when its present shift ends, and an engine takes the schedules that are due with `SKIP LOCKED`, so no advisory lock is needed. Alerts go first, and a failure to record never holds them up.
- A change to a time zone, a rotation or an override writes, in the same transaction, the periods that the old rules produced up to the instant of the change. History then never depends on rules that no longer exist. An override with a start in the past counts from the instant at which it was created.
- The primary key is the schedule and the start instant. One schedule has at most one person on call at any instant, so the key needs no layer and no person, and two replicas cannot write the same period twice.
- A question about the past reads the log. A question about the period since the last entry, now or the future runs the calculator on the current rules, which have not changed since that entry.
- The log holds the identifiers of the schedule, the user and the override as plain values. Deleting any of them neither fails because of the log nor changes it.
- The exact columns are set in schema v0 (EXC-103).

**Delivery by milestone.** The single-layer calculator ships in M1a (EXC-177), with overrides and the "who is on call" API (EXC-178) and the shift log (EXC-180). Multiple layers and time windows follow in M1b (EXC-303); the [schedule specification](../specs/schedule-dst.md#layers-and-time-windows) defines them.

**DST test cases.** Task EXC-096 requires 20 cases written as a table. All dates use the daylight-saving rules in force on 2026-12-24:

- America/New_York: clocks go forward on the second Sunday of March at 02:00 local time and back on the first Sunday of November at 02:00 local time. In 2027 these are 14 March and 7 November.
- Europe/Berlin: clocks go forward on the last Sunday of March and back on the last Sunday of October, both at 01:00 UTC. In 2027 these are 28 March and 31 October.
- Australia/Sydney: clocks go forward on the first Sunday of October at 02:00 local time and back on the first Sunday of April at 03:00 local time. In 2027 these are 3 October and 4 April.
- Asia/Kathmandu (+05:45), Asia/Kolkata (+05:30) and Asia/Ho_Chi_Minh (+07:00) have no daylight-saving time.

| # | Zone | Rule | Local input | Kind of local time | Expected instant (UTC) |
| --- | --- | --- | --- | --- | --- |
| 1 | America/New_York | DAILY 09:00 | 2027-03-13 09:00 | Normal, day before the change | 2027-03-13 14:00 |
| 2 | America/New_York | DAILY 09:00 | 2027-03-14 09:00 | Normal, 23 hours after case 1 | 2027-03-14 13:00 |
| 3 | America/New_York | DAILY 02:30 | 2027-03-14 02:30 | Nonexistent, moves to 03:00 EDT | 2027-03-14 07:00 |
| 4 | America/New_York | DAILY 01:30 | 2027-11-07 01:30 | Repeated, first occurrence (EDT) | 2027-11-07 05:30 |
| 5 | America/New_York | DAILY 09:00 | 2027-11-07 09:00 | Normal, 25 hours after the previous handover | 2027-11-07 14:00 |
| 6 | America/New_York | WEEKLY, Monday 09:00 | 2027-11-08 09:00 | Normal, first week on EST | 2027-11-08 14:00 |
| 7 | Europe/Berlin | DAILY 02:30 | 2027-03-28 02:30 | Nonexistent, moves to 03:00 CEST | 2027-03-28 01:00 |
| 8 | Europe/Berlin | DAILY 02:30 | 2027-10-31 02:30 | Repeated, first occurrence (CEST) | 2027-10-31 00:30 |
| 9 | Europe/Berlin | DAILY 02:00 | 2027-03-28 02:00 | Nonexistent, first minute of the gap | 2027-03-28 01:00 |
| 10 | Europe/Berlin | DAILY 03:00 | 2027-10-31 03:00 | Normal, first minute after the repeated hour | 2027-10-31 02:00 |
| 11 | Europe/Berlin | WEEKLY, Monday 08:00 | 2027-11-01 08:00 | Normal, first week on CET | 2027-11-01 07:00 |
| 12 | Australia/Sydney | DAILY 02:30 | 2027-10-03 02:30 | Nonexistent, moves to 03:00 AEDT | 2027-10-02 16:00 |
| 13 | Australia/Sydney | DAILY 02:30 | 2027-04-04 02:30 | Repeated, first occurrence (AEDT) | 2027-04-03 15:30 |
| 14 | Australia/Sydney | WEEKLY, Monday 09:00 | 2027-04-05 09:00 | Normal, first week on AEST | 2027-04-04 23:00 |
| 15 | Asia/Kathmandu | DAILY 09:00 | 2027-03-14 09:00 | Normal, 45-minute offset | 2027-03-14 03:15 |
| 16 | Asia/Kolkata | DAILY 00:00 | 2027-03-28 00:00 | Normal, 30-minute offset, UTC date is the day before | 2027-03-27 18:30 |
| 17 | Asia/Ho_Chi_Minh | DAILY 08:00 | 2027-11-07 08:00 | Normal, zone without daylight-saving time | 2027-11-07 01:00 |
| 18 | America/New_York | WEEKLY, INTERVAL 2, anchor Monday 2027-03-01 09:00 | 2027-03-15 09:00 | Normal, second handover; 335 hours after the anchor at 2027-03-01 14:00 UTC | 2027-03-15 13:00 |
| 19 | Europe/Berlin | BYDAY Monday, Wednesday, Friday 18:00 | 2027-03-29 18:00 | Normal, handover after Friday 2027-03-26 17:00 UTC; 71 hours later | 2027-03-29 16:00 |
| 20 | Asia/Kathmandu | DAILY 00:00 | 2028-02-29 00:00 | Normal, leap day, 45-minute offset | 2028-02-28 18:15 |

The expected values were computed by hand from the rules above. While drafting, they were compared once with the IANA time zone database using a throwaway script that is not in the repository. No project code produced them. The tests read this table; the oracle of EXC-128 and the calculator of EXC-177 agree with every row. They are verified again in the DST specification (EXC-129) and in the 40-case table checked by two independent parties (EXC-179). If a government changes its rules before those dates, the expected values change with them.

## Consequences

- A 09:00 handover stays at 09:00 on the local clock all year. The UTC instant moves, and the shift next to a clock change is one hour shorter or longer.
- A handover that falls in a skipped hour happens at the end of the gap, so the outgoing person's shift is not extended past the first valid instant.
- The project owns the recurrence code and its tests. The four elements are the whole feature; a rule that needs more is rejected at save time.
- Because the calculator is pure, tests can run thousands of cases per second and can compare it with the minute-by-minute oracle (EXC-128).
- An update of the embedded time zone data can change future shifts when a government changes its rules. It cannot change `oncall_shift_log`.
- "Who was on call" for a past instant has one answer that later edits cannot change. Time to acknowledge can be joined to the person who held the shift.
- The log adds rows over time: one per shift and one per override boundary. Retention of the log is not decided.
- A binary upgrade is needed to pick up new time zone rules, because the data is embedded.

## Alternatives considered

| Alternative | Why it was not chosen |
| --- | --- |
| Store and compute handovers in UTC (original design) | The handover drifts by one hour on the local clock after each daylight-saving change |
| `teambition/rrule-go` on the paging path | Last commit 2023-04-01; unmerged daylight-saving fixes |
| A full RFC 5545 recurrence implementation | Far more than the four elements a rotation needs; every extra rule part is another daylight-saving edge to test |
| Fixed-length shifts (add 24 hours or 168 hours to the last handover) | Same drift as UTC storage |
| Skip a handover whose local time does not exist | The outgoing person stays on call for a whole extra period |
| Take the second occurrence of a repeated local time | The outgoing shift becomes one hour longer than the local clock suggests; the rule is fixed in D11 |
| Rules only, no shift log (original design) | Editing a rule rewrites history |
| Materialize future shifts in a table | The stored shifts must be regenerated on every edit and can disagree with the rules |
