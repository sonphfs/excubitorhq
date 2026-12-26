# YAML configuration file and the `apply` command

This page specifies the declarative configuration file of the first alpha and the `apply` command that sends it to the server: the configuration blocks, the validation rules, the format of error messages, the preview mode and a complete example. It is the document of backlog task EXC-240 (specification) and the basis of EXC-241 (the command, requirement N24) and EXC-242 (the example with a golden test), all in milestone M1a.

> **Status: Proposed, 2026-12-26.** The page was first written before the REST API existed and has been compared with [api/openapi.yaml](../../api/openapi.yaml) and its handlers since; [what changed](#what-changed-since-the-first-draft) is listed at the end. The command exists since EXC-241 and does what this page says. The behaviours required by EXC-241 are marked "Decided"; everything marked "Proposed" waits for the project owner. EXC-240 also asks that a design partner team can write its own configuration from the examples. No design partner team has been recruited (EXC-051), so this has not been tested.

Sources: tasks EXC-240, EXC-241, EXC-242, EXC-176, EXC-178, EXC-193 and EXC-226 in the [backlog](../backlog.md); the [API contract](../design/api-contract.md); [ADR-0016](../adr/0016-expression-language-and-sandbox.md) (CEL, checked on save); [ADR-0030](../adr/0030-authentication-in-first-releases.md) (accounts and tokens); [ADR-0032](../adr/0032-alert-source-integration-model.md) (presets); [ADR-0020](../adr/0020-secret-and-token-management.md) (Proposed: tokens stored as hashes); design correction D16 in the [implementation analysis](../implementation-analysis.md).

## Why a file

The alpha has no web UI. Configuration is the API plus `apply` from YAML (implementation analysis, section 3). The file is meant to be kept in version control and reviewed like code, so it must be safe to publish inside a team: it holds no secret.

## The file

| Rule | Detail | Status |
| --- | --- | --- |
| Format | One YAML document in UTF-8 | Decided: EXC-240 names YAML |
| Top-level keys | `version`, `users`, `chat_channels`, `teams`, `schedules`, `escalation_policies`, `services`, `integrations`. Only `version` is required | Proposed |
| `version` | The only accepted value is `1` | Proposed |
| Key names | A key has the name of the same field in the API, so there is one word for one thing | Proposed |
| Unknown keys | Rejected at every level, with the line of the key | Proposed |
| Duplicate keys | Rejected | Proposed |
| Anchors, aliases, tags, several documents | Rejected | Proposed |
| Size | At most 1 MiB | Proposed |
| Texts | Taken exactly as they are written, so `09:30`, `2026-01-05` and `-1000000000001` need no quotes here. Quotes are still a good habit: other tools that read or format YAML can turn such a value into a number or a date | Proposed |
| Order | The order of blocks and of objects in a block has no meaning. The order inside `participants` and `steps` has | Proposed |

### How an object is recognized

An object has no identifier in the file. It is recognized by what is unique on the server anyway, and other objects refer to it by the same value (Proposed):

| Block | Recognized by | Others refer to it by |
| --- | --- | --- |
| `users` | `email`, in any case | `email` |
| `chat_channels` | `chat_id` | `title`, which must then belong to one chat only |
| `teams`, `escalation_policies`, `services`, `integrations` | `name` | `name` |
| `schedules` | `team` and `name` together | `name`. If several teams have a schedule with this name, the one of the policy's own team is meant; if that team has none, the reference is ambiguous and is rejected |

- An object that already exists on the server, for example because it was created through the API, is taken over by a file that names it.
- A reference may point to an object that is in the file or only on the server.
- A new name is a new object. To rename one, change its name through the API first and then in the file. Otherwise `apply` creates a second object and lists the first as not in the file.

### Keys that are left out

A file says how an object should be, not what to change. An optional key that is left out therefore stands for its default, and removing `tier` from the file removes the tier from the service (Proposed). A whole object, or a whole block, that is left out is not touched.

## Configuration blocks

### `users`

| Key | Required | Rule |
| --- | --- | --- |
| `email` | Yes | Sign-in name of the local account. Stored in lower case; unique in the file |
| `name` | Yes | Display name, 1 to 80 characters |
| `role` | Yes | `admin` or `user` (EXC-228) |
| `time_zone` | Yes | IANA zone name, or `UTC` |

A user created by `apply` has no password and cannot sign in. Whoever has access to the server gives them one with `excubitor admin reset-password` ([Run the server](../running.md#the-first-admin)). The person needs it once, to [link a Telegram account](../running.md#link-a-telegram-account).

Contact methods are not in the file (Proposed). A chat account can be linked by its owner only (EXC-214, EXC-317). An email address is added through the API. It is used only if an admin adds it: that counts as verified (EXC-217).

### `chat_channels`

A chat that receives the notices of a team or the page of an escalation step.

| Key | Required | Rule |
| --- | --- | --- |
| `provider` | Yes | `telegram` or `slack` |
| `chat_id` | Yes | What Telegram calls the chat: at most 19 digits, with a leading minus for a group. For Slack the ID of the channel, such as `C0123ABCD`. The bot must already be a member |
| `title` | Yes | 1 to 100 characters |

### `teams`

| Key | Required | Rule |
| --- | --- | --- |
| `name` | Yes | 1 to 100 characters |
| `shared_chat_channel` | No | Title of a chat channel. It is told when a step pages nobody and when a policy ends without an acknowledgement (EXC-191, EXC-192). Without it, the chat in the settings of the server is told |
| `working_hours` | No | The `time_zone` and the `time_windows` in which the team works, with the same rules as for a schedule. An alert of the severity `info` waits for them ([routing](routing.md)). Left out: nothing waits |
| `members` | Yes | List of entries with `user` (an email address) and `role` (`manager` or `member`). It may be empty. It is required so that nobody empties a team by leaving it out |

### `schedules`

The meaning of every key is in the [schedule and DST specification](schedule-dst.md).

| Key | Required | Rule |
| --- | --- | --- |
| `name`, `team` | Yes | The name has 1 to 100 characters |
| `time_zone` | Yes | IANA zone name, or `UTC` |
| `rotation.type` | Yes | `daily` or `weekly` |
| `rotation.handover_time` | Yes | Local time `HH:MM` |
| `rotation.handover_weekday` | For `weekly` | `monday` to `sunday`; forbidden for `daily` |
| `rotation.start_date` | Yes | Local date `YYYY-MM-DD`; for `weekly` it falls on `handover_weekday`. Nobody is on call before it. A date in the past puts somebody on call at once |
| `rotation.participants` | Yes | Ordered list of 1 to 100 email addresses. A person may appear more than once, and does not have to be a member of the team |
| `rotation.interval` | No | Integer 1 to 100: a handover every so many days or weeks. The default is 1 |
| `rotation.time_windows` | No | 1 to 50 times in which the rotation is in force. Left out: all the time |
| `rotation.time_windows[].start_time`, `end_time` | Yes | Local times `HH:MM`. An end that is not later than the start is on the next day |
| `rotation.time_windows[].weekdays` | No | List of days, `monday` to `sunday`, on which the window begins. Left out: every day |
| `upper_layers` | No | Up to 9 rotations with the same keys as `rotation`. Each comes before those above it in the file and before `rotation` |

Overrides are not in the file. They are created through the API and `apply` never touches them (Proposed).

### `escalation_policies`

The behaviour of every key is in the [escalation decision table](escalation-decision-table.md).

| Key | Required | Rule |
| --- | --- | --- |
| `name`, `team` | Yes | The name has 1 to 100 characters |
| `repeat_count` | No | Integer 0 to 5 (requirement B4). The default is 0 |
| `ack_timeout_minutes` | No | Integer 5 to 1440. The default is 30 |
| `steps` | Yes | Ordered list of 1 to 20 steps |
| `steps[].wait_minutes` | Yes | Integer 1 to 60 (requirement B4) |
| `steps[].target` | Yes | Exactly one of: `schedule` (name), `user` (email address), `team` (name), `chat_channel` (title) |

### `services`

| Key | Required | Rule |
| --- | --- | --- |
| `name`, `team` | Yes | The owning team (requirement B1). The name has 1 to 100 characters |
| `tier` | No | Short text label such as `tier-1`, at most 20 characters |
| `runbook_url` | No | An `https` URL without a user name or password, at most 2,000 characters |

### `integrations`

| Key | Required | Rule |
| --- | --- | --- |
| `name`, `service` | Yes | The service that alerts of this integration belong to. The name has 1 to 100 characters |
| `escalation_policy` | Yes | The default route. Every integration names one, so that every alert has a route (EXC-193). A service has no default policy |
| `routes` | No | Ordered list of up to 50 routes. The first one whose condition is met takes the place of `escalation_policy` ([routing](routing.md)) |
| `routes[].condition` | Yes | A CEL expression that is true or false, at most 2,000 characters |
| `routes[].escalation_policy` | Yes | Name of a policy |
| `source_type` | Yes | The preset that reads the payloads: `generic`, `alertmanager` or `grafana` (EXC-157). It cannot be changed later, because the API does not allow it |
| `mapping_expression` | No | One CEL expression that is used in place of the preset, at most 10,000 characters |

The mapping makes an `Alert` out of `payload` (ADR-0032). It is best written as a YAML block with `|`. It is compiled and type-checked when the file is validated (ADR-0016), and an error is reported with its line in the file.

```yaml
integrations:
  - name: Custom webhook
    service: Example Service
    escalation_policy: Default policy
    source_type: generic
    mapping_expression: |
      Alert{
        title: payload.summary,
        severity: payload.level == "page" ? "critical" : "warning",
        status: payload.state,
        fingerprint: payload.check_id
      }
```

The integration `Default`, which the server creates for the token in its settings, can be named in the file to give it a service and a policy.

## Secrets never appear in the file

| Secret | Where it lives | Source |
| --- | --- | --- |
| Integration token | Generated by the server when `apply` creates the integration. The server stores only a hash. `apply` prints the token once, in the output of the run that creates the integration | ADR-0030; ADR-0020 (Proposed): tokens stored as hashes; D16. Printing once is Proposed |
| API token used by `apply` | Read from the environment variable `EXCUBITOR_API_TOKEN`. It is never a flag value and is never printed | Proposed; D16 asks for tokens masked in logs |
| Passwords of users | Never in the file | ADR-0030 |
| Telegram bot token, SMTP password | Settings of the server | D16 |
| One-time codes for linking | Issued by the API to the person, never written to a file | EXC-214 |

Rules that follow:

- No key of version 1 takes a secret value. A file that contains a key such as `token`, `password` or `secret` is rejected because of an unknown key.
- Applying a file again never shows a token again and never replaces one. That is an operation of the API (D16).
- The first run of a file prints tokens, so do it at a terminal and not in a CI job that keeps its log. If a token is lost or was seen by the wrong people, create a new one through the API and let the others end.

## The `apply` command

Flag names are Proposed.

```text
excubitor apply -file config.yaml
excubitor apply -file config.yaml -preview
```

The command calls the REST API at `EXCUBITOR_API_URL`, by default `http://127.0.0.1:8082`, with the token in `EXCUBITOR_API_TOKEN`. With `-file -` it reads the file from the standard input, for a container that has no access to the file.

| Step | What happens | Status |
| --- | --- | --- |
| 1. Parse | The command checks that the file is YAML and has the right shape: known keys, required keys, types. If not, it stops without calling the server | Decided: EXC-241 ("an invalid file is rejected with the failing line") |
| 2. Send | The command sends the whole file in one request, `POST /v1/configuration_changes` | "Through the API" is Decided: EXC-241. One request for the whole file is Proposed |
| 3. Validate | The server checks every value, reference and CEL expression with the same code as its other operations, and answers with all errors at once. The command gives each its line in the file | Proposed |
| 4. Apply | The server makes all changes in one database transaction. If any fails, none is applied | "Nothing is applied partially" is Decided: EXC-241. One transaction is Proposed |
| 5. Preview | With `-preview` the server does step 4 in full, with every check of the database, and then rolls it back. Nothing is written | A preview is Decided: EXC-241. The rest is Proposed |
| 6. Report | The command prints each change, the warnings and a summary line | Proposed |

Properties:

| Property | Rule | Status |
| --- | --- | --- |
| Idempotent | Running the same file again changes nothing: the summary reports 0 changes and the server writes nothing, not even an update time | Decided: EXC-241 |
| Atomic | An invalid file, a failed reference or a server error leaves the stored configuration exactly as it was | Decided: EXC-241 |
| Answer lost | If the connection breaks after the request was sent, the command cannot know whether the server committed. Either everything was applied or nothing. The command says so; `-preview` shows which. A token that was created in that request is lost and has to be replaced through the API | Proposed |
| Objects not in the file | Kept and listed in the output. `apply` never deletes an object in version 1; deletion is done through the API | Proposed |
| Lists inside an object | Replaced as a whole: a member removed from `members` is removed from the team | Proposed |
| Things `apply` never touches | Overrides, contact methods, chat links, passwords, existing tokens, alert groups and any history | Proposed |
| Concurrent runs | Two runs wait for each other. A change made through another operation at the same moment either comes first and is seen, or makes the run fail as a whole | Proposed |
| Authorization | The API token must belong to an admin. An integration token cannot call the configuration API | Decided: ADR-0030 |

Exit codes, the same as those of the other commands:

| Code | Meaning |
| --- | --- |
| 0 | The changes were applied, or previewed, or there were none. Warnings do not change the code |
| 1 | The file is invalid, or the server could not be reached or refused the request. Nothing was applied, except in the case "Answer lost" above |
| 2 | The command was called in a wrong way: an unknown flag, or a missing setting |

### Preview output

```text
+ user user-5@example.com
~ team Example Team
    members: "user-1@example.com (manager), user-2@example.com (member)" -> "user-1@example.com (manager), user-2@example.com (member), user-5@example.com (member)"
~ schedule Primary on-call (Example Team)
    rotation.participants: "user-1@example.com, user-2@example.com" -> "user-1@example.com, user-2@example.com, user-5@example.com"
! integration Old Grafana: not in the file, kept
config.yaml:42:11: warning: schedules[0].rotation.participants[2]: User Five (user-5@example.com) is on call, but has no verified paging channel. Email does not count.
Preview: 1 to create, 2 to change, 6 unchanged, 1 not in the file, 1 warning. Nothing was applied.
```

## Validation rules

The command checks rules V01 to V04. The server checks the others; except for V05, V09, V12, V17 and V18, they are the rules that it applies to its other operations too.

| ID | Rule |
| --- | --- |
| V01 | The file is valid YAML, one document, UTF-8, at most 1 MiB |
| V02 | `version` is present and is `1` |
| V03 | No unknown key, no duplicate key, no anchor, alias or tag |
| V04 | Every required key is present and has the right type |
| V05 | No object is in the file twice |
| V06 | `time_zone` is `UTC` or an IANA zone name known to the embedded time zone database |
| V07 | `handover_time` is `HH:MM`; `start_date` is `YYYY-MM-DD` and a real date |
| V08 | Numbers and the lengths of texts and lists are inside the limits given above |
| V09 | Every reference points to exactly one object, in the file or on the server |
| V10 | In every layer, `handover_weekday` is present for `weekly` and absent for `daily`; `start_date` falls on that weekday |
| V11 | `participants` and `steps` are not empty |
| V12 | Each `target` has exactly one of `schedule`, `user`, `team`, `chat_channel` |
| V13 | Every email address has the form of one |
| V14 | `role`, `provider` and `rotation.type` have one of the listed values |
| V15 | `source_type` is one of the presets built into the server |
| V16 | The `mapping_expression` and every `condition` compile, type-check and stay inside the limits of the sandbox |
| V17 | `source_type` is the one that an existing integration has |
| V18 | At least one user has the role `admin` after the file is applied |
| V19 | `chat_id` has at most 19 digits, with an optional leading minus; for Slack it is `C` or `G` and up to 19 capital letters and digits |
| V20 | `runbook_url` is an `https` URL without a user name or password |

A person who is on call with no verified paging channel is a warning, not an error; see below.

## Error message format

Every message is one line. The errors of rules V01 to V04 are reported together, and those of the other rules together, sorted by line (Proposed).

```text
<file>:<line>:<column>: <level>: <path>: <message>
```

| Part | Content |
| --- | --- |
| `<file>` | The path given to `-file`, or `<stdin>` |
| `<line>`, `<column>` | Position of the failing key or value in the file, counted from 1. For a missing key, the position of the object that lacks it. For a mistake in a mapping that is written as a block with `\|`, the position inside the expression. For a file that is not valid YAML, the column is always 1 |
| `<level>` | `error` or `warning` |
| `<path>` | The path of the value in the document, such as `schedules[0].rotation.handover_time` |
| `<message>` | What is wrong and what is accepted |

Examples:

```text
config.yaml:8:5: error: users[0].password: unknown key
Nothing was applied: 1 error.
```

```text
config.yaml:55:22: error: schedules[0].rotation.handover_time: must be a time like 09:30
config.yaml:70:23: error: escalation_policies[0].steps[0].wait_minutes: must be from 1 to 60
config.yaml:75:17: error: escalation_policies[0].steps[1].target.user: no user has the email address "user-9@example.com"
Nothing was applied: 3 errors.
```

The server answers with the error model of the API contract: status 422 and a list of JSON Pointers with a text each. The command turns every pointer into a line of the file.

## Warning: on call with no verified paging channel

EXC-241 requires a warning when the configuration puts on call a person with no verified paging channel. EXC-178 says that email does not count.

| Aspect | Rule | Status |
| --- | --- | --- |
| Who is checked | Every user in `participants` of a schedule of the file, every user named as a `user` target in the file, and every member of a team named as a `team` target. Each person is named once, at the first place in the file | Proposed reading of "puts on call" |
| What counts | A verified contact method on a paging channel. In M1a that is a linked Telegram account | EXC-178 |
| When | In the preview and in the apply output | Decided: EXC-241 |
| Effect | The file is still applied and the exit code stays 0 | Proposed |
| Why it matters | A step that targets such a person is skipped at once (row E03 of the escalation decision table) | EXC-191 |

A new installation shows this warning for every person on the first run, because nobody has linked Telegram yet. The warning disappears as people link their accounts.

## Complete example

One team of 5 people, 1 weekly schedule, 1 escalation policy with 3 steps, 1 service and 1 Alertmanager integration. The names, addresses and the chat identifier are placeholders. The file is [examples/small-team.yaml](../../examples/small-team.yaml). A second one, [examples/follow-the-sun.yaml](../../examples/follow-the-sun.yaml), has a schedule with several layers. CI applies it to a new installation, and checks that an alert from Alertmanager then pages the person on call (EXC-242).

```yaml
# SPDX-License-Identifier: Apache-2.0
# Example configuration: one team of 5 people, 1 schedule, 1 escalation
# policy and 1 Alertmanager integration. All values are placeholders.
version: 1

users:
  - email: user-1@example.com
    name: User One
    role: admin
    time_zone: Asia/Ho_Chi_Minh
  - email: user-2@example.com
    name: User Two
    role: user
    time_zone: Asia/Ho_Chi_Minh
  - email: user-3@example.com
    name: User Three
    role: user
    time_zone: Asia/Ho_Chi_Minh
  - email: user-4@example.com
    name: User Four
    role: user
    time_zone: Europe/Berlin
  - email: user-5@example.com
    name: User Five
    role: user
    time_zone: Europe/Berlin

chat_channels:
  - provider: telegram
    chat_id: "-1000000000001"
    title: Example Team alerts

teams:
  - name: Example Team
    shared_chat_channel: Example Team alerts
    members:
      - user: user-1@example.com
        role: manager
      - user: user-2@example.com
        role: member
      - user: user-3@example.com
        role: member
      - user: user-4@example.com
        role: member
      - user: user-5@example.com
        role: member

schedules:
  - name: Primary on-call
    team: Example Team
    time_zone: Asia/Ho_Chi_Minh
    rotation:
      type: weekly
      handover_weekday: monday
      handover_time: "09:00"
      start_date: "2026-01-05"
      participants:
        - user-1@example.com
        - user-2@example.com
        - user-3@example.com
        - user-4@example.com
        - user-5@example.com

escalation_policies:
  - name: Default policy
    team: Example Team
    repeat_count: 2
    ack_timeout_minutes: 30
    steps:
      - wait_minutes: 5
        target:
          schedule: Primary on-call
      - wait_minutes: 10
        target:
          user: user-1@example.com
      - wait_minutes: 15
        target:
          team: Example Team

services:
  - name: Example Service
    team: Example Team
    tier: tier-1
    runbook_url: https://example.com/runbooks/example-service

integrations:
  - name: Alertmanager
    service: Example Service
    escalation_policy: Default policy
    source_type: alertmanager
```

What this file sets up:

- The 5 people take the on-call shift in turn, one week each. The handover is every Monday at 09:00 in Asia/Ho_Chi_Minh, starting on Monday 2026-01-05.
- An alert from Alertmanager pages the person on call. After 5 minutes with no acknowledgement it pages `user-1@example.com`, and after 10 more minutes the whole team. After 15 more minutes the policy starts again, at most 2 more times, and then the shared channel is told that nobody acknowledged.
- The first run prints the token of the integration `Alertmanager` once, and a warning for each of the 5 people until they link Telegram.

## Open points

| Point | Proposed answer | Decided by |
| --- | --- | --- |
| Whether `apply` can delete objects that are not in the file | Not in version 1 | EXC-240 approval |
| How an object is recognized | By its email address, name or chat identifier. The alternative is a `key` that the server stores for every object: a file could then rename an object, at the price of a column in 7 tables and of keys for objects that were created through the API | EXC-240 approval |
| What a key that is left out means | Its default. The alternative, "leave it as it is", hides a difference between the file and the server | EXC-240 approval |
| One transactional API request for the whole file | Yes. Without it "nothing is applied partially" cannot be kept across several API calls | ADR-0014 (Proposed), EXC-241 |
| How the token of a new integration reaches the operator | Printed once by the run that creates it | ADR-0020 (Proposed), EXC-226 |
| How a new user gets a first password | From somebody with access to the server, with `excubitor admin reset-password` | EXC-240 approval |
| Whether email addresses for pages belong in the file | Not in version 1: an admin adds them through the API | EXC-217, EXC-240 approval |
| Whether a participant of a schedule must be a member of its team | No, as in the API | EXC-240 approval |
| Whether a design partner team can write its own file from this page | Not tested | EXC-240 |

## What changed since the first draft

| First draft | Now | Reason |
| --- | --- | --- |
| Every object has a `key` | Email address, name or chat identifier | The server stores no key, so a reference to an object that is only on the server could not work |
| `preset`, `repeat`, `mapping` | `source_type`, `repeat_count`, `mapping_expression` | The names of the API |
| The mapping returns a map | It returns an `Alert` | EXC-155 |
| `shared_channel` and channel targets hold a `chat_id` | A block `chat_channels`, and references to it | Chat channels are objects of the API, with a title |
| `shared_channel` is required | Optional | The chat in the settings of the server takes its place |
| Teams have a `time_zone` | Removed | The API has none. Shared chats show UTC |
| Users have `contact_methods` | Removed | See [`users`](#users) |
| A service can have a default `escalation_policy`, and an integration can leave it out | Every integration names its policy | EXC-193 as built |
| A participant must be a member of the team | Not required | The API does not require it |
| Error codes such as `invalid_time` | Removed | The API has no code for a single field. The path and the line are enough |
| Exit code 2 for a server that cannot be reached | Exit code 1 | The other commands use 2 for wrong usage |
