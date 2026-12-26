# Escalation decision table

This page lists what the escalation engine does in every combination of alert group state and event: an acknowledgement, no acknowledgement, a step with nobody on call, a person with no usable paging channel, steps exhausted, repeat, resolve from the source, snooze and automatic un-ack. It prepares backlog task EXC-266 (milestone M1a) and is the input of the scenario tests of EXC-384.

> **Status: Proposed, 2026-12-24.** The decisions about steps, waits and loops (E01 to E07, E10 to E13, E34) are in the package `internal/escalation` since 2026-12-25. The engine follows them, and the rows E08, E09, E14, E26, E27, E29, E31, E33 and E35, through `internal/store/escalation.go`, with tests in `internal/store/escalation_test.go`. The actions of a responder, the expiry timers and the state and event matrix are in `internal/store/respond.go`, with tests in `respond_test.go`. The notifier checks the group right before a send, and a page that nobody needs ends as `cancelled`. This holds for pages of an escalation, not for notices and not for alerts without a policy. A press in a chat is checked for the permission in E23 (EXC-215); the API has no actions on an alert group yet (EXC-228). A team without a shared channel is told in the chat of the server (`EXCUBITOR_TELEGRAM_CHAT_ID`). A row marked "Decided" repeats a statement of the sources. A row marked "Proposed" fills a case the sources do not decide; it is the behaviour this page proposes and it waits for approval in EXC-266. The "Test" column names the task whose test suite covers the row, EXC-191 (escalation state machine) or EXC-192 (snooze, automatic un-ack, last step), and links to the tests. `tools/check/decisions.py`, a part of `make check`, fails if a row has no test, or if the test is gone or does not name the row. The [scenario table](../../internal/store/scenario_test.go) of EXC-384 plays whole alerts through these rows, and checks after every event what must always be true.

Sources: requirements B2 and B4 in [requirements and differentiators](../../requirements-and-differentiators.md); the alert to page flow and the state diagrams in the [system analysis](../../system-analysis.md); [ADR-0005](../adr/0005-leaderless-timers-and-periodic-work.md) (timers), [ADR-0006](../adr/0006-notification-delivery-semantics-and-idempotency-key.md) (notification states and the 7-part key), [ADR-0008](../adr/0008-alert-group-state-machine-silence-snooze.md) (alert group states); tasks EXC-190 to EXC-195 in the [backlog](../backlog.md).

## Terms

| Term | Meaning | Source |
| --- | --- | --- |
| Policy | An ordered list of steps and a repeat count | B4 |
| Step | One target and a wait time. The target is a schedule, a person, a team or a chat channel | B4, EXC-191 |
| Wait | The time a step waits for an acknowledgement before the next step comes due. It starts when the step comes due, not when a message is delivered | B4, ADR-0005 |
| Loop | One pass through all steps. Loop 1 is the first pass; each repeat adds one loop | ADR-0006 |
| Escalation run | One execution of the policy for an alert group, from step 1 of loop 1 until an acknowledgement, a snooze, a resolve or the end of the last loop | ADR-0006 (part 2 of the key) |
| Usable paging channel | A verified contact method on a channel that counts as paging. Email does not count. In M1a the only paging channel is Telegram, so the person must have a linked `chat_identity` | EXC-178 for "email does not count"; the rest is Proposed |
| Shared channel | The chat channel of the team that owns the service of the alert group | B4, EXC-191, EXC-192 |
| Unclaimed | A mark on a firing alert group whose escalation run ended with no acknowledgement | B4 |

## Parameters

| Parameter | Value | Status |
| --- | --- | --- |
| Wait per step | 1 to 60 minutes | Decided: B4, EXC-191 |
| Repeat count | 0 to 5, so a run has 1 to 6 loops | Decided: B4, EXC-191 |
| First step | Comes due inside the transaction that opens the alert group; it does not wait for a timer | Decided: ADR-0005 |
| Timer scan | Once per second on every `engine` replica | Decided: ADR-0005, EXC-190 |
| Acknowledgement time limit (automatic un-ack) | 30 minutes by default, set per policy, 5 minutes to 24 hours. It cannot be turned off in M1a | Proposed. The sources say only "after its time limit" (EXC-192) |
| Snooze durations | 30 minutes, 1 hour or 4 hours from chat; 1 minute to 24 hours through the API | Proposed |
| Reopen window | A firing event within 5 minutes of a resolve reopens the group | Decided: A3, EXC-158 |
| Channels used for a paged person in M1a | Every verified contact method at once. Personal notification rules (B7) arrive later | Proposed |

## State and event matrix

Every cell has a result. The codes point to the rows of the decision table below.

| Event | firing | acknowledged | snoozed | resolved |
| --- | --- | --- | --- | --- |
| Firing event with the same fingerprint | Counter + 1 (E29) | Counter + 1, no page (E30) | Counter + 1, no page (E30) | Reopen within 5 minutes (E31), otherwise a new group (E32) |
| Resolved event from the source | To resolved (E27) | To resolved (E27) | To resolved (E27) | No change (E28) |
| Ack by a linked, permitted user | To acknowledged (E14) | No change (E16) | Refused (E17) | Refused (E18) |
| Snooze by a linked, permitted user | To snoozed (E19) | Refused (E20) | Refused (E20) | Refused (E18) |
| Resolve by a linked, permitted user | To resolved (E21) | To resolved (E21) | To resolved (E21) | No change (E22) |
| Action by an unlinked or unpermitted user | Refused (E23) | Refused (E23) | Refused (E23) | Refused (E23) |
| Escalation step timer due | Step runs (E01 to E09) | Stale timer (E26) | Stale timer (E26) | Stale timer (E26) |
| Wait of a step elapses | Next step, next loop or end of run (E10 to E13) | Stale timer (E26) | Stale timer (E26) | Stale timer (E26) |
| Snooze expiry timer due | Stale timer (E26) | Stale timer (E26) | To firing (E24) | Stale timer (E26) |
| Acknowledgement expiry timer due | Stale timer (E26) | To firing (E25) | Stale timer (E26) | Stale timer (E26) |
| Hold expiry timer due | Run starts (E37) | Stale timer (E26) | Stale timer (E26) | Stale timer (E26) |

The matrix keeps the edges of the state diagram in the system analysis. It adds no edge between acknowledged and snoozed.

![What the engine does when an escalation step comes due](../diagrams/escalation-flow.svg)

Editable source: [escalation-flow.drawio](../diagrams/escalation-flow.drawio).

## Decision table

### A. A step comes due (alert group firing)

| ID | Condition | What the engine does | Group state after | Status | Test |
| --- | --- | --- | --- | --- | --- |
| E01 | The target resolves to at least one person, and every person has a usable paging channel | Creates the notification rows of the step, one per 7-part key, and a timer for the end of the wait, in one transaction | firing | Decided: B4, ADR-0005, ADR-0006 | EXC-191: [`TestTheRightPersonAtTheRightMinute`](../../internal/escalation/escalation_test.go), [`TestTheRightPersonAtTheRightMinute`](../../internal/store/escalation_test.go) |
| E02 | The step targets a schedule that has nobody on call at this instant | Creates no page. Skips the step at once: the next step comes due in the same transaction, with no wait. Posts one notice in the shared channel | firing | Skip is Decided: B2. The notice is Proposed | EXC-191: [`TestTheRightPersonAtTheRightMinute`](../../internal/escalation/escalation_test.go), [`TestNobodyIsOnCall`](../../internal/store/escalation_test.go) |
| E03 | The step targets one person who has no usable paging channel | Creates no page. Moves to the next step at once and posts a notice in the shared channel that names the person | firing | Decided: EXC-191, ADR-0008 | EXC-191: [`TestTheRightPersonAtTheRightMinute`](../../internal/escalation/escalation_test.go), [`TestPeopleWhoCannotBePaged`](../../internal/store/escalation_test.go) |
| E04 | The target resolves to several people; some have a usable paging channel and some do not | Pages the people who have one. Posts one notice in the shared channel that names the others. The step keeps its wait | firing | Proposed | EXC-191: [`TestTheRightPersonAtTheRightMinute`](../../internal/escalation/escalation_test.go), [`TestPeopleWhoCannotBePaged`](../../internal/store/escalation_test.go) |
| E05 | The target resolves to several people and none has a usable paging channel | Same as E03 | firing | Proposed, by extension of EXC-191 | EXC-191: [`TestTheRightPersonAtTheRightMinute`](../../internal/escalation/escalation_test.go), [`TestPeopleWhoCannotBePaged`](../../internal/store/escalation_test.go) |
| E06 | The step targets a team | Every member of the team is a target. E01, E04 or E05 then applies | firing | Target is Decided: B4. "Every member" is Proposed | EXC-191: [`TestTheRightPersonAtTheRightMinute`](../../internal/escalation/escalation_test.go), [`TestPeopleWhoCannotBePaged`](../../internal/store/escalation_test.go) |
| E07 | The step targets a chat channel | Posts one message with action buttons in that channel. No person is paged. The step keeps its wait | firing | Target is Decided: B4. The details are Proposed | EXC-191: [`TestTheRightPersonAtTheRightMinute`](../../internal/escalation/escalation_test.go), [`TestTheRightPersonAtTheRightMinute`](../../internal/store/escalation_test.go) |
| E08 | The alert group has the suppressed flag | Creates no notification and schedules no further step. The expiry timer of the silence starts escalation if the group is still firing. Silences ship in M1b (EXC-305); in M1a only the flag exists and the test checks that a suppressed group creates no notification | firing | Decided: ADR-0008 | EXC-191: [`TestASuppressedGroupPagesNobody`](../../internal/store/escalation_test.go), [`TestASuppressedGroupTellsNobody`](../../internal/store/group_test.go) |
| E09 | Before the wait elapses, every notification of the step has ended as `failed`, with retries exhausted and no fallback channel left | Treated as E05: the next step comes due at once and a notice goes to the shared channel. If at least one notification was sent, the step keeps its wait | firing | Proposed | EXC-191: [`TestAStepWhosePagesAllFail`](../../internal/store/escalation_test.go) |

### B. The wait of a step elapses with no acknowledgement

| ID | Condition | What the engine does | Group state after | Status | Test |
| --- | --- | --- | --- | --- | --- |
| E10 | The step is not the last step | The next step comes due (rows E01 to E09) | firing | Decided: B4 | EXC-191: [`TestTheRightPersonAtTheRightMinute`](../../internal/escalation/escalation_test.go), [`TestTheRightPersonAtTheRightMinute`](../../internal/store/escalation_test.go) |
| E11 | The step is the last step and repeats are left | Adds 1 to the loop number. Step 1 comes due at once, with new notification rows, because the loop number is part of the key | firing | Decided: B4, ADR-0006 | EXC-191: [`TestTheRightPersonAtTheRightMinute`](../../internal/escalation/escalation_test.go), [`TestTheRightPersonAtTheRightMinute`](../../internal/store/escalation_test.go) |
| E12 | The step is the last step and no repeat is left, including a repeat count of 0 | Ends the escalation run. Posts one notice with Ack and Resolve buttons in the shared channel. Marks the group unclaimed. Creates no further timer | firing, unclaimed | Notice and mark are Decided: B4, EXC-192. The buttons and "no further timer" are Proposed | EXC-192: [`TestTheRightPersonAtTheRightMinute`](../../internal/escalation/escalation_test.go), [`TestTheRightPersonAtTheRightMinute`](../../internal/store/escalation_test.go), [`TestAnUnclaimedGroup`](../../internal/store/respond_test.go) |
| E13 | A whole loop has paged nobody: every step was skipped by E02, E03, E05 or E09 | Does not start the next loop. Goes to E12 at once. Notices of steps skipped in the same transaction are merged into one message | firing, unclaimed | Proposed | EXC-192: [`TestTheRightPersonAtTheRightMinute`](../../internal/escalation/escalation_test.go), [`TestPeopleWhoCannotBePaged`](../../internal/store/escalation_test.go) |

### C. Actions by a responder

| ID | Condition | What the engine does | Group state after | Status | Test |
| --- | --- | --- | --- | --- | --- |
| E14 | Ack, group firing, at any step and in any loop | Sets the group to acknowledged and records the person. Deletes the pending escalation timers and creates the acknowledgement expiry timer, in the same transaction. Notifications still `pending` are not sent. Clears the unclaimed mark | acknowledged | Decided: ADR-0005, EXC-191. The expiry timer is EXC-192 | EXC-191: [`TestAnAcknowledgementAtAnyMoment`](../../internal/store/escalation_test.go), [`TestAPageThatNobodyNeedsIsNotSent`](../../internal/store/respond_test.go), [`TestAnUnclaimedGroup`](../../internal/store/respond_test.go) |
| E15 | Ack and a step timer are handled at the same instant | The transaction that commits first wins. If the ack commits first, the timer row is gone and the step never runs. If the step commits first, its notifications are `pending`; the notifier checks the group state right before each send and sends none of them. A notification already in `sending` may still arrive | acknowledged | Decided: ADR-0005, ADR-0006 | EXC-191: [`TestAStaleTimerPagesNobody`](../../internal/store/escalation_test.go), [`TestCancelAgainstExecute`](../../internal/store/timer_test.go), [`TestAPageThatNobodyNeedsIsNotSent`](../../internal/store/respond_test.go) |
| E16 | Ack, group already acknowledged | Changes nothing. The answer names the person who acknowledged first. The expiry timer is not extended | acknowledged | Proposed | EXC-192: [`TestTheMatrixOfStatesAndEvents`](../../internal/store/respond_test.go), [`TestAnAlertFromAckToResolve`](../../internal/chat/buttons_test.go) |
| E17 | Ack, group snoozed | Refuses. The answer gives the time the snooze ends. Changes nothing | snoozed | Proposed. The state diagram has no such edge | EXC-192: [`TestTheMatrixOfStatesAndEvents`](../../internal/store/respond_test.go), [`TestASnooze`](../../internal/chat/buttons_test.go) |
| E18 | Ack or snooze, group resolved | Refuses. The answer says the group is resolved. Changes nothing | resolved | No edge in the state diagram is Decided. The answer is Proposed | EXC-192: [`TestTheMatrixOfStatesAndEvents`](../../internal/store/respond_test.go), [`TestAnAlertFromAckToResolve`](../../internal/chat/buttons_test.go) |
| E19 | Snooze, group firing | Sets the group to snoozed and records the person. Deletes the pending escalation timers and creates the snooze expiry timer. Notifications still `pending` are not sent. Clears the unclaimed mark | snoozed | Decided: state diagram, ADR-0008. Durations are Proposed | EXC-192: [`TestTheMatrixOfStatesAndEvents`](../../internal/store/respond_test.go), [`TestAPageThatNobodyNeedsIsNotSent`](../../internal/store/respond_test.go), [`TestAnUnclaimedGroup`](../../internal/store/respond_test.go), [`TestASnooze`](../../internal/chat/buttons_test.go) |
| E20 | Snooze, group acknowledged or snoozed | Refuses. Changes nothing | unchanged | Proposed. The state diagram has no such edge | EXC-192: [`TestTheMatrixOfStatesAndEvents`](../../internal/store/respond_test.go), [`TestAnAlertFromAckToResolve`](../../internal/chat/buttons_test.go) |
| E21 | Resolve by a responder, group firing, acknowledged or snoozed | Sets the group to resolved and records the person. Deletes all timers of the group. Notifications still `pending` are not sent | resolved | Decided: state diagram, flow step 11 | EXC-192: [`TestTheMatrixOfStatesAndEvents`](../../internal/store/respond_test.go), [`TestAPageThatNobodyNeedsIsNotSent`](../../internal/store/respond_test.go), [`TestAnAlertFromAckToResolve`](../../internal/chat/buttons_test.go) |
| E22 | Resolve, group already resolved | Changes nothing. The answer says the group is resolved | resolved | Proposed | EXC-192: [`TestTheMatrixOfStatesAndEvents`](../../internal/store/respond_test.go), [`TestAnAlertFromAckToResolve`](../../internal/chat/buttons_test.go) |
| E23 | Any action by a chat user who is not linked, or who is linked but has no permission on the group | Refuses. Changes nothing. Records the attempt | unchanged | Decided: ADR-0018, EXC-215 | EXC-191, with the chat part in EXC-215: [`TestPressesThatAreRefused`](../../internal/chat/buttons_test.go) |

### D. Timers that return a group to firing

| ID | Condition | What the engine does | Group state after | Status | Test |
| --- | --- | --- | --- | --- | --- |
| E24 | Snooze expiry timer is due, group snoozed | Sets the group to firing. Starts a new escalation run at step 1 of loop 1 and creates its notifications in the same transaction | firing | Return to firing is Decided: EXC-192, ADR-0008. "New run from step 1" is Proposed | EXC-192: [`TestAGroupReturnsToFiring`](../../internal/store/respond_test.go) |
| E25 | Acknowledgement expiry timer is due, group acknowledged (automatic un-ack) | Sets the group to firing and clears the recorded acknowledgement. Starts a new escalation run at step 1 of loop 1 | firing | Return to firing is Decided: EXC-192, ADR-0008. "New run from step 1" is Proposed | EXC-192: [`TestAGroupReturnsToFiring`](../../internal/store/respond_test.go) |
| E26 | A timer is claimed and the group is not in the state the timer expects | Marks the timer executed. Sends nothing and changes nothing | unchanged | Decided for step timers (escalation flowchart: "Stop: nothing to send"). Proposed for the other kinds | EXC-191 for step timers, EXC-192 for expiry timers: [`TestAStaleTimerPagesNobody`](../../internal/store/escalation_test.go), [`TestAStaleTimerChangesNothing`](../../internal/store/respond_test.go) |

### E. Events from the alert source

| ID | Condition | What the engine does | Group state after | Status | Test |
| --- | --- | --- | --- | --- | --- |
| E27 | Resolved event, group firing, acknowledged or snoozed | Sets the group to resolved, recorded as resolved by the source. Deletes all timers of the group. Notifications still `pending` are not sent | resolved | Decided: state diagram, flow step 11 | EXC-192: [`TestTheMatrixOfStatesAndEvents`](../../internal/store/respond_test.go), [`TestAPageThatNobodyNeedsIsNotSent`](../../internal/store/respond_test.go), [`TestAResolveEndsTheRunAndAReopenStartsANewOne`](../../internal/store/escalation_test.go) |
| E28 | Resolved event, and no open group has that fingerprint | Stores the event. Creates no group and no page | none, or resolved | Proposed | EXC-192: [`TestTheMatrixOfStatesAndEvents`](../../internal/store/respond_test.go), [`TestAlertGroups`](../../internal/store/group_test.go) |
| E29 | Firing event with the fingerprint of a firing group | Adds 1 to the counter. Creates no new page. The running escalation is not changed | firing | Decided: A3, flow step 4 | EXC-191: [`TestTheRightPersonAtTheRightMinute`](../../internal/store/escalation_test.go), [`TestTheMatrixOfStatesAndEvents`](../../internal/store/respond_test.go) |
| E30 | Firing event with the fingerprint of an acknowledged or snoozed group | Adds 1 to the counter. State and timers are not changed. Creates no page | unchanged | Decided: flow step 4 | EXC-192: [`TestTheMatrixOfStatesAndEvents`](../../internal/store/respond_test.go), [`TestAnAcknowledgedOrSnoozedGroupIsOpen`](../../internal/store/group_test.go) |
| E31 | Firing event within 5 minutes after the group was resolved | Reopens the group: sets it to firing and starts a new escalation run at step 1 of loop 1 | firing | Reopen is Decided: A3, EXC-158. "New run" is Proposed | EXC-192: [`TestTheMatrixOfStatesAndEvents`](../../internal/store/respond_test.go), [`TestAResolveEndsTheRunAndAReopenStartsANewOne`](../../internal/store/escalation_test.go) |
| E32 | Firing event more than 5 minutes after the group was resolved | Creates a new alert group; row E01 applies to its first step | firing (new group) | Decided: A3 | EXC-191: [`TestAlertGroups`](../../internal/store/group_test.go), [`TestAFiringEventAfterTheReopenWindow`](../../internal/store/escalation_test.go) |

### F. Changes while a run is in progress

| ID | Condition | What the engine does | Group state after | Status | Test |
| --- | --- | --- | --- | --- | --- |
| E33 | A schedule or an override changes during a wait | The next step computes who is on call when it comes due and sees the change. Pages already sent are not recalled | firing | Decided: flow step 8, EXC-178 | EXC-191: [`TestAScheduleThatChangesDuringAWait`](../../internal/store/escalation_test.go) |
| E34 | The policy is edited during a run | Each step is read from the policy as it is when the step comes due. If that step number no longer exists, the engine acts as if the wait of the last step had elapsed (E11 or E12) | firing | Proposed | EXC-191: [`TestAPolicyThatBecameShorter`](../../internal/escalation/escalation_test.go), [`TestAPolicyThatChangesDuringAWait`](../../internal/store/escalation_test.go) |
| E35 | The replica dies in the middle of a step | Nothing was committed. Another replica claims the timer on its next scan. The unique key prevents a second notification row | firing | Decided: ADR-0005, ADR-0006, EXC-190 | EXC-191, with the replica part in EXC-190: [`TestAStepRunsOnceEvenIfItRunsTwice`](../../internal/store/escalation_test.go), [`TestAnotherReplicaTakesTheTimerOfADeadOne`](../../internal/app/engine/timers_test.go) |
| E36 | The same button press is delivered twice | The second press finds the new state and is handled as E16, E20 or E22 | unchanged | Proposed | EXC-192: [`TestAPressThatArrivesTwice`](../../internal/chat/buttons_test.go) |

### G. Working hours

| ID | Condition | What the engine does | Group state after | Status | Test |
| --- | --- | --- | --- | --- | --- |
| E37 | The next escalation is about to begin (E01, E24, E25, E31), the severity is `info`, and the team that owns the service is outside of its working hours | Starts no run and pages nobody. Records until when the group is held and creates the timer `hold_end`. When that is due and the group is still firing, a new run starts at step 1 of loop 1. The same alert with a higher severity starts it at once | firing | Decided: B5, ADR-0005. The details are Proposed ([routing](routing.md)) | EXC-301: [`TestLowSeverityWaitsForWorkingHours`](../../internal/store/hold_test.go) |

### H. After an outage

| ID | Condition | What the engine does | Group state after | Status | Test |
| --- | --- | --- | --- | --- | --- |
| E38 | A step comes due so late that the steps after it would be due as well, because nothing ran in between | Handles them in one transaction as one step, the latest of them. It pages everybody whom one of the steps targets, each person once, and then waits for the whole wait of the latest step, counted from now. The last step of the last loop always gets its wait, so the run does not end in the same transaction. The event log gets one entry `step_merged` for each earlier step | firing | One page per person is Decided: ADR-0033. The rest is Proposed | EXC-360: [`TestStepsThatFellDueTogether`](../../internal/escalation/escalation_test.go), [`TestEscalationScenarios`](../../internal/store/scenario_test.go), [`TestOnePageForEachPersonAfterAnOutage`](../../internal/app/apptest/escalation_test.go) |
| E39 | A step pages somebody, and a page of an earlier step of the run to the same account is not finished | If the earlier page still waits, it ends as `cancelled` and the new one takes its place. If it is being sent, or was sent after the new step came due, it counts for the new step and no other page is created | firing | Proposed | EXC-360: [`TestOnePageAfterAnOutage`](../../internal/store/escalation_test.go) |

## What happens to notifications

The notification states are those of ADR-0006: `pending`, `sending`, `sent`, `failed`. When an alert group leaves firing (rows E14, E19, E21, E27):

| Notification state at that moment | Result | Status |
| --- | --- | --- |
| `pending` | Not sent: the notifier checks the group state right before the send. The row leaves the queue with the reason recorded, and no fallback notification is created | The check is Decided: ADR-0006, EXC-195. The end state of the row is an open point |
| `sending` | May still be delivered. The number is bounded by the requests in flight | Decided: ADR-0006 |
| `sent` | Not recalled. A Telegram message is edited to show the new state, as described in the [message specification](messages.md) | Decided: EXC-215. Details are in that specification |

A new escalation run (rows E24, E25, E31) has a new value in part 2 of the key, so its notifications are new rows and the people are paged again. This is the case ADR-0006 gives as the reason for the 7-part key.

## Open points

| Point | Proposed answer | Decided by |
| --- | --- | --- |
| Default and range of the acknowledgement time limit | 30 minutes; 5 minutes to 24 hours; cannot be turned off | EXC-266 approval |
| Snooze durations | 30 minutes, 1 hour, 4 hours in chat | EXC-266 approval, with the design partner teams of EXC-211 |
| Whether a return to firing restarts at step 1 or continues where the run stopped | Restart at step 1 of loop 1, as a new run | EXC-266 approval; ADR-0008 transition table |
| Edges between acknowledged and snoozed | None | EXC-266 approval |
| A firing, unclaimed group has no next timer, while EXC-384 requires the property "never stuck in a state with no next timer" | The test of EXC-384 treats unclaimed as a defined end of the run. The alternative is a periodic reminder in the shared channel | EXC-266 approval |
| End state of a `pending` notification that is not sent because the group left firing | Either `failed` with a reason that creates no fallback, or a separate state. ADR-0006 names only four states | The transition table required by ADR-0008 (EXC-094) |
| A team with no shared channel | Accepted. The chat in the settings of the server gets its notices, see the [YAML configuration specification](yaml-config.md) | EXC-240 approval |
| The shared channel cannot be reached | The notice is retried like any notification; the failure appears in the send log and in a metric; escalation is not changed | EXC-266 approval |
| Whether a reopened group (E31) pages again | Yes, through a new run | EXC-266 approval |
