# Import from Grafana OnCall

This page describes the objects of Grafana OnCall (the open source version), maps them to the configuration of this project, and lists what cannot be imported. It is the document of backlog task EXC-340 and the basis of EXC-344. The rules that all importers share and the template of the report are in [Import from another on-call system](import.md).

> **Status: Proposed, 2026-12-26.** The capture is implemented in `internal/importer/grafanaoncall/capture` and the reader in `internal/importer/grafanaoncall`. The criterion "checked against the real configuration of a design partner team" is **not met**: no team has provided one. The model below comes from the public API reference and from the behaviour of the source code of the archived repository `grafana/oncall`, read on 2026-12-26. Both were then compared with a sample installation of the public image `grafana/oncall:v1.16.11` that was filled with made-up data; its answers are the [fixtures](../../internal/importer/grafanaoncall/testdata/README.md) of the tests. That project has the license AGPL-3.0, so this page only describes facts, and no code or text of it may be copied into this repository.

## Where the data comes from

Grafana OnCall has an HTTP API under `/api/v1/`, with a key in the header `Authorization`. The importer reads a file and not the API, so that a team can look at the data first, repeat a run, and import after the old system is gone. A second command writes that file:

```text
excubitor grafana-oncall capture -url https://oncall.example.com -out oncall.json
excubitor import grafana-oncall -in oncall.json -dry-run
```

The key comes from the environment variable `GRAFANA_ONCALL_TOKEN` and is never written to the file. The command only sends `GET` requests, follows the pages of each list, and waits when it gets the status 429 (the documented limit is 300 requests in 5 minutes). The file is readable by its owner only. The key is not sent to another host, also if the API redirects there.

The file is one JSON object:

| Key | Content |
| --- | --- |
| `format` | `excubitor-grafana-oncall/1` |
| `captured_at` | The time of the capture in UTC |
| `users`, `teams`, `schedules`, `on_call_shifts`, `escalation_chains`, `escalation_policies`, `integrations`, `routes`, `webhooks`, `personal_notification_rules`, `shift_swaps`, `user_groups` | The objects of the list of this name, as the API returned them. Of `webhooks` only `id` and `name` are kept, because the rest can hold passwords |
| `final_shifts` | For each schedule, by its `id`: the answer of `schedules/{id}/final_shifts` for the 30 days after the capture |
| `failed` | Lists that could not be read, with the reason. The importer repeats them in the report, and the command ends with exit code 1 |

The links in `integrations` hold the secret of the old webhook URL. They are kept, because the table of old to new URLs needs them; so the file is as secret as those URLs.

Two answers of the API are easy to miss. The list `shift_swaps` leaves out swaps that have begun unless it is asked for them, and only the answer for a single swap has its shifts. The capture asks for both.

## The model

| Object | Holds | References |
| --- | --- | --- |
| User | Email address, user name, role, time zone, Slack account | Teams |
| Team | Name. The members are in the users | |
| Schedule | Type `web`, `calendar` or `ical`, time zone, list of shifts | Team, shifts |
| Shift | One event or a rule for repeated events, level, start, duration, users | Users |
| Escalation chain | Name | Team |
| Escalation policy | One step of a chain: position, type and what the type needs | Chain, users, schedule, team |
| Integration | Name, type, link, templates, default route | Team, chain |
| Route | A condition on the payload, position | Integration, chain |

Details that the reference does not say, and that decide who is on call:

1. A shift in a `web` schedule has no time zone of its own and is computed in UTC, also if the schedule has another time zone, which is only used for display. A handover therefore moves by one hour in local time when the clocks change. A shift of a `calendar` schedule is computed in its own time zone, or in that of the schedule.
2. `start`, `rotation_start` and `until` are written without a zone. They are local times of the zone from point 1.
3. The shift with the highest `level` decides. All users of all shifts with this level that overlap are on call together. Overrides come before every level.
4. With `rolling_users`, the turn changes with each `interval` of the `frequency`. A weekly turn changes at `week_start` and not on the weekday of `start`; without the field, the week begins on Monday in a `web` schedule and on Sunday in others. With `daily` and `by_day`, only the days in `by_day` count as turns.
5. The turns are counted from `start`. Before `rotation_start` nobody is on call. In a `web` schedule an event that is running at `rotation_start` counts from then on; in others it does not count. A `recurrent_event` that was made with the API ignores `rotation_start`.
6. When somebody edits a rotation in the web UI, the old shift gets an `until` and a new one takes over at that instant. The event that is running at `until` still goes on to its end, unless it is the first one of its turn. So after an edit the person of the old shift can be on call for a while together with the one of the new shift. Here the new one takes over alone, and the report names the time.
7. In a time zone ahead of UTC, a rotation by the hour that was made with the API can have turns in which nobody is on call. That is a fault there. Here these turns have their people, and the report says so.

Point 6 is why a schedule usually holds shifts that are over. They need no attention, so the report only counts them.

## Users and teams

| Field | Becomes |
| --- | --- |
| User `id`, `grafana_id` | Only used to find the user |
| User `email` | `users[].email`. A user without one cannot be imported |
| User `username` | `users[].name` |
| User `timezone` | `users[].time_zone` |
| User `role` | Not imported. New users get the role `user` |
| User `teams` | `teams[].members[]` with the role `member` |
| User `slack` | Not imported: people link their chat account themselves |
| Team `id`, `grafana_id` | Only used to find the team |
| Team `name` | `teams[].name` |
| Team `email`, `avatar_url` | Not used |
| `personal_notification_rules` | Not imported. One line for each user who has some |
| `user_groups` | Not imported: they are groups in Slack |

## Schedules

| Field | Becomes |
| --- | --- |
| Schedule `name`, `team_id` | `schedules[].name`, `.team` |
| Schedule `type` | `web` and `calendar` can be imported. `ical` cannot: the shifts are in a calendar elsewhere |
| Schedule `time_zone` | `UTC` for `web`, see point 1. Otherwise `schedules[].time_zone` |
| Schedule `ical_url_overrides` | The overrides in it are not imported. Reported as changed |
| Schedule `slack`, `on_call_now`, `enable_web_overrides` | Not used |
| Shift `type` | See the next table |
| Shift `time_zone` | All shifts of a schedule must have the same one. Otherwise the schedule cannot be imported |
| Shift `level` | The order of the layers: a higher level comes first |
| Shift `start`, `rotation_start` | `start_date`, `handover_time` and `handover_weekday`. The participants begin with the person whose turn it is then |
| Shift `duration` | `time_windows[]`, unless it is as long as the turn |
| Shift `frequency`, `interval` | `type` and `interval` |
| Shift `by_day` | `time_windows[].weekdays`; with `daily`, one weekly layer for each day |
| Shift `week_start` | `handover_weekday` |
| Shift `until` | Rules 4 and 5 for [schedules](import.md#schedules) |
| Shift `users` | Everybody in it is on call together |
| Shift `rolling_users` | `participants[]`. Several people in one turn are on call together |
| Shift `start_rotation_from_user_index` | The first participant |
| Shift `by_month`, `by_monthday` | Cannot be imported |
| Shift swap | One that was taken and is not over becomes an override. Others are not imported |

| Shift `type` | Becomes |
| --- | --- |
| `rolling_users` | One layer for each person who can be on call at once |
| `recurrent_event` | The same, with one participant in each layer |
| `override` | An override |
| `single_event` | An override, if its level is above that of every rotation. If it is over, nothing. Otherwise the event is left out, and the report has its time. The rest of the schedule is imported |

Because layers have an order here, a rotation that cannot be imported makes the importer skip the whole schedule (rule 7).

`final_shifts` says who is on call according to Grafana OnCall itself. EXC-345 compares it with the imported schedules, so the comparison does not depend on the reading of the rules above. Two differences are intended, those of points 6 and 7, and both are in the report.

## Escalation chains

A chain with its steps in the order of `position` becomes one escalation policy. A `wait` becomes the wait of the step before it, rounded up to minutes; several in a row are added.

| Step `type` | Becomes |
| --- | --- |
| `notify_on_call_from_schedule` | A step with the schedule |
| `notify_persons` | One step for each person |
| `notify_team_members` | A step with the team |
| `wait` | `wait_minutes` of the step before |
| `repeat_escalation` | `repeat_count` 5, which is how often Grafana OnCall repeats |
| `notify_person_next_each_time`, `notify_user_group`, `notify_whole_channel`, `trigger_webhook`, `resolve`, `declare_incident` | Not imported |
| `notify_if_time_from_to`, `notify_if_num_alerts_in_window` | Not imported. The steps after it then always run. Reported as changed |

`important: true` is reported as changed, once for each chain: here people have one way of being paged and not two.

## Integrations and routes

| Field | Becomes |
| --- | --- |
| Integration `name` | `integrations[].name` and the name of its service |
| Integration `team_id` | The team of the service |
| Integration `type` | `alertmanager` and `legacy_alertmanager` become `alertmanager`. `grafana`, `grafana_alerting` and `legacy_grafana_alerting` become `grafana`. Every other type becomes `generic` and is reported as changed, because it needs a [mapping](yaml-config.md#integrations) |
| Integration `link` | The old URL in the table of URLs. Not sent to the server |
| Integration `inbound_email` | Not imported. Reported if there is one |
| Integration `templates` | Not imported. Reported as changed if one is set. `grouping_key` and `resolve_signal` decide which alerts belong together, so the line names them |
| Integration `default_route` | `escalation_policy`. Without a chain, the integration cannot be imported, because every alert has a route here |
| Route `routing_type`, `routing_regex` | `routes[].condition`, if it is a `jinja2` template that only compares `payload.commonLabels` with fixed texts, joined by `and`, and the type of the integration is known here. `{{ payload.commonLabels.team == "data" }}` becomes `labels["team"] == "data"`. Everything else is not imported: a regular expression over the whole payload has no counterpart |
| Route `escalation_chain_id`, `position` | The policy and the order of the condition |
| Route `slack` | Not imported |
| `webhooks` | Not imported |

Alerts of a route that is not imported take the next route that fits, or the default route. The line in the report has the text of the condition, so that somebody can write it anew as a [condition](routing.md#conditions).

## What cannot be imported

- Schedules from an iCal calendar, monthly shifts, shifts in several time zones, turns of hours that do not divide 24
- Shifts that end with nothing to take over
- Rotations in which events are longer than a turn, or in which some turns have gaps that windows cannot express
- Steps that call a webhook, page a Slack group or a channel, resolve the alert, or depend on the time or the number of alerts
- Routes with a regular expression, or with a template that does more than compare labels
- Templates, outgoing webhooks, personal notification rules, contact data
- Alert groups, resolution notes and past shifts: history is not carried over (requirement F8)

## Open points

| Point | Proposed answer |
| --- | --- |
| Whether a second command for the capture is right | Yes. The alternative, an importer that calls the API itself, cannot be repeated once the old system is gone |
| Web schedules in UTC | Keep who is on call. The owner of a schedule can choose a local time zone afterwards |
| Which OnCall versions this holds for | The last one before the archive, v1.16.11. Older versions are not checked |
| The person who stays on call after an edit (point 6) | Not imported. It would take a second schedule for all time, and the edit was not made for that |
