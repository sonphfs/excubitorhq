# Routing

This page says which people an alert reaches, and when. It is the specification of requirement B5 and of backlog task EXC-301 (milestone M1b).

> **Status: Proposed, 2026-12-26.** All of it is in the code. The rules are in `internal/routing`, their conditions in `internal/expr/condition.go`, and the engine follows them through `internal/store/inbox.go`, with tests in `route_test.go` of `internal/store` and `internal/app/engine`. Working hours are in `internal/schedule/hours.go`, and the hold is the function `page` in `internal/store/escalation.go`, with tests in `internal/store/hold_test.go`. "Proposed" in the tables marks what the sources do not say.

## Routes

An integration has a default escalation policy and an ordered list of routes. A route is a condition and the escalation policy for the alerts that meet it.

```yaml
integrations:
  - name: Prometheus
    service: Cluster
    source_type: alertmanager
    escalation_policy: Platform policy # the default route
    routes:
      - condition: severity == "critical" && !working_hours
        escalation_policy: Night policy
      - condition: labels.team == "database"
        escalation_policy: Database policy
```

| Aspect | Rule | Status |
| --- | --- | --- |
| Which route | The first one whose condition is met. The others are not looked at | Decided: B5, EXC-301 |
| No route is met | The default escalation policy of the integration. Every integration must have one, except for the integration `Default` of the server, whose alerts then go to the chat in the settings of the server | Decided: B5, EXC-193 |
| Where the list is | On the integration, with up to 50 routes. There is no list for the whole organization | Proposed |
| Policy of a service | A service has none. The policy of the integration is the default route (open point O5 of the [acceptance criteria](acceptance-criteria.md)) | Proposed |
| When it is decided | When a group starts to fire: a new one, one that is reopened, or a held one that gets worse. The group keeps the route until it fires anew, also after a snooze or an acknowledgement ends | Proposed |
| A policy of a route is deleted | Not possible while a route names it. After that, open groups with this route take the default route | Proposed |
| An alert that cannot be read | It meets no condition and goes to the shared channel of the team, as before | Proposed |

### Conditions

A condition is a CEL expression that is true or false ([ADR-0016](../adr/0016-expression-language-and-sandbox.md)). It is checked when it is saved.

| Variable | Type | Value |
| --- | --- | --- |
| `severity` | text | `critical`, `warning` or `info` |
| `labels` | texts by name | The labels of the alert, as the mapping made them |
| `title` | text | The title of the alert |
| `working_hours` | true or false | Whether the team works now, see below. Always true for a team without working hours |

| Aspect | Rule | Status |
| --- | --- | --- |
| A label is missing | A condition that needs it is not met, whatever it compares: `labels.env != "prod"` is not met by an alert without `env`. For such an alert write `!("env" in labels) \|\| labels.env != "prod"` | Proposed |
| Any other error | The condition is not met, and the server logs the number of the route. The next routes and the default route remain | Proposed |
| Limits | 2,000 characters. 200,000 units of cost and 500 milliseconds for one condition, 1 second for all of an alert | Proposed |

## Preview

`POST /v1/integrations/{integration_id}/alert_previews` says whom an alert would page. It takes the payload as the source sends it, and an instant up to 90 days ahead (EXC-302).

| Aspect | Rule | Status |
| --- | --- | --- |
| What it answers | The alert that the mapping makes, the route, the policy, the end of a hold, the first step that pages, its people or its chat channel, and the steps that do not reach everybody | Decided: B5, EXC-302 |
| Which rules it follows | The same functions as a real alert, with the configuration of now | Proposed |
| What it leaves out | Groups that are open: it takes the alert for a new one. It neither stores nor sends anything | Proposed |
| Who may ask | Everybody who is signed in | Proposed |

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
