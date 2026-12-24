# Opsgenie entity model and neutral export schema

This page describes the Opsgenie objects the export tool reads, and how each one maps to the neutral JSON format in [schemas/opsgenie-export/v1.schema.json](../../schemas/opsgenie-export/v1.schema.json). It prepares backlog task EXC-135 ([backlog](../backlog.md)). The conversion tasks EXC-138, EXC-139, EXC-140 and EXC-144 produce documents in this format, and EXC-141 fills its `skipped` array.

> **Status: Proposed, 2026-12-24.** The mapping is implemented by the convert command ([convert.md](convert.md)). The model is written from the vendor's public API documentation only. No real Opsgenie account has been available to the project, so nothing here was tested against real data (EXC-056, EXC-057). Fields marked "unverified" come from memory or from an assumption, not from a page that was read.

## Sources read

All pages were fetched on 2026-12-24 with an automated fetch tool that returns an extract of the page, not the full text. Field lists below come from those extracts. A human has not compared them with the pages line by line.

| Page | URL | Result |
| --- | --- | --- |
| API overview | `https://docs.opsgenie.com/docs/api-overview` | Read. Gives the EU base URL and the end-of-support notice only |
| User API | `https://docs.opsgenie.com/docs/user-api` | Read |
| Contact API | `https://docs.opsgenie.com/docs/contact-api` | Read |
| Team API | `https://docs.opsgenie.com/docs/team-api` | Read |
| Schedule API | `https://docs.opsgenie.com/docs/schedule-api` | Read |
| Schedule Rotation API | `https://docs.opsgenie.com/docs/schedule-rotation-api` | Read |
| Schedule Override API | `https://docs.opsgenie.com/docs/schedule-override-api` | Read |
| Escalation API | `https://docs.opsgenie.com/docs/escalation-api` | Read |
| Integration API | `https://docs.opsgenie.com/docs/integration-api` | Read |
| Who is On Call API | `https://docs.opsgenie.com/docs/who-is-on-call-api` | Read |
| API rate limiting | `https://docs.opsgenie.com/docs/api-rate-limiting` | Read |
| Vendor developer site | `https://developer.atlassian.com/cloud/opsgenie/` | Not read: the server answered 404. No Opsgenie reference was found on that site |

Not read: the pages for notification rules, forwarding rules, custom user roles, team routing rules, services, heartbeats, maintenance and policies. Those objects are outside EXC-135 and are listed under [What is not mapped](#what-is-not-mapped).

## Opsgenie entity model

The API base URL is `https://api.opsgenie.com`, or `https://api.eu.opsgenie.com` for an account on the EU instance. Every response wraps its payload in a `data` field next to `took` and `requestId`.

| Entity | Read with | Holds | References |
| --- | --- | --- | --- |
| User | `GET /v2/users` (paged with `limit` and `offset`), `GET /v2/users/:id` | Login email, full name, account role, time zone, locale, blocked and verified flags, tags, postal address, free-form details, contacts | None |
| Contact | `GET /v2/users/:id/contacts` | Method (`email`, `sms`, `voice`), destination, enabled flag | User |
| Team | `GET /v2/teams` (not paged, no members), `GET /v2/teams/:id` (with members) | Name, description, members with a role of `admin` or `user` | User |
| Schedule | `GET /v2/schedules`, `GET /v2/schedules/:id` | Name, description, time zone, enabled flag, owner team, rotations | Team |
| Rotation | Inside a schedule, or `GET /v2/schedules/:id/rotations` | Start and end date, type (`hourly`, `daily`, `weekly`), length, ordered participants, time restriction | User, team, escalation |
| Override | `GET /v2/schedules/:id/overrides` | Alias, one user or `none`, start and end date, the rotations it applies to | User, rotation |
| Escalation | `GET /v2/escalations`, `GET /v2/escalations/:id` | Name, description, owner team, rules, repeat settings | User, schedule, team |
| Integration | `GET /v2/integrations` (id, name, type, enabled, team), `GET /v2/integrations/:id` (settings) | Type, enabled flag, owning team, responders, flags, alert filter and actions | Team, user, schedule, escalation |
| Schedule timeline | `GET /v2/schedules/:id/timeline` with `date`, `interval`, `intervalUnit` | Periods per rotation: start, end, type, recipient | Schedule, rotation, user |
| On-call at one instant | `GET /v2/schedules/:id/on-calls` with `date` | The participants on call at that instant | Schedule, user |

## The neutral format

The format is this project's own. Field names follow the project's data model (`schedule`, `rotation`, `override`, `escalation_policy`, `escalation_step` in [system-analysis.md](../../system-analysis.md)), not the source API.

- **Top level.** `schema_version`, `exported_at`, `source`, then one array per entity: `users`, `teams`, `schedules`, `escalation_policies`, `integrations`, the optional `on_call_history`, and `skipped`.
- **Versioning.** The file name carries the major version (`v1.schema.json`). `schema_version` is `MAJOR.MINOR`, for example `1.0`. Proposed rule: a minor version only adds optional fields; anything else is a new major version and a new file.
- **Identifiers.** Source identifiers are kept unchanged in `id`. References (`user_id`, `owner_team_id`, `layer_ids`, `schedule_id`) point to those values.
- **Time.** Instants are RFC 3339 in UTC with the `Z` suffix. Restriction windows are wall-clock times read in the schedule's `time_zone`, which matches the project's rule "rules stored in local time with an IANA time zone; instants in UTC".
- **Strictness.** Every object sets `additionalProperties` to false. An unknown source field is never copied through; it is either mapped below or listed as not mapped.
- **Secrets.** The format has no field for a key, token or password. See [export-threat-model.md](export-threat-model.md).
- **History is optional.** `on_call_history` is present only when the user asks for it with `-history-from`. It has one entry per schedule and unbroken time range.
- **Skipped objects.** Each entry of `skipped` has `id`, `type` and `reason`, plus optional `parent_id` and `source_file`. EXC-141 requires one report line per skipped object; the report format itself belongs to EXC-136.

## Mapping table

"Source" is the field in the Opsgenie response. "Neutral" is the path in the neutral document. Fields not listed here are in [What is not mapped](#what-is-not-mapped).

### Document header (written by the tool)

| Source | Neutral | Note |
| --- | --- | --- |
| (none) | `schema_version`, `exported_at` | Set by the conversion step |
| Manifest of the raw capture | `source.system`, `source.api_base_url`, `source.captured_at`, `source.capture_manifest_sha256` | `system` is always `opsgenie`. The base URL never holds a key. The hash is optional |
| (none) | `source.tool.name`, `source.tool.version` | The tool that wrote the document |
| An object that could not be converted | `skipped[].id`, `.type`, `.reason`, `.parent_id`, `.source_file` | Filled by EXC-141 |

### Users and contacts (EXC-138)

| Source | Neutral | Note |
| --- | --- | --- |
| `id` | `users[].id` | |
| `username` | `users[].login_email` | The source uses the login email as the user name |
| `fullName` | `users[].display_name` | |
| `role.id`, `role.name` | `users[].account_role.id`, `.name` | Kept as text. Not mapped to a role of this project |
| `timeZone` | `users[].time_zone` | Assumed to be an IANA name; unverified |
| `locale` | `users[].locale` | |
| `blocked`, `verified` | `users[].blocked`, `users[].verified` | |
| `tags` | `users[].tags` | |
| `createdAt` | `users[].created_at` | Converted to UTC |
| `userContacts[].id` or contact `id` | `users[].contacts[].id` | |
| `userContacts[].contactMethod` or contact `method` | `users[].contacts[].channel`, `.source_channel` | `email`, `sms`, `voice` map by name; `mobile` to `mobile_push` (unverified); any other value to `other` |
| `userContacts[].to` or contact `to` | `users[].contacts[].address` | Copied unchanged. The documented example writes a phone number as country code, a hyphen, then the number |
| `userContacts[].enabled` or contact `status.enabled` | `users[].contacts[].enabled` | |

### Teams (EXC-138)

| Source | Neutral | Note |
| --- | --- | --- |
| `id`, `name`, `description` | `teams[].id`, `.name`, `.description` | |
| `members[].user.id` | `teams[].members[].user_id` | The list response has no members, so each team is read one by one |
| `members[].role` | `teams[].members[].role`, `.source_role` | `admin` to `admin`, `user` to `member`, anything else to `other`. A member whose user is not in `users` goes to `skipped` |

### Schedules, rotations and overrides (EXC-139)

| Source | Neutral | Note |
| --- | --- | --- |
| `id`, `name`, `description`, `enabled` | `schedules[].id`, `.name`, `.description`, `.enabled` | |
| `timezone` | `schedules[].time_zone` | |
| `ownerTeam.id` | `schedules[].owner_team_id` | `null` when absent |
| (none) | `schedules[].layer_combination` | Always `union` for this source: every rotation contributes its own on-call person. Unverified; taken from memory, not from a page read |
| `rotations[].id`, `.name` | `schedules[].layers[].id`, `.name` | |
| Order in `rotations` | `schedules[].layers[].position` | Zero-based |
| `rotations[].startDate`, `.endDate` | `schedules[].layers[].starts_at`, `.ends_at` | Converted to UTC; `ends_at` is `null` when absent |
| `rotations[].type`, `.length` | `schedules[].layers[].rotation.unit`, `.length` | `length` defaults to 1. A type outside `hourly`, `daily`, `weekly` sends the layer to `skipped` |
| `rotations[].participants[]` | `schedules[].layers[].participants[]` | Order kept. `user` to `user`, `team` to `team`, `escalation` to `escalation_policy`, `none` to `nobody` |
| `timeRestriction` of type `time-of-day` | One `restrictions[]` window with `start_time`, `end_time` | The pages disagree on whether this is one `restriction` object or a `restrictions` list; the converter accepts both |
| `timeRestriction` of type `weekday-and-time-of-day` | One `restrictions[]` window per item, with `start_weekday`, `end_weekday` | Hour and minute become `HH:MM` |
| Override `alias` | `schedules[].overrides[].id` | Unique within one schedule only |
| Override `user` | `schedules[].overrides[].participant` | A user, or `nobody` for the source value `none` |
| Override `startDate`, `endDate` | `schedules[].overrides[].starts_at`, `.ends_at` | |
| Override `rotations[].id` | `schedules[].overrides[].layer_ids` | An empty array means every layer |

### Escalations (EXC-140)

| Source | Neutral | Note |
| --- | --- | --- |
| `id`, `name`, `description` | `escalation_policies[].id`, `.name`, `.description` | |
| `ownerTeam.id` | `escalation_policies[].owner_team_id` | |
| Order in `rules` | `escalation_policies[].steps[].position` | Zero-based |
| `rules[].delay.timeAmount`, `.timeUnit` | `steps[].delay_minutes` | Converted to minutes. An unknown unit sends the step to `skipped`. Whether the delay counts from the start of the escalation or from the previous rule is unverified |
| `rules[].condition` | `steps[].condition` | `if-not-acked` to `if_not_acknowledged`, `if-not-closed` to `if_not_closed` |
| `rules[].recipient` | `steps[].target` | Type `user`, `schedule` or `team` |
| `rules[].notifyType` | `steps[].target_selection` | `default` to `on_call`, `next` to `next_on_call`, `previous` to `previous_on_call`, `users` to `team_members`, `admins` to `team_admins`, `all` to `team_all` |
| `repeat.waitInterval`, `.count` | `repeat.wait_minutes`, `.count` | A wait of 0 means no repeat |
| `repeat.resetRecipientStates`, `.closeAlertAfterAll` | `repeat.reset_recipient_states`, `.close_alert_after_all` | |

### Integrations (EXC-140)

| Source | Neutral | Note |
| --- | --- | --- |
| `id`, `name`, `type`, `enabled` | `integrations[].id`, `.name`, `.type`, `.enabled` | `type` is kept as text |
| `teamId` | `integrations[].owner_team_id` | Present in the list response only |
| `isGlobal` | `integrations[].global` | |
| `suppressNotifications` | `integrations[].suppress_notifications` | |
| `ignoreRespondersFromPayload`, `ignoreTeamsFromPayload` | `integrations[].ignore_responders_from_payload`, `.ignore_teams_from_payload` | |
| `responders[]` | `integrations[].responders[]` | The item shape of a real response is unverified. An item without an `id` is looked up by its name; an unknown or shared name sends it to `skipped` |
| `alertFilter`, `alertActions`, `sendAlertActions` present | `integrations[].has_unconverted_rules` set to `true` | The rules themselves are not converted in version 1 |

### "Who was on call when" history (EXC-144)

| Source | Neutral | Note |
| --- | --- | --- |
| Timeline `_parent.id` | `on_call_history[].schedule_id` | |
| Timeline `startDate`, `endDate` | `on_call_history[].range_start`, `.range_end` | Timelines of neighboring months are joined, then cut to the chosen time |
| `finalTimeline.rotations[].id` | `periods[].layer_id` | |
| `periods[].startDate`, `.endDate` | `periods[].starts_at`, `.ends_at` | |
| `periods[].type` | `periods[].kind` | `default` to `rotation`, `override` to `override`, `forwarding` to `forwarding`, anything else to `other`. Only these three values appear in the page extract |
| `periods[].recipient` | `periods[].on_call` | |
| `periods[].fromUser` | `periods[].forwarded_from` | |
| `periods[].flattenedRecipients` | `periods[].resolved_user_ids` | The page says the field exists for finished periods but does not show its shape. Read as a list of objects with `type` `user` and an `id`; a period with anything else is reported and left out. Unverified |

## What is not mapped

| Source | Why |
| --- | --- |
| User `userAddress` (postal address), `skypeUsername`, `details` (free-form properties) | Personal data the importer has no use for. Proposed: drop them, and say so in the tool's documentation |
| Integration `apiKey` and any other secret | The format has no field for secrets. The Get Integration sample does not show a key; whether a real response can hold one is unverified |
| Integration `alertFilter`, `alertActions`, `sendAlertActions`, `allow*Access` flags, `isAdvanced` | Rules specific to the source's alert pipeline. Only their presence is recorded |
| Integration webhook URL | Not part of the responses read. Requirement F8 asks for a table of old and new webhook URLs; the old URL cannot come from this data |
| Timeline `baseTimeline`, `overrideTimeline`, `forwardingTimeline` | `finalTimeline` already holds the result. They stay in the raw capture |
| Notification rules, forwarding rules, custom user roles, team routing rules, services, heartbeats, maintenance, alert and notification policies | Outside the list in EXC-135. Their pages were not read. Whether the raw capture of EXC-137 should include them is an open point |
| Alerts, incidents and their logs | Outside the scope of the tool: requirement F8 says history is not carried over |

## Verification

What was run on 2026-12-24:

- `python3 -m json.tool` parses both `v1.schema.json` and `example-minimal.json`.
- A checker written for this task with the Python standard library only validated [example-minimal.json](../../schemas/opsgenie-export/example-minimal.json) against the schema. It enforces `type`, `required`, `properties`, `additionalProperties`, `items`, `enum`, `const`, `pattern`, `minimum`, `minLength` and local `$ref`. It stops with an error if the schema uses any other keyword, and the schema uses none.
- The checker then altered the example in 14 ways (a missing required field, a wrong type, a value outside an enum, an extra property, a broken pattern, a negative number, an empty string) and rejected all 14.

What was not validated:

- The schema was not checked by a full JSON Schema 2020-12 validator or against the 2020-12 meta-schema. Python on the machine has no `jsonschema` module and no package was installed. Since EXC-138 the Go tests check the example and every converted document with a full validator.
- `format: date-time` is not enforced; timestamps are checked by `pattern` only, so an impossible date such as month 13 passes.
- References between objects (`user_id`, `owner_team_id`, `layer_ids`, `schedule_id`) and uniqueness of `id` are outside the schema. The checker only confirmed that the example has no dangling team or member reference.
- The checker is a scratch file and is not in the repository.
- No real Opsgenie response was converted or compared with the mapping table.

## Open points

1. **Layer semantics.** This project's requirement B2 says upper layers override lower ones. The source is believed to treat rotations as parallel (`layer_combination: union`). This is unverified and decides whether an importer can load a multi-rotation schedule without change.
2. **Escalation delay.** Whether `delay_minutes` counts from the start of the policy or from the previous step must be confirmed on a real account. Requirement B4 limits a wait to 1 to 60 minutes and repeats to 5; a source policy outside those limits is valid in this format, and the importer decides what to do with it.
3. **Source of the history.** Proposed: the schedule timeline, because it returns periods with a start and an end. The on-call endpoint returns one instant per request. How far back either endpoint answers is not documented.
4. **Team roles.** The format keeps `admin`, `member` and `other`. The mapping to the four roles of requirement F5 is left to the importer.
5. **Phone numbers.** Kept as the source writes them. Converting to E.164 is proposed for the importer, not for this format.
6. **Dropped personal fields.** Dropping postal address, Skype name and free-form details is a proposal; the project owner may prefer to keep `details`.
7. **Schema identifier.** The schema has no `$id`. A stable URL depends on the final project name and on where schemas are published.
8. **Reason codes.** `skipped[].reason` is free text. EXC-136 may add a fixed list of reason codes; that would be a minor version.
9. **Scope of the raw capture.** EXC-137 lists six kinds of object. Notification rules and forwarding rules affect who is paged and cannot be fetched after 2027-04-05; capturing them raw, without converting them, costs little. Not decided.
10. **Anonymizer.** EXC-052 must cover every field marked personal data in the schema: `login_email`, `display_name`, `contacts[].address`, and the `name` of a participant reference.
