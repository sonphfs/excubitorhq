# Schedules, layers, overrides and DST semantics

This page specifies how an on-call schedule with its layers and overrides is computed, and what happens when a clock change makes a local time nonexistent or repeated. It prepares backlog tasks EXC-175 (schedule and override specification, milestone M1a) and EXC-129 (DST semantics specification, milestone M0).

> **Status: approved by the project owner, 2026-12-25 (EXC-129).** `schedule.Shifts` in `internal/schedule` implements this page (EXC-177). The handlers of schedules, overrides and the question who is on call are in `internal/httpapi` (EXC-178), but the server does not offer them before sign-in exists. The three DST rules come from the sources (design correction D11 in the [implementation analysis](../implementation-analysis.md), and tasks EXC-129 and EXC-177 in the [backlog](../backlog.md)). "Proposed" in a table below marks what the sources did not give; the approval covers it.

The schedule algorithm and the shift log are the subject of [ADR-0013](../adr/0013-on-call-schedule-algorithm-and-shift-log.md) (EXC-096), which carries its own table of 20 DST cases. This page does not repeat that table. If the two documents ever disagree on a rule, ADR-0013 applies and this page is corrected.

## Scope

| In scope | Not in scope |
| --- | --- |
| Several layers and time windows (requirement B2, EXC-303) since M1b; one layer in M1a | Rotations of hours, or with more than one handover per day |
| Daily or weekly rotation, and since M1b every few days or weeks | |
| Handover time in local time, with an IANA time zone | Shift swaps (requirement B3, M1c) |
| Overrides (requirement B3, "override") | iCal export (requirement B9) |

## Terms

| Term | Meaning |
| --- | --- |
| Schedule | A named rule that answers "who is on call at instant T". It stores rules, not individual shifts |
| Rotation | An ordered list of participants and a handover rule. Also: the lowest layer of a schedule |
| Layer | A rotation in a schedule. A layer comes before the ones below it |
| Time window | A local time of the day in which a layer is in force |
| Handover | The moment the shift passes from one participant to the next |
| Shift | The half-open interval from one handover to the next: the start is included, the end is not |
| Override | A one-off interval during which a named person is on call in place of the rotation |
| Instant | A point in time, stored and compared in UTC |
| Local time | A wall-clock date and time with no offset, meaningful only together with an IANA time zone |

## Schedule model

A schedule has the fields below. The API uses the same names. The YAML form is in the [YAML configuration specification](yaml-config.md).

| Field | Rule | Source |
| --- | --- | --- |
| `time_zone` | An IANA zone name such as `Europe/Berlin`. Fixed offsets such as `+07:00` and abbreviations such as `EST` are rejected | D11; rejection of fixed offsets is Proposed |
| `rotation.type` | `daily` or `weekly` | EXC-175 |
| `rotation.handover_time` | Local time `HH:MM`, 24-hour clock, minute precision | EXC-175; minute precision is Proposed |
| `rotation.handover_weekday` | `monday` to `sunday`. Required for `weekly`, forbidden for `daily` | Proposed |
| `rotation.start_date` | Local date of the first handover. For `weekly` it must fall on `handover_weekday` | Proposed |
| `rotation.participants` | Ordered list of users, at least 1. A user may appear more than once | Proposed |
| `rotation.interval` | Whole number from 1 to 100: a handover every so many days or weeks. The default is 1 | B2 ("custom cycle"); the limit is Proposed |
| `rotation.time_windows` | 1 to 50 [windows](#layers-and-time-windows). Left out: the rotation is in force all the time | B2, EXC-303; the form is Proposed |
| `upper_layers` | Up to 9 more rotations, each with the fields of `rotation`. The last one is the highest | B2, EXC-303; the form is Proposed |

The calculator of EXC-177 implements DAILY, WEEKLY, INTERVAL and BYDAY. Proposed mapping: `daily` is DAILY and `weekly` is WEEKLY with BYDAY set to `handover_weekday`, both with INTERVAL set to `interval`. Proposed for WEEKLY with an interval above 1: weeks start on Monday, as in RFC 5545, and are counted from the week of `start_date`. With DAILY, BYDAY skips the other days, but they still count for the interval. `start_date` must itself be a handover. The calculator accepts intervals from 1 to 1000.

## How shifts are computed

1. Handover number `k` (starting at 0) has the nominal local date `start_date + k days` for `daily`, or `start_date + 7k days` for `weekly`. With an `interval` above 1, it is that many times as far away. The date arithmetic is on the calendar, not on elapsed hours.
2. The nominal local time of handover `k` is that date at `handover_time`.
3. The nominal local time is turned into an instant in `time_zone`, using the three rules below.
4. Shift `k` runs from the instant of handover `k` (included) to the instant of handover `k + 1` (excluded).
5. Shift `k` belongs to participant number `k mod n`, where `n` is the number of participants.
6. Before the instant of handover 0, the rotation has nobody on call.

Because step 1 works on calendar dates, a daily shift is 24 hours long on most days, shorter on a day that loses time and longer on a day that gains time. The calculator never keeps a shift at a fixed 24 hours by moving the local handover time.

## Layers and time windows

Requirement B2 asks for several layers, of which an upper one overrides the ones below, and for layers that are restricted to a time window. EXC-303 implements this. The details in this section are Proposed.

A window has these fields:

| Field | Rule |
| --- | --- |
| `start_time`, `end_time` | Local times `HH:MM`. The window ends at the next `end_time`: on the same day if that is later than `start_time`, otherwise on the day after. Two equal times stand for 24 hours |
| `weekdays` | The days on which the window begins, `monday` to `sunday`. Every day, if left out |

1. A layer is in force at instant T if handover 0 of its rotation is over and T is inside one of its windows, or it has none.
2. The highest layer that is in force decides who is on call. If no layer is in force, nobody is on call: this is a gap.
3. Windows change who is on call, not whose turn it is. The handovers of a layer happen outside of its windows too, so a daily rotation that is limited to weekdays also hands over on Saturday and Sunday.
4. The two ends of a window are local times and become instants by the three rules below, each on its own date. A window that begins or ends in a skipped interval begins or ends at the clock change, and one that lies inside of it is empty on that day. A repeated interval does not open or close a window for a second time.
5. Windows of one layer that touch or overlap count as one. A window from Friday 18:00 to Monday 08:00 is written as three: Friday from 18:00 to 00:00, Saturday and Sunday from 00:00 to 00:00, and Monday from 00:00 to 08:00.
6. A shift ends where a window ends or a higher layer comes into force, and the shift log has a row for each part.

The samples 4, 7, 8 and 9 in `internal/schedule/scheduletest/testdata` were worked out by hand: layers of which one begins later, layers for office hours, a window that ends in a skipped interval, two windows that meet in a repeated one, a gap, and an override above layers. The calculator, the minute-by-minute oracle and the API agree with them. The oracle also agrees on random schedules, a third of whose layers have windows.

### Gaps

EXC-304 implements this. The details are Proposed.

- **An escalation step that points into a gap** is skipped at once, and the next step runs. The shared channel hears about it, in a message that is stored with the step (row E02 of the [decision table](escalation-decision-table.md)).
- **The managers of the team are warned** when a gap begins within the next 24 hours, or has begun already. The engine checks each schedule every 5 minutes, and the message says when the gap ends if that is within 7 days ([T6](messages.md#t6-nobody-is-on-call-soon)). If no manager has a verified Telegram account, the shared channel of the team hears it, and without one the chat in the settings of the server.
- **Each gap warns once.** A gap that an edit moves, shortens or cuts in two stays the same as long as it overlaps what was known. One that was filled and comes back is new.
- **A gap on purpose warns too.** A schedule for working hours only has a gap every night. Put a layer or another schedule behind it, or cover these hours with a later step and ignore the message.

## The three rules

These rules are decided by the sources (D11, EXC-129, EXC-177).

| No. | Rule | Detail |
| --- | --- | --- |
| R1 | Local time is stored with an IANA time zone | The rule stores `handover_time`, `start_date` and `time_zone`. Instants are computed from them with the embedded time zone database (`time/tzdata`) and are stored and returned in UTC |
| R2 | A nonexistent local time moves to the next valid instant | When clocks go forward, the local times inside the skipped interval do not exist. A handover that falls inside it happens at the instant the skipped interval ends, which is the instant of the clock change |
| R3 | A repeated local time takes the first occurrence | When clocks go back, the local times inside the repeated interval occur twice. A handover that falls inside it happens at the earlier of the two instants, before the clocks go back |

Consequences of the rules:

- R2 and R3 apply to one handover on one date. The next handover is computed again from its own nominal local time, so the schedule returns to `handover_time` on the following day or week.
- Under R2 the handover shows on a wall clock as a later time than `handover_time` (for example 03:00 instead of 02:30). No shift is lost and no shift overlaps.
- Under R3 the second occurrence of the local time is inside the shift that has just started.
- The length of a shift is always the difference between two instants, so it is never zero or negative for the daily and weekly rules above.

## Overrides

| Aspect | Rule | Source |
| --- | --- | --- |
| Content | One schedule, one user, a start instant and an end instant | B3, EXC-178 |
| Interval | Half-open: start included, end excluded. The end must be after the start | Proposed |
| Time format | Start and end are instants: RFC 3339 with an offset, stored in UTC. A value with no offset is rejected. The three rules therefore never apply to an override | Proposed; "instants are stored in UTC" is D11 |
| Effect | During the interval the override's user is on call for the schedule and nobody of any layer is | B3 |
| When it takes effect | Immediately: the next "who is on call" computation uses it. No shift data is regenerated | EXC-178 |
| Pages already sent | Not recalled. An escalation step computes who is on call when the step comes due, so the next step sees the override | [System analysis](../../system-analysis.md), alert to page flow, step 8 |
| Overlap | An override that overlaps another override of the same schedule is rejected | Proposed |
| Before handover 0 | An override is valid even when the rotation has nobody on call | Proposed |
| Where it is managed | Through the API. Overrides are not part of the YAML file, and `apply` never creates or removes them | Proposed |
| History | Shifts that have taken place are recorded in the append-only `oncall_shift_log`; a later change to the rule or to an override does not change that history | EXC-180 |

## Who is on call

For a schedule and an instant T:

1. If an override contains T, the answer is the override's user.
2. Otherwise, the answer is the participant whose shift contains T in the highest layer that is in force at T.
3. Otherwise nobody is on call.

The API answers for any instant in the next 90 days: `GET /v1/schedules/{schedule_id}/on_call` (EXC-178). The answer also warns about people with a shift in the next 24 hours who have no verified paging channel. For an instant in the past, back to the creation of the schedule, it reads the shift log (EXC-180). When an escalation step targets a schedule that has nobody on call, the step is skipped at once (requirement B2 in [requirements and differentiators](../../requirements-and-differentiators.md)); the full behaviour is in the [escalation decision table](escalation-decision-table.md).

## Branches and their test cases

EXC-175 requires a test case for every branch. The worked examples of this page are the table of EXC-179: 47 cases, each named by its branch.

| Branch | Description | Worked examples |
| --- | --- | --- |
| S1 | Daily rotation, no clock change inside the shift | D03, D08, D10 |
| S2 | Weekly rotation, no clock change in the week | D17, D43, D47 |
| S3 | Daily handover inside a skipped interval (R2) | D02, D04, D15, D19, D24, D26, D29, D36, D38, D40 |
| S4 | Daily handover inside a repeated interval (R3) | D09, D12, D14, D22, D25, D27, D30, D37, D39, D41 |
| S5 | Daily handover at a normal local time, on or next to a clock change day (23-hour or 25-hour shift, or a normal shift right after the change) | D01, D06, D07, D11, D13, D20, D42 |
| S6 | Handover exactly at the first valid local time after a skipped interval | D05 |
| S7 | Weekly rotation across a clock change (167-hour or 169-hour week) | D16, D18, D45, D46 |
| S8 | Zone with a 30-minute offset | D23, D24, D25, D38, D39 |
| S9 | Zone with a 45-minute offset | D28, D29, D30 |
| S10 | Zone with a clock change of 30 minutes | D26, D27 |
| S11 | Zone with no clock change | D31, D32, D47 |
| S12 | End of February, leap day | D33, D43, D44 |
| S13 | Southern hemisphere clock changes | D19, D20, D21, D22, D40, D41, D42 |
| S14 | Override inside a repeated hour | D34 |
| S15 | Instant before handover 0 | D35 |
| S16 | Handover at midnight | D40, D42, D47 |
| S17 | Weekly handover inside a skipped or a repeated interval | D45, D46 |

## Worked examples

The examples are hand-computed from the published clock-change rules. Each was checked twice (EXC-179): by the author, and by the minute-by-minute oracle of EXC-128. No second person has checked them, because the project has one. The calculator of EXC-177 agrees with all of them. The API gives the right person for all of them, at the first and the last instant of every shift. The tests read every handover from this table, so a changed row changes the tests. The time zone data is release 2026f. A government can change its rules for future years; then the affected rows are recomputed.

Clock changes used:

| Zone | Change | Local clock | Instant (UTC) |
| --- | --- | --- | --- |
| America/New_York | Forward, 2027-03-14 | 02:00 becomes 03:00 (UTC-5 to UTC-4) | 2027-03-14T07:00Z |
| America/New_York | Back, 2027-11-07 | 02:00 becomes 01:00 (UTC-4 to UTC-5) | 2027-11-07T06:00Z |
| Europe/Berlin | Forward, 2027-03-28 | 02:00 becomes 03:00 (UTC+1 to UTC+2) | 2027-03-28T01:00Z |
| Europe/Berlin | Back, 2027-10-31 | 03:00 becomes 02:00 (UTC+2 to UTC+1) | 2027-10-31T01:00Z |
| Europe/London | Forward, 2027-03-28 | 01:00 becomes 02:00 (UTC+0 to UTC+1) | 2027-03-28T01:00Z |
| Europe/London | Back, 2027-10-31 | 02:00 becomes 01:00 (UTC+1 to UTC+0) | 2027-10-31T01:00Z |
| America/St_Johns | Forward, 2027-03-14 | 02:00 becomes 03:00 (UTC-3:30 to UTC-2:30) | 2027-03-14T05:30Z |
| America/St_Johns | Back, 2027-11-07 | 02:00 becomes 01:00 (UTC-2:30 to UTC-3:30) | 2027-11-07T04:30Z |
| America/Santiago | Back, 2027-04-03 | 24:00 becomes 23:00 (UTC-3 to UTC-4) | 2027-04-04T03:00Z |
| America/Santiago | Forward, 2027-09-05 | 00:00 becomes 01:00 (UTC-4 to UTC-3) | 2027-09-05T04:00Z |
| Australia/Sydney | Back, 2027-04-04 | 03:00 becomes 02:00 (UTC+11 to UTC+10) | 2027-04-03T16:00Z |
| Australia/Sydney | Forward, 2027-10-03 | 02:00 becomes 03:00 (UTC+10 to UTC+11) | 2027-10-02T16:00Z |
| Australia/Adelaide | Back, 2027-04-04 | 03:00 becomes 02:00 (UTC+10:30 to UTC+9:30) | 2027-04-03T16:30Z |
| Australia/Adelaide | Forward, 2027-10-03 | 02:00 becomes 03:00 (UTC+9:30 to UTC+10:30) | 2027-10-02T16:30Z |
| Australia/Lord_Howe | Back, 2027-04-04 | 02:00 becomes 01:30 (UTC+11 to UTC+10:30) | 2027-04-03T15:00Z |
| Australia/Lord_Howe | Forward, 2027-10-03 | 02:00 becomes 02:30 (UTC+10:30 to UTC+11) | 2027-10-02T15:30Z |
| Pacific/Chatham | Back, 2027-04-04 | 03:45 becomes 02:45 (UTC+13:45 to UTC+12:45) | 2027-04-03T14:00Z |
| Pacific/Chatham | Forward, 2027-09-26 | 02:45 becomes 03:45 (UTC+12:45 to UTC+13:45) | 2027-09-25T14:00Z |

Asia/Kolkata (UTC+5:30), Asia/Kathmandu (UTC+5:45) and Asia/Ho_Chi_Minh (UTC+7) have no clock change.

In the table, "Handover" is the nominal local date and time. "Shift length" is the length of the shift that starts at this handover, up to the next handover of the same rule.

| ID | Zone | Rotation | Handover (local) | Case | Rule | Expected instant (UTC) | Shift length |
| --- | --- | --- | --- | --- | --- | --- | --- |
| D01 | America/New_York | daily 02:30 | 2027-03-13 02:30 | Normal, UTC-5 | R1 | 2027-03-13T07:30Z | 23 h 30 min |
| D02 | America/New_York | daily 02:30 | 2027-03-14 02:30 | Nonexistent | R2 | 2027-03-14T07:00Z (03:00 local) | 23 h 30 min |
| D03 | America/New_York | daily 02:30 | 2027-03-15 02:30 | Normal, UTC-4 | R1 | 2027-03-15T06:30Z | 24 h |
| D04 | America/New_York | daily 02:00 | 2027-03-14 02:00 | Nonexistent, first skipped minute | R2 | 2027-03-14T07:00Z (03:00 local) | 23 h |
| D05 | America/New_York | daily 03:00 | 2027-03-14 03:00 | First valid time after the skip | R1 | 2027-03-14T07:00Z | 24 h |
| D06 | America/New_York | daily 09:00 | 2027-03-13 09:00 | Normal, day before the change | R1 | 2027-03-13T14:00Z | 23 h |
| D07 | America/New_York | daily 09:00 | 2027-03-14 09:00 | After the change, UTC-4 | R1 | 2027-03-14T13:00Z | 24 h |
| D08 | America/New_York | daily 01:30 | 2027-11-06 01:30 | Normal, UTC-4 | R1 | 2027-11-06T05:30Z | 24 h |
| D09 | America/New_York | daily 01:30 | 2027-11-07 01:30 | Repeated | R3 | 2027-11-07T05:30Z (first 01:30, UTC-4) | 25 h |
| D10 | America/New_York | daily 01:30 | 2027-11-08 01:30 | Normal, UTC-5 | R1 | 2027-11-08T06:30Z | 24 h |
| D11 | America/New_York | daily 02:00 | 2027-11-07 02:00 | Exists once: 02:00 UTC-5 | R1 | 2027-11-07T07:00Z | 24 h |
| D12 | America/New_York | daily 01:00 | 2027-11-07 01:00 | Repeated, first repeated minute | R3 | 2027-11-07T05:00Z (first 01:00, UTC-4) | 25 h |
| D13 | America/New_York | daily 09:00 | 2027-11-06 09:00 | Normal, day before the change | R1 | 2027-11-06T13:00Z | 25 h |
| D14 | Europe/Berlin | daily 02:30 | 2027-10-31 02:30 | Repeated | R3 | 2027-10-31T00:30Z (first 02:30, UTC+2) | 25 h |
| D15 | Europe/Berlin | daily 02:30 | 2027-03-28 02:30 | Nonexistent | R2 | 2027-03-28T01:00Z (03:00 local) | 23 h 30 min |
| D16 | America/New_York | weekly Monday 09:00 | 2027-03-08 09:00 | Week contains the forward change | R1 | 2027-03-08T14:00Z | 167 h |
| D17 | America/New_York | weekly Monday 09:00 | 2027-03-15 09:00 | Week with no change | R1 | 2027-03-15T13:00Z | 168 h |
| D18 | Europe/Berlin | weekly Monday 10:00 | 2027-10-25 10:00 | Week contains the backward change | R1 | 2027-10-25T08:00Z | 169 h |
| D19 | Australia/Sydney | daily 02:30 | 2027-10-03 02:30 | Nonexistent | R2 | 2027-10-02T16:00Z (03:00 local) | 23 h 30 min |
| D20 | Australia/Sydney | daily 02:30 | 2027-10-02 02:30 | Normal, UTC+10 | R1 | 2027-10-01T16:30Z | 23 h 30 min |
| D21 | Australia/Sydney | daily 02:30 | 2027-04-03 02:30 | Normal, UTC+11 | R1 | 2027-04-02T15:30Z | 24 h |
| D22 | Australia/Sydney | daily 02:30 | 2027-04-04 02:30 | Repeated | R3 | 2027-04-03T15:30Z (first 02:30, UTC+11) | 25 h |
| D23 | Asia/Kolkata | daily 09:00 | 2027-03-14 09:00 | Normal, UTC+5:30 | R1 | 2027-03-14T03:30Z | 24 h |
| D24 | Australia/Adelaide | daily 02:30 | 2027-10-03 02:30 | Nonexistent | R2 | 2027-10-02T16:30Z (03:00 local) | 23 h 30 min |
| D25 | Australia/Adelaide | daily 02:30 | 2027-04-04 02:30 | Repeated | R3 | 2027-04-03T16:00Z (first 02:30, UTC+10:30) | 25 h |
| D26 | Australia/Lord_Howe | daily 02:15 | 2027-10-03 02:15 | Nonexistent, 30-minute change | R2 | 2027-10-02T15:30Z (02:30 local) | 23 h 45 min |
| D27 | Australia/Lord_Howe | daily 01:45 | 2027-04-04 01:45 | Repeated, 30-minute change | R3 | 2027-04-03T14:45Z (first 01:45, UTC+11) | 24 h 30 min |
| D28 | Asia/Kathmandu | daily 09:00 | 2027-03-14 09:00 | Normal, UTC+5:45 | R1 | 2027-03-14T03:15Z | 24 h |
| D29 | Pacific/Chatham | daily 03:00 | 2027-09-26 03:00 | Nonexistent | R2 | 2027-09-25T14:00Z (03:45 local) | 23 h 15 min |
| D30 | Pacific/Chatham | daily 03:00 | 2027-04-04 03:00 | Repeated | R3 | 2027-04-03T13:15Z (first 03:00, UTC+13:45) | 25 h |
| D31 | Asia/Ho_Chi_Minh | daily 08:00 | 2027-03-14 08:00 | No clock change in this zone | R1 | 2027-03-14T01:00Z | 24 h |
| D32 | Asia/Ho_Chi_Minh | daily 08:00 | 2027-11-07 08:00 | No clock change in this zone | R1 | 2027-11-07T01:00Z | 24 h |
| D33 | Europe/Berlin | daily 09:00 | 2028-02-29 09:00 | Leap day | R1 | 2028-02-29T08:00Z | 24 h |
| D36 | Europe/London | daily 01:30 | 2027-03-28 01:30 | Nonexistent | R2 | 2027-03-28T01:00Z (02:00 local) | 23 h 30 min |
| D37 | Europe/London | daily 01:30 | 2027-10-31 01:30 | Repeated | R3 | 2027-10-31T00:30Z (first 01:30, UTC+1) | 25 h |
| D38 | America/St_Johns | daily 02:15 | 2027-03-14 02:15 | Nonexistent, 30-minute offset | R2 | 2027-03-14T05:30Z (03:00 local) | 23 h 15 min |
| D39 | America/St_Johns | daily 01:15 | 2027-11-07 01:15 | Repeated, 30-minute offset | R3 | 2027-11-07T03:45Z (first 01:15, UTC-2:30) | 25 h |
| D40 | America/Santiago | daily 00:00 | 2027-09-05 00:00 | Nonexistent midnight | R2 | 2027-09-05T04:00Z (01:00 local) | 23 h |
| D41 | America/Santiago | daily 23:30 | 2027-04-03 23:30 | Repeated, before midnight | R3 | 2027-04-04T02:30Z (first 23:30, UTC-3) | 25 h |
| D42 | America/Santiago | daily 00:00 | 2027-04-03 00:00 | Normal, a day of 25 hours | R1 | 2027-04-03T03:00Z | 25 h |
| D43 | America/New_York | weekly Monday 09:00 | 2028-02-28 09:00 | Week contains the leap day | R1 | 2028-02-28T14:00Z | 168 h |
| D44 | Europe/Berlin | daily 09:00 | 2027-02-28 09:00 | Last day of February, not a leap year | R1 | 2027-02-28T08:00Z | 24 h |
| D45 | Europe/Berlin | weekly Sunday 02:30 | 2027-03-28 02:30 | Nonexistent, weekly | R2 | 2027-03-28T01:00Z (03:00 local) | 167 h 30 min |
| D46 | America/New_York | weekly Sunday 01:30 | 2027-11-07 01:30 | Repeated, weekly | R3 | 2027-11-07T05:30Z (first 01:30, UTC-4) | 169 h |
| D47 | Asia/Ho_Chi_Minh | weekly Monday 00:00 | 2027-12-27 00:00 | Midnight, week across the new year | R1 | 2027-12-26T17:00Z | 168 h |

Two more examples cover branches that are not a single handover:

| ID | Setup | Question | Expected result |
| --- | --- | --- | --- |
| D34 | America/New_York, daily 09:00, participants `user-1`, `user-2`, `start_date` 2027-11-06. An override gives `user-3` the interval 2027-11-07T06:00Z to 2027-11-07T07:00Z, which is the second occurrence of 01:00 to 02:00 local | Who is on call at 05:30Z, 06:30Z and 07:00Z on 2027-11-07 | `user-1` at 05:30Z (first 01:30 local), `user-3` at 06:30Z (second 01:30 local), `user-1` at 07:00Z (the override end is excluded) |
| D35 | Asia/Ho_Chi_Minh, daily 08:00, `start_date` 2027-03-14, no override | Who is on call at 2027-03-14T00:59Z and at 2027-03-14T01:00Z | Nobody at 00:59Z; the first participant at 01:00Z |

Reading notes for the table:

- D01, D02 and D03 are three consecutive handovers of one rule. The two shifts between them add up to 47 hours, one hour less than two calendar days.
- D04 and D05 give the same instant from two different rules: a 02:00 handover that does not exist and a 03:00 handover that does.
- D09 and D12 take the first occurrence. The second occurrence of 01:30 local on 2027-11-07 is 06:30Z and is inside the shift that started at 05:30Z.
- D11 is not repeated: on 2027-11-07 the local time 02:00 occurs once, after the clocks have gone back.
- D40 and D41 show that a clock change can remove midnight or repeat the last hour of a day.
- D20 is a normal handover whose shift is short because the next handover (D19) is moved by R2.

## Decisions of the approval

| Point | Decision |
| --- | --- |
| Intervals other than 1 day or 1 week | Not offered to users in M1a. The calculator supports them |
| Start and end of an override | Instants with an offset. A local time without one is rejected |
| Overlapping overrides | Rejected |
| Seconds in `handover_time` | Rejected |
| A new time zone database changes a rule for a future date | Future shifts follow the new rule; `oncall_shift_log` keeps what took place |
| Names of the fields | `handover_time`, `handover_weekday` and `start_date`, as on this page. The schema v0 draft says `handoff_time` and `starts_on`; the migration uses the names of this page |
| Anchor of a rotation | The local date `start_date` |
| Weekday of a weekly rotation | `handover_weekday`, which `start_date` must match |

The second check of the cases is the oracle of EXC-128 (EXC-179).
