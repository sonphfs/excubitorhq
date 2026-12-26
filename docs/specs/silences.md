# Silences and maintenance windows

This page says when an alert group pages nobody on purpose, and what happens when that time is over. It is the specification of requirement A4 and the document of backlog task EXC-300. EXC-305 implements it, and EXC-387 tests it (milestone M1b).

> **Status: Proposed, 2026-12-26; needs approval by the project owner.** None of it is in the code yet. "Decided" in the tables names the source. "Proposed" marks what the sources do not say.

Sources: requirement A4 in the [system analysis](../../system-analysis.md) and in the [clarified requirements](../../requirements-and-differentiators.md); [ADR-0008](../adr/0008-alert-group-state-machine-silence-snooze.md); the row E08 of the [escalation decision table](escalation-decision-table.md).

## Terms

| Term | Meaning |
| --- | --- |
| Silence | A filter of labels with an end. Somebody creates it on the spot, for a problem that is known |
| Maintenance window | A time for one service that is planned in advance and can come back |
| Suppressed | An alert group that is firing and pages nobody, because a silence or a maintenance window covers it. It is a flag and not a state: the group is still firing, acknowledged or snoozed |

## Silences

| Aspect | Rule | Status |
| --- | --- | --- |
| Filter | 1 to 20 labels, each with the value that it must have. A group is covered if its alert has all of them. No patterns and no "not": a silence that covers too much costs a page | A label filter is decided: A4. The form is Proposed |
| Time | It begins when it is created and ends between 1 minute and 30 days later | On the spot and with an end is decided: A4. The limits are Proposed |
| Scope | All integrations of the organization | Proposed |
| Who may create or end one | Everybody who is signed in, like an override | Proposed |
| End it early | Sets its end to now. It stays in the list with who created and who ended it | Proposed |
| Change it | Not possible. End it and create another one, so the list says what was in force at any time | Proposed |

## Maintenance windows

| Aspect | Rule | Status |
| --- | --- | --- |
| Service | Exactly one. A group is covered if its integration belongs to that service | Decided: A4 |
| Once | `starts_at` and `ends_at`. It can begin in the past or in the future | In advance is decided: A4 |
| Recurring | A time zone and 1 to 50 time windows, in the form that the [layers of a schedule](schedule-dst.md#layers-and-time-windows) have, clock changes included. It is in force inside of these windows, from `starts_at` until `ends_at`, or without an end | That it can recur is decided: A4. The form is Proposed |
| Who may create, change or delete one | Administrators, like the service that it belongs to | Proposed |
| Configuration as code | `maintenance_windows` in the file of `excubitor apply`. Silences are not in the file: they belong to a moment | Proposed |

## What suppression does

1. **The group always exists.** A covered alert creates its group, counts and closes it like any other (ADR-0008).
2. **The decision falls when a page is about to be created**: at each step of an escalation, and when an alert without a policy goes to the chat of the server. Not when the alert arrives.
3. **If the group is covered then**, the engine creates no notification, sets the flag, ends the escalation run and sets a timer for the end of the cover. Nothing about this group goes to the shared channel either.
4. **A silence that begins during an escalation** does not take back what was sent. The next step finds the cover, and the escalation stops there.
5. **When the timer is due**, the engine looks again. If another silence or window covers the group, it waits for the end of that one. If none does, the flag goes, and a group that is still firing starts its escalation at step 1. If the severity is `info` and the team does not work now, it first waits for the working hours.
6. **Everything that can end a cover early moves the timer to now**: ending a silence, and changing or deleting a maintenance window.
7. **People can act on a suppressed group.** After an acknowledgement or a snooze, the end of the cover pages nobody. When the acknowledgement or the snooze ends, rule 2 applies again.
8. **A payload that cannot be read** has no labels and no group. It is never suppressed.

An alert group of several alerts (EXC-306) is covered if every alert of it that fires is covered. So an alert that nobody has silenced pages, even if it joins a suppressed group.

## Acceptance criteria

Every test runs on a simulated clock. The first page has to be created within 60 seconds of the end of the cover, which is the limit of A4.

| ID | Given | When | Then | Source |
| --- | --- | --- | --- | --- |
| AC-A4-01 | A silence for `cluster=eu` | An alert with the labels `cluster=eu` and `job=db` fires | Its group exists, is firing and suppressed. There is no notification | A4, ADR-0008 |
| AC-A4-02 | The same silence | An alert with `cluster=us`, and one without the label `cluster`, fire | Both page as usual | A4 |
| AC-A4-03 | A silence with two labels | An alert has only one of them | It pages | Proposed |
| AC-A4-04 | A suppressed group that is still firing | The silence expires | The page goes out within 60 seconds, exactly once, at step 1 of the policy of its route | A4, EXC-305 |
| AC-A4-05 | A suppressed group | It is resolved before the silence expires | Nobody ever hears of it | A4 |
| AC-A4-06 | A suppressed group | The source repeats the alert | The counter rises, and there is no page | A3, A4 |
| AC-A4-07 | A suppressed group, and a second silence that covers it and ends later | The first silence expires | No page. It comes when the second one expires | Proposed |
| AC-A4-08 | A suppressed group that is still firing | Somebody ends the silence early | The page goes out within 60 seconds | Proposed |
| AC-A4-09 | An escalation that has paged step 1 | Somebody creates a silence that covers the group | Step 2 does not page. When the silence expires, the escalation starts at step 1 | ADR-0008 |
| AC-A4-10 | A suppressed group that somebody has acknowledged | The silence expires | No page. If the acknowledgement expires later, the group pages | Proposed |
| AC-A4-11 | A maintenance window of the service S from 22:00 to 23:00, created the day before | An alert of S fires at 21:59, at 22:00, and at 23:00; an alert of another service fires at 22:30 | Only the alert of S at 22:00 is suppressed. If it is still firing at 23:00, it pages within 60 seconds | A4 |
| AC-A4-12 | A window every Sunday from 02:00 to 04:00 in `Europe/Berlin` | Alerts fire on several Sundays, one of them the day of a clock change | Each is suppressed exactly inside the local window | A4; the time zone is Proposed |
| AC-A4-13 | A suppressed group | Somebody reads the group | It is there, with the flag | A4 |
| AC-A4-14 | A suppressed group of the severity `info`, and a team with working hours | The silence expires at night | The page goes out when the working hours begin | B5, Proposed |
| AC-A4-15 | A silence and a maintenance window at any times, and random alerts | Time passes | No covered group pages while it is covered, and every group that is still firing afterwards has paged within 60 seconds | EXC-387 |
| AC-A4-16 | A silence without a label, without an end, or with an end in the past | Somebody creates it | The request is refused, and names the field | Proposed |

## Open points

| Point | Proposed answer | Decided by |
| --- | --- | --- |
| Patterns in a silence, as Alertmanager has them | No. A design partner team that needs them can say so | Project owner |
| A button "Silence" in a chat message | Not part of EXC-305. The API is enough for it | EXC-315 (matrix of chat actions) |
| A message when a silence is about to end | No. The page at the end says enough | Project owner |
| Silences of Alertmanager and maintenance of Opsgenie in the importers | Not imported, because they are over by then | EXC-340 to EXC-345 |
