# Import from the Opsgenie export

This page maps every field of the [neutral JSON](../opsgenie/neutral-schema.md) of the Opsgenie export tool to the configuration of this project, and lists what cannot be imported. It is the document of backlog task EXC-341 and the basis of EXC-343. The rules that all importers share, among them the split of a schedule in which several people are on call, are in [Import from another on-call system](import.md).

> **Status: Proposed, 2026-12-26.** The reader is implemented in `internal/importer/opsgenie/load`. The neutral format was written from the public documentation of the API and never compared with real data (EXC-142), and no design partner team has provided an export. A test checks that every property of the schema has a row in the tables below.

The importer accepts `schema_version` 1.x with `source.system` `opsgenie`. It ignores a field that a later minor version adds, and lists the name of the field in the report.

## The document

| Field | Becomes |
| --- | --- |
| `schema_version` | Checked |
| `exported_at` | Not used |
| `source.system` | Checked |
| `source.captured_at` | In the first line of the report |
| `source.api_base_url`, `source.capture_manifest_sha256`, `source.tool.name`, `source.tool.version` | Not used |
| `skipped[]` with `id`, `type`, `reason`, `parent_id`, `source_file` | Repeated in the report, so that one list shows everything that is missing |
| `on_call_history[]` with all its fields | Not imported: history is not carried over (requirement F8). One line with the number of schedules |

## Users

| Field | Becomes |
| --- | --- |
| `id` | Only used to find the user from other objects |
| `login_email` | `users[].email` |
| `display_name` | `users[].name`. If it is empty, the email address |
| `time_zone` | `users[].time_zone` |
| `account_role.id`, `account_role.name` | Not imported. New users get the role `user` |
| `blocked` | A blocked user is not imported. A turn, step or override of that user cannot be imported either |
| `verified` | A user who never confirmed the address is imported and reported as changed |
| `locale`, `tags`, `created_at` | Not used |
| `contacts[]` with `id`, `channel`, `source_channel`, `address`, `enabled` | Not imported. One line for each user, with the kinds of contact and without the numbers |

## Teams

| Field | Becomes |
| --- | --- |
| `id` | Only used to find the team from other objects |
| `name` | `teams[].name` |
| `description` | Not imported: a team has none here |
| `members[].user_id` | `teams[].members[].user` |
| `members[].role` | `admin` becomes `manager`; `member` and `other` become `member` |
| `members[].source_role` | Not used |

## Schedules

| Field | Becomes |
| --- | --- |
| `id` | Only used to find the schedule from other objects |
| `name` | `schedules[].name` |
| `description` | Not imported: a schedule has none here |
| `time_zone` | `schedules[].time_zone` |
| `enabled` | A schedule that is turned off is not imported |
| `owner_team_id` | `schedules[].team` |
| `layer_combination` | `union`: every layer adds people. `priority`: a layer with a higher `position` comes first |
| `layers[].id`, `.name` | Only used in the report |
| `layers[].position` | The order of the layers |
| `layers[].starts_at` | `start_date`, `handover_time` and, for weeks, `handover_weekday`, read in `time_zone` |
| `layers[].ends_at` | Rules 4 and 5 for [schedules](import.md#schedules) |
| `layers[].rotation.unit`, `.length` | `type` and `interval`; `hourly` as in rule 1 |
| `layers[].participants[]` with `type`, `id`, `name` | `participants[]`. Only the type `user` can be imported |
| `layers[].restrictions[]` with `start_weekday`, `start_time`, `end_weekday`, `end_time` | `time_windows[]` |
| `overrides[].participant`, `.starts_at`, `.ends_at` | An override |
| `overrides[].layer_ids` | An override of some layers can be imported only if those are all layers of the imported schedule |
| `overrides[].id` | Only used in the report |

Turns are counted in local time, so that a handover stays at the same time of the day when the clocks change. Whether Opsgenie does the same for turns of hours is not documented. In a time zone that changes its clocks, a turn of hours is reported as changed.

## Escalation policies

| Field | Becomes |
| --- | --- |
| `id` | Only used to find the policy from other objects |
| `name` | `escalation_policies[].name` |
| `description` | Not imported: a policy has none here |
| `owner_team_id` | `escalation_policies[].team` |
| `steps[].position` | The order of steps with the same delay |
| `steps[].delay_minutes` | The wait of the step before it is the difference between the two, at least 1 minute |
| `steps[].condition` | `if_not_acknowledged` is what a step does here. `if_not_closed` is reported as changed: here no step follows an acknowledgement |
| `steps[].target.type`, `.id`, `.name` | `target` with `user`, `schedule` or `team` |
| `steps[].target_selection` | See the next table |
| `repeat.count` | `repeat_count`, at most 5. A higher number is reported as changed |
| `repeat.wait_minutes` | The wait of the last step. Zero means no repeat; the last step then waits 5 minutes before the policy ends |
| `repeat.reset_recipient_states` | Not used: every repeat pages everybody here |
| `repeat.close_alert_after_all` | `true` is reported as changed: an alert stays open here |

| Target | `target_selection` | Becomes |
| --- | --- | --- |
| `user` | any | The user |
| `schedule` | `on_call` | The schedule |
| `schedule` | `next_on_call`, `previous_on_call` | Not imported |
| `team` | `team_members`, `team_all` | The team |
| `team` | `team_admins` | The team. Reported as changed: more people are paged |
| `team` | `on_call` | The team. Reported as changed: the routing rules of a team are not in the export, so all members are paged |

## Integrations

| Field | Becomes |
| --- | --- |
| `id` | Only used in the report |
| `name` | `integrations[].name` and the name of its service |
| `type` | `Prometheus` becomes `alertmanager` and `Grafana` becomes `grafana`. Every other type becomes `generic` and is reported as changed: the source sends another format, so it needs a [mapping](yaml-config.md#integrations) |
| `enabled` | An integration that is turned off is not imported |
| `suppress_notifications` | An integration that pages nobody is not imported |
| `owner_team_id` | The team of the service |
| `global` | Not used. A global integration has no team |
| `responders[]` with `type`, `id`, `name` | The escalation policy, see below |
| `ignore_responders_from_payload`, `ignore_teams_from_payload` | `false` is reported once for all integrations: an alert cannot choose its responders here |
| `has_unconverted_rules` | `true` is reported as changed: the filters and rules are not in the export, so every alert is accepted |

The policy of an integration is the first rule that fits:

1. One responder of the type `escalation_policy`: that policy.
2. Responders that are users, schedules or teams: a new policy with the name of the integration and one step for each of them.
3. No responder, or only its own team, and the team owns exactly one policy: that policy. Reported as changed.
4. Its team, as in rule 2. Reported as changed.
5. Without a responder and a team, the integration is not imported.

## What cannot be imported

- Users who are blocked, contact methods, notification rules and forwarding rules of people
- Schedules and integrations that are turned off
- Turns of nobody, of a team or of an escalation policy; turns of hours that do not divide 24
- Layers that end with nothing to take over
- Steps to the next or the previous person on call
- Alert filters, alert actions, policies and routing rules of a team
- Webhook URLs and keys: they are not in the export. The table of URLs names the integration and its type
- Alerts, incidents and on-call history
