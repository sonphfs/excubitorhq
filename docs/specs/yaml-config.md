# YAML configuration file and the `apply` command

This page specifies the declarative configuration file of the first alpha and the `apply` command that sends it to the server: the configuration blocks, the validation rules, the format of error messages, the preview mode and a complete example. It prepares backlog tasks EXC-240 (specification), EXC-241 (the command, requirement N24) and EXC-242 (the example with a golden test), all in milestone M1a.

> **Status: design phase, Proposed, 2026-12-24.** No code exists; the command and the file format have not been run. The behaviours required by EXC-241 are marked "Decided". Key names, flag names, limits, codes and output layouts are not given by the sources and are marked "Proposed". EXC-240 is done only when a design partner team can write its own configuration from the examples; no design partner team has been recruited yet (EXC-051).

Sources: tasks EXC-240, EXC-241, EXC-242, EXC-176, EXC-178, EXC-193 and EXC-226 in the [backlog](../backlog.md); [ADR-0016](../adr/0016-expression-language-and-sandbox.md) (CEL, checked on save); [ADR-0030](../adr/0030-authentication-in-first-releases.md) (accounts and tokens); [ADR-0032](../adr/0032-alert-source-integration-model.md) (presets); [ADR-0020](../adr/0020-secret-and-token-management.md) (Proposed: envelope encryption; tokens stored as hashes); design correction D16 in the [implementation analysis](../implementation-analysis.md). Where a name is not given by those sources, this page follows the [schema v0 draft](../design/schema-v0.md), which is itself a proposal; the names that differ from it are listed under Open points.

## Why a file

The alpha has no web UI. Configuration is the API plus `apply` from YAML (implementation analysis, section 3). The file is meant to be kept in version control and reviewed like code, so it must be safe to publish inside a team: it holds no secret.

## The file

| Rule | Detail | Status |
| --- | --- | --- |
| Format | One YAML document in UTF-8 | Decided: EXC-240 names YAML |
| Top-level keys | `version`, `users`, `teams`, `schedules`, `escalation_policies`, `services`, `integrations` | Proposed |
| `version` | Required. The only accepted value is `1` | Proposed |
| Unknown keys | Rejected at every level, with the line of the key | Proposed |
| Duplicate keys | Rejected | Proposed |
| Anchors, aliases, tags, several documents | Rejected | Proposed |
| Size | At most 1 MiB | Proposed |
| Values that look like numbers or dates | Local times, dates and chat identifiers must be quoted strings. Some YAML parsers read an unquoted `12:30` as a number and an unquoted `2028-09-04` as a date | Proposed |
| Object identity | Every object has a `key`: lowercase letters, digits and hyphens, 1 to 63 characters, starting with a letter or digit, unique within its block. Objects refer to each other by `key`. A `key` cannot be changed; a new `key` is a new object | Proposed |
| Order | The order of blocks and of objects in a block has no meaning. The order inside `participants` and `steps` has | Proposed |

## Configuration blocks

### `users`

| Key | Required | Rule |
| --- | --- | --- |
| `key` | Yes | See object identity |
| `name` | Yes | Display name, 1 to 80 characters |
| `email` | Yes | Sign-in name of the local account; unique in the file |
| `role` | Yes | `admin` or `user`. M1a has 2 roles (EXC-228); the sources do not name them. The names follow the schema v0 draft and are Proposed |
| `time_zone` | Yes | IANA zone name |
| `contact_methods` | No | List of contact methods, see below |

A user created by `apply` has no password. The person sets one through a one-time code, in line with "there is no default password" (ADR-0030). The exact flow is Proposed.

### Contact methods

A contact method is an entry of `users[].contact_methods`.

| `type` | Other keys | Rule |
| --- | --- | --- |
| `email` | `address` | Used for the email copy of a page. Email never counts as a paging channel (EXC-178) |
| `telegram` | none | Declares that the person is expected to be paged on Telegram. The file never holds a Telegram user identifier: the link is made by the person with a one-time code or a deep link and is stored in `chat_identity` (ADR-0018, EXC-214). `apply` never creates or removes a link |

Phone contact methods for SMS and voice arrive in M1c (EXC-480) and are rejected in version 1 of the file. Their numbers would be written in international format, for example `+10000000001`.

### `teams`

| Key | Required | Rule |
| --- | --- | --- |
| `key`, `name` | Yes | |
| `time_zone` | Yes | IANA zone name; used for times shown in the shared channel |
| `shared_channel` | Yes | `type: telegram` and `chat_id`, a quoted string. The escalation engine posts notices there (EXC-191, EXC-192). Requiring it is Proposed |
| `members` | Yes | List of entries, at least 1. Each entry has `user` (a user key) and `role` (`manager` or `member`) |

The sources do not name the team roles of EXC-176. The names `manager` and `member` follow the schema v0 draft and are Proposed. What a manager may do in M1a is an open point.

### `schedules`

The meaning of every key is in the [schedule and DST specification](schedule-dst.md).

| Key | Required | Rule |
| --- | --- | --- |
| `key`, `name`, `team` | Yes | `team` is a team key |
| `time_zone` | Yes | IANA zone name |
| `rotation.type` | Yes | `daily` or `weekly` |
| `rotation.handover_time` | Yes | Quoted local time `"HH:MM"` |
| `rotation.handover_weekday` | For `weekly` | `monday` to `sunday`; forbidden for `daily` |
| `rotation.start_date` | Yes | Quoted local date `"YYYY-MM-DD"`; for `weekly` it falls on `handover_weekday` |
| `rotation.participants` | Yes | Ordered list of user keys, at least 1 |

Overrides are not in the file. They are created through the API and `apply` never touches them (Proposed).

### `escalation_policies`

The behaviour of every key is in the [escalation decision table](escalation-decision-table.md).

| Key | Required | Rule |
| --- | --- | --- |
| `key`, `name`, `team` | Yes | |
| `repeat` | Yes | Integer 0 to 5 (requirement B4) |
| `ack_timeout_minutes` | No | Integer 5 to 1440, default 30. Proposed |
| `steps` | Yes | Ordered list, at least 1 step |
| `steps[].wait_minutes` | Yes | Integer 1 to 60 (requirement B4) |
| `steps[].target` | Yes | Exactly one of: `schedule` (schedule key), `user` (user key), `team` (team key), `channel` (`type: telegram` and a quoted `chat_id`). One target per step follows requirement B4 and the schema v0 draft |

### `services`

| Key | Required | Rule |
| --- | --- | --- |
| `key`, `name`, `team` | Yes | The owning team (requirement B1) |
| `escalation_policy` | No | The default policy of the service (requirement B1). Needed when an integration of the service names no policy |
| `tier` | No | Short text label such as `tier-1`, 1 to 20 characters. Requirement B1 names the field but not its values. Proposed |
| `runbook_url` | No | An `https` URL |

### `integrations`

| Key | Required | Rule |
| --- | --- | --- |
| `key`, `name`, `service` | Yes | The service that alerts of this integration belong to |
| `preset` | Yes | `generic`, `alertmanager` or `grafana` (EXC-157) |
| `escalation_policy` | No | Each integration points to one policy (EXC-193). When the key is absent, the default policy of the service is used. The default is Proposed |
| `mapping` | No | One CEL expression that is used in place of the mapping of the preset, see below |

`mapping` is one CEL expression, written as a YAML block, that returns the fields of the normalized alert: `title`, `severity`, `status`, `labels` and `fingerprint` (ADR-0032). The expression is compiled and type-checked when the file is validated (ADR-0016), and an error is reported with its line in the file. The names of the variables available to an expression are set by EXC-155 and the preset guide (EXC-281); the fragment below assumes a variable `payload` and is an illustration only.

```yaml
integrations:
  - key: integration-2
    name: Custom webhook
    service: service-1
    preset: generic
    escalation_policy: policy-1
    mapping: |
      {
        "title": payload.summary,
        "severity": payload.level == "page" ? "critical" : "warning",
        "status": payload.state,
        "labels": payload.tags,
        "fingerprint": payload.check_id
      }
```

## Secrets never appear in the file

| Secret | Where it lives | Source |
| --- | --- | --- |
| Integration token | Generated by the server when the integration is created. The server stores only a hash. `apply` prints the token and the webhook URL once, in the output of the run that creates the integration | ADR-0030; ADR-0020 (Proposed): tokens stored as hashes; D16. Printing once is Proposed |
| API token used by `apply` | Read from the environment variable `EXCUBITOR_API_TOKEN`. It is never a flag value and is never printed | Proposed; D16 asks for tokens masked in logs |
| Passwords of users | Never in the file. Set by each person | ADR-0030 |
| Telegram bot token, SMTP password | Installation settings in the environment of the server process, in the `.env` file that `init` generates (EXC-254). Stored secrets are encrypted with a master key kept outside the database (EXC-227) | D16; ADR-0020 (Proposed): envelope encryption |
| One-time codes for linking and for the first sign-in | Issued by the API to the person, never written to a file | EXC-214, EXC-225 |

Rules that follow:

- No key of version 1 takes a secret value. A file that contains a key such as `token`, `password` or `secret` is rejected as an unknown key.
- Re-applying a file never shows a token again and never rotates one. Rotation is an API operation (D16).
- Proposed for a later version: when a block needs a readable secret, the file holds a reference by name to a secret stored on the server through the API, never the value.

## The `apply` command

The command name follows the working name of the project. Flag names are Proposed.

```text
excubitor apply --file config.yaml
excubitor apply --file config.yaml --preview
```

| Step | What happens | Status |
| --- | --- | --- |
| 1. Parse | The file is parsed and checked against the rules of this page without calling the server | Decided: EXC-241 ("an invalid file is rejected with the failing line") |
| 2. Compare | The command sends the whole file to the server, which validates references and CEL and computes the changes against the stored configuration | "Through the API" is Decided: EXC-241. One request for the whole file is Proposed |
| 3. Preview | With `--preview` the command prints the changes and stops. Nothing is written | Decided: EXC-241 |
| 4. Apply | Without `--preview` the server applies all changes in one database transaction. If any change fails, none is applied | "Nothing is applied partially" is Decided: EXC-241. One transaction is Proposed |
| 5. Report | The command prints each change, the warnings and a summary line | Proposed |

Properties:

| Property | Rule | Status |
| --- | --- | --- |
| Idempotent | Running the same file again changes nothing: the summary reports 0 changes and the server writes nothing | Decided: EXC-241 |
| Atomic | An invalid file, a failed reference or a server error leaves the stored configuration exactly as it was | Decided: EXC-241 |
| Objects not in the file | Kept and listed in the output. `apply` never deletes an object in version 1; deletion is done through the API | Proposed |
| Lists inside an object | Replaced as a whole: a member removed from `members` is removed from the team | Proposed |
| Things `apply` never touches | Overrides, chat links, passwords, tokens, alert groups and any history | Proposed |
| Concurrent runs | The changes are computed again inside the transaction, so a preview that is out of date cannot be applied by mistake | Proposed |
| Authorization | The API token must belong to an admin. An integration token cannot call the configuration API | Decided: ADR-0030 |

Proposed exit codes:

| Code | Meaning |
| --- | --- |
| 0 | The file is valid; changes were applied, or previewed, or there were none. Warnings do not change the code |
| 1 | The file is invalid. Nothing was applied |
| 2 | The server could not be reached or refused the request. Nothing was applied |

### Preview output

```text
Preview of config.yaml
+ user         user-5         create
~ schedule     schedule-1     change rotation.participants: 4 entries -> 5 entries
= team         team-1         no change
! integration  integration-9  not in the file, kept
config.yaml:86:11: warning: schedules[0].rotation.participants[4]: user-5 is on call in schedule-1 and has no verified paging channel (code: no_paging_channel)
Summary: 1 to create, 1 to change, 12 unchanged, 1 not in the file, 1 warning. Nothing was applied.
```

## Validation rules

Rules V01 to V08 are checked on the file alone. Rules V09 to V20 need the content of the whole file or the server.

| ID | Rule | Code |
| --- | --- | --- |
| V01 | The file is valid YAML, one document, UTF-8, at most 1 MiB | `invalid_yaml` |
| V02 | `version` is present and is `1` | `unsupported_version` |
| V03 | No unknown key, no duplicate key, no anchor, alias or tag | `unknown_key`, `duplicate_key`, `unsupported_yaml` |
| V04 | Every required key is present and has the right type | `missing_key`, `invalid_type` |
| V05 | Every `key` has the right form and is unique in its block | `invalid_key`, `duplicate_object` |
| V06 | `time_zone` is an IANA zone name known to the embedded time zone database | `invalid_time_zone` |
| V07 | `handover_time` is a quoted `"HH:MM"`; `start_date` is a quoted `"YYYY-MM-DD"` and a real date | `invalid_time`, `invalid_date` |
| V08 | `repeat` is 0 to 5; `wait_minutes` is 1 to 60; `ack_timeout_minutes` is 5 to 1440 | `out_of_range` |
| V09 | Every reference (`team`, `service`, `schedule`, `user`, `escalation_policy`) points to an object in the file or already on the server | `unknown_reference` |
| V10 | `handover_weekday` is present for `weekly` and absent for `daily`; `start_date` falls on that weekday | `invalid_rotation` |
| V11 | `participants`, `members` and `steps` are not empty | `empty_list` |
| V12 | Each `target` has exactly one of `schedule`, `user`, `team`, `channel` | `invalid_target` |
| V13 | A schedule, a policy and the service that uses them belong to teams that exist; a participant of a schedule is a member of the team of the schedule | `not_a_member` |
| V14 | `email` values of users are unique and have the form of an email address | `invalid_email`, `duplicate_email` |
| V15 | `preset` is one of the presets built into the binary | `unknown_preset` |
| V16 | The `mapping` expression compiles, type-checks and stays inside the limits of the sandbox | `invalid_expression` |
| V17 | Every integration resolves to an escalation policy, its own or the default of its service, so that every alert has a route (EXC-193) | `no_route` |
| V18 | At least one user has the role `admin` after the file is applied | `no_admin` |
| V19 | `shared_channel.chat_id` and channel targets are quoted strings of digits with an optional leading minus | `invalid_chat_id` |
| V20 | `runbook_url` is an `https` URL | `invalid_url` |

Rule V13 for participants and the codes are Proposed. A person who is on call with no verified paging channel is a warning, not an error; see below.

## Error message format

Every message is one line. All errors of the file are reported in one run, up to 50, sorted by line (Proposed).

```text
<file>:<line>:<column>: <level>: <path>: <message> (code: <code>)
```

| Part | Content |
| --- | --- |
| `<file>` | The path given to `--file` |
| `<line>`, `<column>` | Position of the failing key or value in the file, counted from 1 |
| `<level>` | `error` or `warning` |
| `<path>` | The path of the value in the document, such as `schedules[0].rotation.handover_time` |
| `<message>` | What is wrong and what is accepted. It never repeats a value of the file longer than 80 characters |
| `<code>` | A stable code from the validation table, for scripts |

Examples, for a copy of the complete example below with five mistakes added:

```text
config.yaml:8:5: error: users[0].password: unknown key (code: unknown_key)
config.yaml:79:22: error: schedules[0].rotation.handover_time: must be a quoted local time "HH:MM", found a number (code: invalid_time)
config.yaml:95:23: error: escalation_policies[0].steps[0].wait_minutes: must be between 1 and 60, found 90 (code: out_of_range)
config.yaml:100:17: error: escalation_policies[0].steps[1].target.user: no user with key "user-9" (code: unknown_reference)
config.yaml:120:18: error: integrations[0].mapping: undeclared reference to "paylod" (code: invalid_expression)
Summary: 5 errors. Nothing was applied.
```

An error found by the server is reported in the same format. The server answers with the error model of the API contract (ADR-0014, Proposed: RFC 9457), and the command maps the path of each error back to a line of the file (Proposed).

## Warning: on call with no verified paging channel

EXC-241 requires a warning when the configuration puts on call a person with no verified paging channel. EXC-178 says that email does not count.

| Aspect | Rule | Status |
| --- | --- | --- |
| Who is checked | Every user in `participants` of a schedule, every user named as a `user` target, and every member of a team named as a `team` target | Proposed reading of "puts on call" |
| What counts | A verified contact method on a paging channel. In M1a that is a linked Telegram account. A `telegram` entry in the file is not a link | EXC-178; the rest is Proposed |
| When | In the preview and in the apply output | Decided: EXC-241 |
| Effect | The file is still applied and the exit code stays 0 | Proposed |
| Why it matters | A step that targets such a person is skipped at once (row E03 of the escalation decision table) | EXC-191 |

A new installation shows this warning for every person on the first run, because nobody has linked Telegram yet. The warning disappears as people link their accounts.

## Complete example

One team of 5 people, 1 weekly schedule, 1 escalation policy with 3 steps, 1 service and 1 Alertmanager integration. The names, addresses and the chat identifier are placeholders. EXC-242 places this file in the `examples/` directory and CI applies it; neither exists yet.

```yaml
# Example configuration: one team of 5 people, 1 schedule, 1 escalation
# policy and 1 Alertmanager integration. All values are placeholders.
version: 1

users:
  - key: user-1
    name: User One
    email: user-1@example.com
    role: admin
    time_zone: Asia/Ho_Chi_Minh
    contact_methods:
      - type: email
        address: user-1@example.com
      - type: telegram
  - key: user-2
    name: User Two
    email: user-2@example.com
    role: user
    time_zone: Asia/Ho_Chi_Minh
    contact_methods:
      - type: email
        address: user-2@example.com
      - type: telegram
  - key: user-3
    name: User Three
    email: user-3@example.com
    role: user
    time_zone: Asia/Ho_Chi_Minh
    contact_methods:
      - type: email
        address: user-3@example.com
      - type: telegram
  - key: user-4
    name: User Four
    email: user-4@example.com
    role: user
    time_zone: Europe/Berlin
    contact_methods:
      - type: email
        address: user-4@example.com
      - type: telegram
  - key: user-5
    name: User Five
    email: user-5@example.com
    role: user
    time_zone: Europe/Berlin
    contact_methods:
      - type: email
        address: user-5@example.com
      - type: telegram

teams:
  - key: team-1
    name: Example Team
    time_zone: Asia/Ho_Chi_Minh
    shared_channel:
      type: telegram
      chat_id: "-1000000000001"
    members:
      - user: user-1
        role: manager
      - user: user-2
        role: member
      - user: user-3
        role: member
      - user: user-4
        role: member
      - user: user-5
        role: member

schedules:
  - key: schedule-1
    name: Primary on-call
    team: team-1
    time_zone: Asia/Ho_Chi_Minh
    rotation:
      type: weekly
      handover_weekday: monday
      handover_time: "09:00"
      start_date: "2028-09-04"
      participants:
        - user-1
        - user-2
        - user-3
        - user-4
        - user-5

escalation_policies:
  - key: policy-1
    name: Default policy
    team: team-1
    repeat: 2
    ack_timeout_minutes: 30
    steps:
      - wait_minutes: 5
        target:
          schedule: schedule-1
      - wait_minutes: 10
        target:
          user: user-1
      - wait_minutes: 15
        target:
          team: team-1

services:
  - key: service-1
    name: Example Service
    team: team-1
    tier: tier-1
    escalation_policy: policy-1
    runbook_url: https://example.com/runbooks/service-1

integrations:
  - key: integration-1
    name: Alertmanager
    service: service-1
    preset: alertmanager
```

What this file sets up:

- The 5 people take the on-call shift in turn, one week each. The handover is every Monday at 09:00 in Asia/Ho_Chi_Minh, starting on Monday 2028-09-04.
- An alert from Alertmanager pages the person on call. After 5 minutes with no acknowledgement it pages `user-1`, and after 10 more minutes the whole team. After 15 more minutes the policy starts again, at most 2 more times, and then the shared channel is told that nobody acknowledged.
- The first run prints the token and the webhook URL of `integration-1` once, and a warning for each of the 5 people until they link Telegram.

## Open points

| Point | Proposed answer | Decided by |
| --- | --- | --- |
| Whether `apply` can delete objects that are not in the file | Not in version 1 | EXC-240 approval |
| Names of the 2 roles and of the team roles, and what a team manager may do in M1a | `admin` and `user`; `manager` and `member` in a team, as in the schema v0 draft | EXC-228, EXC-176 |
| One transactional API request for the whole file | Yes. Without it "nothing is applied partially" cannot be kept across several API calls | ADR-0014 (Proposed), EXC-241 |
| How the token of a new integration reaches the operator | Printed once by the run that creates it | ADR-0020 (Proposed), EXC-226 |
| Whether an email address given by an admin in the file needs verification before use | No verification in M1a | EXC-176, threat model review |
| How a Telegram group is identified as a shared channel | `chat_id` written in the file; the bot must already be a member | EXC-210, EXC-212 |
| Variable names available to `mapping` expressions | Set by EXC-155 and the preset guide | EXC-155, EXC-281 |
| Whether a design partner team can write its own file from this page | Not tested | EXC-240 |
| Key names that differ from the schema v0 draft | The file keeps `rotation.type`, `handover_time`, `handover_weekday`, `start_date`, `repeat`, `wait_minutes` and `preset`. The draft has `frequency`, `handoff_time`, `by_day`, `starts_on`, `repeat_count`, `wait_seconds` and `source_type`. The file is written for people and follows the wording of EXC-175 and ADR-0013 | Schema v0 (EXC-103), EXC-240 approval |
| Keys with no column in the schema v0 draft | The `key` of every object, the `time_zone` of a team and `ack_timeout_minutes` have no column. `shared_channel` is required here and optional in the draft. The `escalation_policy` of an integration is optional here and required in the draft | Schema v0 (EXC-103) |
| Whether `tier`, `runbook_url` and the default `escalation_policy` of a service are in M1a | Yes in this file and in the schema v0 draft. The [acceptance criteria](acceptance-criteria.md) propose them for M1b (AC-B1-08) | Project owner, with EXC-042 |
