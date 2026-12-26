# ChatOps actions and Slack messages

This page lists what a person can do from chat in each release, on Slack and on Telegram, and specifies the messages Excubitor sends to Slack. It is the document of backlog task EXC-315. The table of actions is what requirement N3 is checked against before a release.

> **Status: Proposed, 2026-12-26.** The Telegram part of M1a is built. Slack is built in EXC-316 to EXC-321 and tested against an imitation of Slack: no message has been sent to a real workspace. Statements about Slack come from its documentation, read on 2026-12-26. EXC-397 checks them against a real workspace.

Sources: requirements B6, N3, N9 and N17 in the [system analysis](../../system-analysis.md) and in [N8 to N25](requirements-n8-n25.md); [ADR-0018](../adr/0018-chat-model-telegram-and-slack.md) (chat model); [ADR-0017](../adr/0017-message-rendering-and-escaping.md) (escaping); [messages](messages.md), whose texts and rules hold here too.

## Actions of each release

"Yes" means that the action works from that release on. A later release keeps every action of the ones before it.

| No. | Action | Telegram | Slack | Test |
| --- | --- | --- | --- | --- |
| 1 | Get a page in a private chat | M1a | M1b | Contract tests |
| 2 | Get a page and notices in the channel of a team | M1a | M1b | Contract tests |
| 3 | Acknowledge | M1a, button | M1b, button | Parity suite |
| 4 | Snooze for 30 minutes, 1 hour or 4 hours | M1a, buttons | M1b, buttons | Parity suite |
| 5 | Resolve | M1a, button | M1b, button | Parity suite |
| 6 | See in the old message who did what | M1a | M1b | Parity suite |
| 7 | Take over on-call duty for some hours (override) | M1b, `/override` | M1b, `/excubitor override` | Parity suite |
| 8 | Link the chat account to a user | M1a, deep link or code | M1b, `/excubitor link` | Parity suite |
| 9 | Unlink it | M1a, `/unlink` | M1b, `/excubitor unlink` | Parity suite |
| 10 | Swap a shift with somebody who agrees | M1c | M1c | EXC-500 |
| 11 | Declare an incident, change its severity and state, assign roles, link alerts | M2 | M2 | EXC-622; the rows follow with EXC-600 |

M1a has no Slack, so N3 is checked from M1b on.

## How N3 is checked

A release passes N3 when all of this is true. Copy the list into the release pull request:

- [ ] Every row whose release has come works on Slack and on Telegram, or the row says what is different and why.
- [ ] The parity suite is green on both adapters (EXC-321). It has one list of cases, and it fails if one adapter offers an action that the other does not.
- [ ] No action was added to one platform without a row here.
- [ ] From M1b on: the smoke test against the real services was green in the last 7 days (EXC-397).

## Differences that stay

These come from the platforms. They change how an action looks and not what it does.

| Topic | Telegram | Slack | What Excubitor does |
| --- | --- | --- | --- |
| Answer to a press | A toast or a dialog, up to 200 characters | None of its own; a message that only one person sees, which Slack does not guarantee to deliver | The same text on both. On Slack it is an ephemeral message |
| Time for the answer | The button shows a spinner until the answer | 3 seconds, or the person sees an error | The change is written first, then Slack gets its acknowledgement, then the answer is sent |
| Private data in a command | A command in a group is read by everybody | A slash command is seen only by the person who typed it | Telegram commands work in the private chat only. Slack commands work anywhere, and only the person sees the reply |
| First contact | The person has to press Start | The app can write first | Both need a linked account before a page goes there |
| Data in a button | 64 bytes | 2,000 characters | The same 16-byte token on both |
| Buttons in a row | Up to 8 | Up to 25 in a block | At most 4 |
| Length of a message | 4,096 characters | 4,000 recommended, cut after 40,000; other limits hold for blocks | 3,500 on Telegram, 3,000 on Slack |
| Messages to one chat | About 1 a second, 20 a minute in a group | 1 a second in each channel, with short bursts; also a limit for the workspace that is not published | A queue for each chat; `retry_after` and `Retry-After` stop it |
| Changing a message | The text or only the buttons | The whole message | Slack gets the whole message again |
| Taking input without a public URL | Long polling, one reader | Socket Mode, up to 10 connections | One reader with a lease on Telegram; every replica has a connection on Slack, and Slack gives each action to one of them |
| Silent mode of the phone | Not overridden | Not overridden | ntfy (M1b) and calls (M1c) are for that |

## Commands

Telegram takes them in the private chat with the bot. Slack takes them as the slash command `/excubitor`, in any channel. The words are the same.

| Telegram | Slack | Effect |
| --- | --- | --- |
| `/start <code>`, or the code alone | `/excubitor link <code>` | Links the account |
| `/unlink` | `/excubitor unlink` | Unlinks it |
| `/override <schedule> <time>` | `/excubitor override <schedule> <time>` | The sender is on call in the schedule from now on, for this time |
| Anything else | Anything else | A line that says what can be written |

Rules of an override from chat, all Proposed:

- The time is a number with `m` or `h`, such as `90m` or `2h`. It is from 15 minutes to 24 hours. A longer or later one goes through the API.
- The name of the schedule is compared without regard to case. If two teams have a schedule with this name, the answer asks for `<team>/<schedule>`.
- Whoever may create an override through the API may do it here: every user of the organization. The override is always for the sender, so nobody can put somebody else on call from chat.
- It is refused if another override is there at any time of the period. It ends by itself; the API can delete it earlier.
- An open page does not move. The override decides who is paged by the next step.

| Case | Answer |
| --- | --- |
| Done | `You are on call in <schedule> until <time>.` |
| Unknown schedule, or a time that cannot be read | `Write the name of a schedule and a time from 15m to 24h, for example: <command> <schedule> 2h. Schedules: <names>.` |
| The name is not unique | `More than one team has a schedule <schedule>. Write <team>/<schedule> or <team>/<schedule>.` |
| Another override is there | `Another override of <schedule> is in the way. Nothing was changed.` |
| The account is not linked | The answer to a person who is not linked, as for a button |

## Slack messages

The texts are those of [messages](messages.md): T1 to T5, the message after each action, and the answers to a press. Where a text says "Telegram", Slack has "Slack". This part says only what is special.

### Layout

| Part | How it is sent |
| --- | --- |
| Content | One `rich_text` block. The first line is bold; values from a payload have the style `code` |
| Buttons | One `actions` block below it with up to 4 buttons. The `value` of a button is the token of 22 characters |
| Notification on the phone, and clients without blocks | The field `text`: the first line and the title |
| Previews of links | Off: `unfurl_links` and `unfurl_media` are false |

A `rich_text` block holds text as data and not as markup: a mention, a link or a channel needs an element of its own, and Excubitor never writes one. That is why it is used, and not a `section` with `mrkdwn`, in which `*`, `_`, `~` and a backtick cannot be escaped.

### Escaping

| Field | Rule |
| --- | --- |
| `rich_text` block | Cleaned as on every channel (one line, no invisible characters), then put into `text` elements unchanged |
| `text` | `&`, `<` and `>` become `&amp;`, `&lt;` and `&gt;`, so `<!channel>`, `<!here>` and `<@U…>` stay text. `parse` is `none` and `link_names` is off, so `@channel` and `@here` stay text too |

The 30 hostile payloads of EXC-216 run through this channel (EXC-318).

### Answers

| Case | Form on Slack |
| --- | --- |
| Any answer to a press | An ephemeral message in the channel of the button, sent with `chat.postEphemeral` |
| Any answer to a command | The reply to the command itself, ephemeral |
| The person is not linked | `Your Slack account is not linked to an Excubitor user. Get a one-time code from your Excubitor account and send /excubitor link followed by the code.` |

### Linking

A signed-in user asks for a code through the API and sends it with `/excubitor link <code>`. The rules are those of Telegram: the code works once and for 15 minutes, and only its hash is stored. The number of the Slack user identifies the account; the name is kept for people to read.

| Situation | Reply |
| --- | --- |
| Linked | `Linked to <user-name>. Pages for you will arrive as direct messages from this app.` |
| Code expired, already used or unknown | `This code is not valid. Request a new one and try again.` |
| Already linked | `This Slack account is already linked to <user-name>.` |
| Unlinked | `Unlinked. You will no longer be paged in Slack.` |

## The Slack app

An operator creates an app in their own workspace; the project offers no shared app, because that would need a server of the project (N22).

| Setting of the app | Value |
| --- | --- |
| Scopes of the bot token | `chat:write` and `commands` |
| Slash command | `/excubitor` |
| Interactivity | On |
| Socket Mode | On, with an app-level token that has `connections:write` |
| Without Socket Mode | The same URL for the command and for interactivity, and the signing secret |

The Events API is not used: no action needs it, and the app does not have to read any message. The bot has to be a member of the channel of a team.

In HTTP mode a request counts only with a valid signature that is at most 5 minutes old. Both are checked before the body is read as anything else.

## Open points

| Point | Proposed answer | Decided by |
| --- | --- | --- |
| Approval of the texts and commands | Not done | Design partner teams, like the templates of EXC-211 |
| Limit of 3,000 characters for a message, and whether Slack refuses a longer `rich_text` block | 3,000; the documentation names no limit for this block | EXC-397 |
| Whether `chat:write` alone is enough to write to a person | Yes, by the documentation of `chat.postMessage` | EXC-397 |
| Whether a successful press needs an answer on Slack, as the message itself changes a moment later | Yes, so that both platforms do the same | Design partner teams |
| An override for another person, or for a later time, from chat | Not in M1b; the API can do it. A swap needs the other side to agree (EXC-500) | EXC-500 |
| More than one workspace | One workspace for each installation | Project owner |
