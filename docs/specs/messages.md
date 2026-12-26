# Telegram and email message specification

This page specifies the messages Excubitor sends on Telegram and by email in the first alpha: their content, the buttons, what a message looks like after a button is pressed, the error answers, and what happens when a user who is not linked presses a button. It prepares backlog task EXC-211 (milestone M1a).

> **Status: design phase, Proposed, 2026-12-24.** The code words the Telegram messages of a new page, a step, a skipped step and an unclaimed alert, and their changes, like the templates below (EXC-216). Copies by email are sent over SMTP (EXC-217). No message has been sent to a real chat or a real mailbox. EXC-211 requires that the message templates are approved by 2 design partner teams. That approval has not happened: no design partner team has been recruited yet (EXC-051). Until it happens, every wording, layout, button label, limit and duration on this page is a proposal. Statements about the Telegram Bot API are written from existing knowledge and must be checked against the official documentation and in the spike of EXC-210.

Sources: requirement B6 in the [system analysis](../../system-analysis.md); [ADR-0018](../adr/0018-chat-model-telegram-and-slack.md) (chat model); [ADR-0016](../adr/0016-expression-language-and-sandbox.md) (no user-written templates); [ADR-0030](../adr/0030-authentication-in-first-releases.md) (linked chat users); the [threat model](../threat-model.md); tasks EXC-211, EXC-214, EXC-215, EXC-216 and EXC-217 in the [backlog](../backlog.md). The behaviour behind each message is in the [escalation decision table](escalation-decision-table.md); its row codes (E01 to E36) are used below.

## Rules that hold for every message

| Rule | Detail | Source |
| --- | --- | --- |
| Content is built in code | One function per channel builds each message from the normalized alert and the group state. Users choose fields through CEL mapping; they never write markup or a message template | EXC-216, [ADR-0017](../adr/0017-message-rendering-and-escaping.md) |
| Alert data is untrusted | `title`, `labels` and every other value that comes from a payload is escaped for the channel before it is placed in a message. It stays on one line: line breaks become spaces, and characters that are invisible or change the direction of the text are dropped | EXC-216, threat model |
| Length is cut | Every field has a maximum length, and so has the whole message. A cut field ends with ` [cut]` | EXC-216; the limits are Proposed |
| A button carries no data | `callback_data` holds only an opaque 16-byte token that is looked up in the database | ADR-0018, EXC-215 |
| A button press is not an identity | Every callback checks that `from.id` is linked in `chat_identity` and that the user has permission on the alert group | ADR-0018, EXC-215 |
| Language | English only in M1a | Proposed. English and Vietnamese are a target for the UI in the system analysis; chat messages are not mentioned |
| Times | Shown in the time zone of the recipient for a private chat and for email, and in UTC for a shared channel, because a team has no time zone. Always with the offset from UTC, such as `2027-01-04 16:00:00 UTC+07:00` | Proposed |
| No link built from a payload | A message never turns payload text into a link, and link previews are turned off | EXC-216, ADR-0017 |

## Where messages go

| Destination | Used for | Condition |
| --- | --- | --- |
| Private Telegram chat with a person | A page to that person | The person pressed Start and linked the account (EXC-214). Otherwise the person has no usable paging channel |
| Telegram chat of a team (shared channel) | A step that targets a chat channel; notices about skipped steps, failed delivery and the end of an escalation run | The bot is a member of the chat |
| Email address of a person | A copy of a page | The person has a verified email contact method. Email never counts as a paging channel (EXC-178) |

## Telegram messages

Mock-ups show the text as a person reads it. Words in angle brackets are fields. The line in square brackets at the end is the row of inline buttons. Bold is used for the first line only; it is not shown in the mock-ups.

### T1. New page

Sent for step 1 of loop 1 of an escalation run (row E01).

```text
FIRING <severity>
<title>

Service: <service>
Team: <team>
Started: <start-time>
Events: <event-count>
Labels: <label-name>=<label-value>, <label-name>=<label-value>
Escalation: step <step> of <step-total>, loop <loop> of <loop-total>
Alert group: <group-id>

[ Ack ] [ Snooze ] [ Resolve ]
```

### T2. Escalation step

Sent for any later step or loop (rows E10 and E11). It is the layout of T1 with one more line that says why the person is paged. The duration counts from the start of the escalation run, and is written in its two largest units, such as `1 h 5 min`. A step that runs at once, because those before it were skipped, has no such line.

```text
FIRING <severity>
<title>

Not acknowledged for <duration>.

Service: <service>
Team: <team>
Started: <start-time>
Events: <event-count>
Labels: <label-name>=<label-value>, <label-name>=<label-value>
Escalation: step <step> of <step-total>, loop <loop> of <loop-total>
Alert group: <group-id>

[ Ack ] [ Snooze ] [ Resolve ]
```

### T3. Page after a return to firing

Sent as a new message when a snooze ends or an acknowledgement expires (rows E24 and E25), because editing an old message does not ring a phone. It is the layout of T1 with one of these lines in place of the "Not acknowledged" line.

```text
Snooze by <person> ended at <time>.
```

```text
Acknowledgement by <person> expired at <time>.
```

### T4. Step sent to a chat channel

Sent when a step targets a chat channel (row E07). It is the layout of T1 or T2. Anyone in the chat can see the buttons; only a linked and permitted user can use them.

### T5. Notices in the shared channel

A step was skipped (rows E02 to E05, E09 and E13). Several skipped steps of one transaction are listed in one message.

```text
STEP SKIPPED
<title>

Step <step> of <step-total>, loop <loop> of <loop-total>: <reason>
Service: <service>
Alert group: <group-id>
```

The reason is one of these lines:

```text
nobody is on call in schedule <schedule>
<person> has no usable paging channel
delivery to <person> failed on every channel
```

The escalation run ended with no acknowledgement (row E12).

```text
UNCLAIMED <severity>
<title>

Nobody acknowledged after <loop-total> loops of policy <policy>.
Service: <service>
Started: <start-time>
Events: <event-count>
Alert group: <group-id>

[ Ack ] [ Resolve ]
```

### T6. Nobody is on call soon

A schedule has a gap that begins within the next 24 hours. It goes to the managers of the team, or to its shared channel if none of them can be reached ([gaps](schedule-dst.md#gaps)). It has no buttons.

```text
NOBODY ON CALL
Schedule <schedule>

From <start-time> to <end-time>.

An escalation skips the steps of this schedule then. An override or another layer can cover it.
Team: <team>
```

## Buttons

| Button | Shown when the group is | Effect | Row |
| --- | --- | --- | --- |
| Ack | firing | The group becomes acknowledged; pending steps are cancelled | E14 |
| Snooze | firing | The button row is replaced by the duration row below | E19 |
| Resolve | firing, acknowledged, snoozed | The group becomes resolved | E21 |

Duration row shown after Snooze is pressed:

```text
[ 30 min ] [ 1 hour ] [ 4 hours ] [ Back ]
```

Pressing a duration snoozes the group. Pressing Back restores the first row and changes no state. Opening the duration row changes no state either.

Token rules:

| Rule | Detail | Status |
| --- | --- | --- |
| Size | 16 random bytes, written in `callback_data` as 22 base64url characters, inside the 64-byte limit | 16 bytes is Decided: ADR-0018. The encoding is Proposed |
| What a token maps to | One alert group, one action and, for a snooze, one duration | Proposed |
| What a token does not hold | No identifier of the group, the user or the organization can be read from it. The person is taken from `from.id` | Decided: ADR-0018 |
| Reuse | A token is not consumed by a press: the state of the group decides whether the action is still valid | Proposed |
| Expiry | None: a button of a resolved group answers that the group is resolved, and works again if the group is reopened | Proposed |

Proposed permission rule for M1a, which has 2 roles: a linked user may act on an alert group when the user is a member of the team that owns the service, or is an admin. If the integration has no service, the team is that of its escalation policy. A user whom an escalation has paged for the group may act on it too, also without being a member of the team: whoever is woken must be able to answer.

A refused press changes nothing. It is written to the log with the reason and the number of the Telegram account, and counted in `excubitor_chat_refused_actions_total`.

## A message after a button press

After a successful action the message takes the layout below: a new first line, the present number of events, the lines and buttons of the state, and no line Escalation or reason for the page. The title and the labels stay as they were sent. Every Telegram message of the alert group that still shows buttons is edited the same way, in private chats and in the shared channel, so that no chat keeps stale buttons. Edits never go ahead of a page: a page waits for at most one of them. A stale button that is pressed before its edit arrives gets the answer of the current state.

How it works (EXC-215): a change of the group marks its messages in the same transaction, and the role `notifier` changes them within about a second. If an edit fails, it is tried again after a minute; if Telegram refuses it for good, it is dropped. These messages stay as they are:

- a message without buttons, because a later change is told in a new message;
- a message in a private chat whose account has been unlinked since.

### After an acknowledgement

```text
ACKNOWLEDGED by <person> at <time>
<title>

Service: <service>
Team: <team>
Started: <start-time>
Events: <event-count>
Labels: <label-name>=<label-value>, <label-name>=<label-value>
Alert group: <group-id>
Returns to firing at <expiry-time> unless it is resolved.

[ Resolve ]
```

### After a snooze

```text
SNOOZED by <person> until <snooze-end-time>
<title>

Service: <service>
Team: <team>
Started: <start-time>
Events: <event-count>
Labels: <label-name>=<label-value>, <label-name>=<label-value>
Alert group: <group-id>

[ Resolve ]
```

### After a resolve

The first line is one of the two below. The message keeps no button.

```text
RESOLVED by <person> at <time>
```

```text
RESOLVED by the alert source at <time>
```

```text
RESOLVED by <person> at <time>
<title>

Service: <service>
Team: <team>
Started: <start-time>
Events: <event-count>
Duration: <duration>
Alert group: <group-id>
```

### After a return to firing

When a snooze ends or an acknowledgement expires, the old messages get the first line below and no button, and the page of T3 is sent as a new message.

```text
FIRING AGAIN since <time>, see the new message
```

## Answers to a button press

Every press gets an answer through `answerCallbackQuery`, so the button stops showing a spinner. "Toast" is a short notice that disappears; "alert" is a dialog the user must close.

| Case | Form | Text | State change | Row |
| --- | --- | --- | --- | --- |
| Ack accepted | Toast | `Acknowledged.` | Yes | E14 |
| Snooze accepted | Toast | `Snoozed until <snooze-end-time>.` | Yes | E19 |
| Resolve accepted | Toast | `Resolved.` | Yes | E21 |
| Already acknowledged | Toast | `Already acknowledged by <person> at <time>.` | No | E16 |
| Ack while snoozed | Toast | `Snoozed by <person> until <snooze-end-time>.` | No | E17 |
| Snooze while acknowledged or snoozed | Toast | `Snooze is only possible while the alert is firing.` | No | E20 |
| Already resolved | Toast | `Already resolved at <time>.` | No | E18, E22 |
| User not linked | Alert | `Your Telegram account is not linked to an Excubitor user. Open a private chat with this bot, press Start and send your one-time code.` | No | E23 |
| User linked, no permission | Alert | `You do not have permission to act on alerts of team <team>.` | No | E23 |
| Token unknown or expired | Alert | `This button is no longer valid.` | No | none |
| Internal error | Alert | `The action failed and nothing was changed. Try again.` | No | none |

## An unlinked user presses a button

This is the case ADR-0018 and EXC-215 decide: the user is refused and the state does not change.

1. The callback arrives with a token and `from.id`.
2. The token is looked up. `from.id` is not found in `chat_identity`.
3. The answer is the "User not linked" alert of the table above. It is shown only to the person who pressed.
4. The alert group, its timers and its notifications are not changed. The message in the chat is not edited, so other people in the chat see nothing.
5. The attempt is recorded. Proposed: one log line and one metric, with the Telegram user ID and the alert group, and with no text controlled by the user.
6. The bot does not send a private message to that user: a bot cannot message a person who has not pressed Start (ADR-0018).

The same steps apply to a linked user without permission, with the other alert text.

## Linking messages

Linking uses a one-time code or a deep link and records `chat_identity` (ADR-0018, EXC-214). The code is issued to a signed-in user through the API. The texts are Proposed.

| Situation | Reply of the bot in the private chat |
| --- | --- |
| Start pressed with no code | `Send the one-time code from your Excubitor account to link this Telegram account.` |
| Valid code or deep link | `Linked to <user-name>. Pages for you will arrive in this chat.` |
| Code expired, already used or unknown | `This code is not valid. Request a new one and try again.` |
| Telegram account already linked | `This Telegram account is already linked to <user-name>.` |
| Unlink confirmed | `Unlinked. You will no longer be paged in this chat.` |

The reply to a bad code is the same for expired, used and unknown codes, so that it does not reveal which codes exist.

## Email

Email is a copy of a page for people who have a verified email contact method. It carries no button and no action link: a request that changes state by GET is not allowed (threat model), and the alpha has no web UI to link to.

| Event | Email in M1a | Status |
| --- | --- | --- |
| New page (T1) | One email | Decided: B6 names email as a channel |
| Escalation step (T2), page after a return to firing (T3) | One email per page | Proposed |
| Acknowledgement, snooze, resolve | No email | Proposed. These are not pages, and the outbox key of ADR-0006 covers pages |
| Notices of the shared channel | No email | Proposed |

Subject:

```text
[FIRING][<severity>] <title> (<service>)
```

Body, plain text part:

```text
FIRING <severity>
<title>

<reason-line>

Service: <service>
Team: <team>
Started: <start-time>
Events: <event-count>
Labels:
  <label-name> = <label-value>
  <label-name> = <label-value>
Escalation: step <step> of <step-total>, loop <loop> of <loop-total>
Alert group: <group-id>

This email cannot acknowledge the alert. Acknowledge it in Telegram or through the API.
Sent by Excubitor at <installation-name>.
```

The reason line is empty for a new page and is the "Not acknowledged", "Snooze ended" or "Acknowledgement expired" line of T2 and T3 otherwise.

Proposed email rules: the message has a plain text part and an HTML part with the same content and no remote image; the subject has no line break; all emails of one alert group carry the same thread headers so that mail clients group them. Built in EXC-217: `In-Reply-To` and `References` name an identifier made from the alert group and the domain of the sender.

## Push message

A page through ntfy (EXC-331, proposed) has the text of T1 to T3. The first line is the title, so that the phone shows it in bold. Its priority is 5, the highest. It has one button:

| Button | Effect |
| --- | --- |
| Acknowledge | Opens `<public-address>/ack/<token>` in the browser. The link belongs to the person and the alert group, works once and for 24 hours |

When the state of the alert group changes, the message is replaced by the one in "A message after a button press", with priority 2 (no sound) and without a button. Notices of the shared channel are not pushed.

The page behind the link:

| Case | Heading | Text |
| --- | --- | --- |
| The alert fires | `Acknowledge this alert?` | `<title>`, `It is recorded for <person>.` and the button `Acknowledge` |
| After the button | `Acknowledged` | `<title>`, `By <person> at <time>.` |
| Used before | `Nothing was changed` | `This link was used at <time>. It works once.` |
| Too old | `Nothing was changed` | `This link has expired.` |
| The alert does not fire | `Nothing was changed` | The answer to a press of Ack, such as `Already acknowledged by <person> at <time>.` |
| Not a link of this server | `This link is not valid` | None: it does not say why |

## Test page

`excubitor test-page` sends this text, by Telegram without buttons, and by email with the subject `[TEST] Test page for <person>` (proposed):

```text
TEST
Test page for <person>

Nothing is wrong, and you do not have to do anything.
Messages about real alerts reach you in the same way.
Channel: <channel>
```

## Escaping and truncation

| Channel | Rule | Status |
| --- | --- | --- |
| Telegram | Messages use the HTML parse mode. `&`, `<` and `>` in every field are escaped. The only tags in a message are the ones the function writes itself | "Telegram HTML" is in the threat model; the rest is EXC-216 |
| Telegram | Values that come from a payload (`title`, label names and values) are placed inside a code element, so that Telegram does not turn `@name` into a mention or a URL into a link | EXC-216, tested with 30 hostile payloads against the fake Telegram. To be verified with a real client in EXC-210 |
| Telegram | Link previews are turned off on every message | EXC-216 |
| Email | The plain text part is not interpreted. In the HTML part every field is escaped and no field is placed in an attribute or a link | EXC-216 |
| Email | Carriage returns and line feeds are removed from every value used in a header | EXC-216 |

Proposed length limits. They are counted in characters of the text that people see, and the whole Telegram message in UTF-16 units, as Telegram does. If the message is still too long, labels are left out from the end, and then notes such as those of skipped steps:

| Field | Limit |
| --- | --- |
| `title` | 200 |
| Label name | 60 |
| Label value | 120 |
| Number of labels shown | 10, in alphabetical order of name, then `and <n> more` |
| Service, team, schedule, policy and person names | 80 each |
| A line of reasons, such as those of a skipped step | 500 |
| Whole Telegram message | 3,500, under the platform limit of 4,096 that must be checked in EXC-210 |
| Text of a button answer | 180, under the platform limit of 200 that must be checked in EXC-210 |
| Email subject | 150 |

## Open points

| Point | Proposed answer | Decided by |
| --- | --- | --- |
| Approval of every template | Not done | 2 design partner teams (EXC-211) |
| Snooze durations and whether to show them as a second button row | 30 minutes, 1 hour, 4 hours; second row | Design partner teams (EXC-211) |
| Whether email is sent for acknowledgement and resolve | No | Design partner teams (EXC-211) |
| Whether messages are also offered in Vietnamese | Not in M1a | Project owner |
| Whether the answer to an unlinked user can open the bot through a deep link | Not assumed; to be checked | EXC-210 |
| Whether the event counter in a sent message is refreshed while the group stays firing | No; it is refreshed only when the message is edited for a state change, to stay inside the rate limit | EXC-210 measures the rate limit |
| Where a refused attempt is recorded | Log line and metric, not the event log of the alert group | EXC-215 |
| Who may act on an alert group | Members of the owning team, people whom the group has paged, and admins | EXC-228 |
| Slack messages and the action matrix per release | On their own page, [ChatOps actions and Slack messages](chatops.md) | EXC-315 (M1b) |
