# Routing

This page says which people an alert reaches, and when. It is the specification of requirement B5 and of backlog task EXC-301 (milestone M1b).

> **Status: Proposed, 2026-12-26.** Working hours and the hold are in the code: `internal/schedule/hours.go` and the function `page` in `internal/store/escalation.go`, with tests in `internal/store/hold_test.go`. "Proposed" in the tables marks what the sources do not say.

## Working hours

| Aspect | Rule | Status |
| --- | --- | --- |
| Where they are | On the team: a time zone and 1 to 50 time windows with weekdays, in the same form as the windows of a schedule. A team can have none | Time zone of the team: B5. The form is Proposed |
| Whose hours count | Those of the team that owns the service of the integration. Without a service, those of the team that owns the default policy of the integration | B5. The second part is Proposed |
| Clock changes | The same rules as for a schedule ([rules R1 to R3](schedule-dst.md)) | Proposed |
| Public holidays | Not known. A holiday counts as a working day | Proposed |

## The hold

An alert of low severity that comes outside of the working hours pages nobody until they begin.

| Aspect | Rule | Status |
| --- | --- | --- |
| Low severity | `info`. A `warning` and a `critical` alert page at once. A mapping can give an alert another severity | B5 says "low-severity". That it is `info` is Proposed |
| What happens | The alert group is created, is `firing`, and shows until when it is held. The timer `hold_end` starts the escalation at the first instant of the next working hours | B5, [ADR-0005](../adr/0005-leaderless-timers-and-periodic-work.md) |
| Every start of an escalation | The rule holds for a new group, for one that fires again after a resolve, and for the end of a snooze or an acknowledgement | Proposed |
| It gets worse | If the same alert comes again with a higher severity, it pages at once. The other way round, an escalation that has begun goes on | Proposed: doubt makes an alert louder |
| Somebody acts | The group can be acknowledged, snoozed and resolved like any other. Its hold ends | Proposed |
| The source resolves it | Nobody is paged. The shared channel hears that it was resolved | Proposed |
| The hours change | A group that is held already keeps its time | Proposed |
| The server was down | A timer that is late starts the escalation at once, even if the working hours are over again | Proposed |
| No working hours | The alert pages at once | Proposed |
