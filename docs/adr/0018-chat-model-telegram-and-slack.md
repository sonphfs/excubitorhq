# ADR-0018: Chat model: Telegram and Slack

## Status

Proposed, 2026-12-24. The Telegram spike and acceptance are task EXC-210 (milestone M1a). The Slack part is confirmed in M1b. Telegram rate limits are not verified yet.

## Context

Telegram is the first chat channel (alpha, M1a). Slack follows at beta (M1b), where both channels must support the same operations. The original design said "Telegram Bot API" without choosing a library and left out five real constraints:

1. `callback_data` on a button is at most 64 bytes.
2. `getUpdates` allows one consumer. Two replicas need to coordinate. A webhook does not reach an installation behind NAT.
3. Anyone in a group chat can press the acknowledge button.
4. A bot cannot message a person who has not pressed Start.
5. Per-group rate limits (about 20 messages per minute, not re-verified) cause congestion during an alert storm.

The stack review compared four Go libraries on 2026-12-24:

| Library | Latest | Maintained | Forum topics | Dependencies | Note |
| --- | --- | --- | --- | --- | --- |
| `go-telegram/bot` | v1.32.0 (2026-12-14) | Yes | Yes | None | Bot API 10.5; one main maintainer |
| `mymmrac/telego` | v1.14.0 (2026-11-22) | Yes | Yes | fasthttp, sonic and others | Heavier dependency tree |
| `PaulSonOfLars/gotgbot` | v2.0.0-rc.37 | Yes | Yes | Not checked | Still a release candidate |
| `go-telegram-bot-api/telegram-bot-api` | v5.5.1 (2021-12-13) | No, last commit 2022-10-20 | No | | Cannot meet the forum topic requirement |

## Decision

**Telegram.**

- Library: `go-telegram/bot`, pinned, was the plan. The adapter as built calls the few methods it needs with `net/http` (see below).
- Long polling is the default. One consumer holds a lease stored in the database, so two replicas never call `getUpdates` at the same time.
- Webhook mode is optional and requires `secret_token`. Without it the process refuses to start.
- `callback_data` carries only an opaque 16-byte token that is looked up in the database.
- Account linking uses a one-time code or a deep link and is recorded in `chat_identity`. Every callback checks that `from.id` is linked and has permission.
- Sending uses a queue per chat and honours `retry_after`.

**Long polling, as built with EXC-213.** Proposed until the spike (EXC-210) has run against the real Telegram.

- The table `chat_update_lease` holds the reader of each bot, the end of its lease (6 seconds) and the number of the next update. Every replica with the role `api` tries each second to become the reader.
- An update is marked as done in the transaction that makes its changes, and only by the holder of the lease. A process that loses the lease in the middle changes nothing. What the bot answers comes after that transaction and can be lost.
- The reader extends the lease every 2 seconds, also while it waits for Telegram. If it cannot, because its network is cut for example, it stops before the lease ends (EXC-361). The metric `excubitor_chat_lease_held` shows the reader.
- A process that stops gives the lease back. After a crash or a cut, another one takes over within about 7 seconds; Telegram keeps updates for a day. Telegram may refuse the new reader with `Conflict` until the last request of the old one has ended, which takes up to 10 seconds more.
- After 5 days without an update the position is forgotten, because Telegram may continue with a lower number after a week.
- The adapter calls the Bot API with `net/http`, not with `go-telegram/bot`: the library keeps the position in memory, and the lease needs it in the database. Sending does not use it either (EXC-212): it needs four methods, and the notifier, not the adapter, decides about retries.

**Webhook mode, as built with EXC-213.** Proposed until EXC-210.

- `EXCUBITOR_TELEGRAM_WEBHOOK_URL` turns it on, and the server then never calls `getUpdates`. Each process with the role `api` registers the webhook when it starts, and takes updates at `/telegram/webhook` on the listener of the REST API.
- The secret has at least 32 characters. The server compares it before it reads the body, and in a time that does not depend on it.
- Telegram can deliver an update twice, to two replicas, and in any order. The table `chat_update_done` keeps the number of each one that is done, written in the transaction that makes its changes. Numbers older than 5 days are deleted.
- If the database fails, the answer is 503 and Telegram delivers the update again.

**Account linking, as built with EXC-214.** The details are proposed.

- A user has one code at a time. It is random (more than 128 bits), works once and for 15 minutes, and the database keeps only its hash.
- Only a session can ask for a code, for its own user. Neither an admin nor an API token can: whoever sends the code gets the pages of the user and can act for them.
- The bot takes a code in a private chat only, because in a group everybody would see it.
- The number `from.id` identifies an account. The username is kept for people to read and is never compared.
- Unlinking, with `/unlink` or by deleting the contact method, also cancels pages to the account that wait to be sent.
- People who are not linked get at most one answer a second, all of them together, so that they cannot use up the messages that the bot may send.

**Sending, as built with EXC-212.** The numbers are proposed until EXC-210 has measured the limits.

- Each chat has a queue, shared by all replicas: a row of the table `send_slot` says when the next message may go. A chat gets one message at a time, the oldest first. Chats do not wait for each other.
- A private chat gets one message a second, with up to 10 at once after a quiet time. A group or a channel gets one in 4 seconds, with up to 5 at once, so never more than 20 in a minute.
- `retry_after` stops the chat for that time on every replica.
- If a process dies during a send, the other messages of that chat wait for up to 15 seconds. The message itself waits for its lease (ADR-0006).
- Changing an old message counts like sending one. A page to the same chat goes first.
- The limit of all chats together, 25 messages a second, holds for each process. Answers to a button press and to `/start` go out at once, outside the queue.

**Slack.**

- Library: `slack-go/slack`, pinned. Slack has no official Go SDK.
- Socket Mode is the default; signed requests over HTTP are optional.

**Slack adapter, as built with EXC-316.** Proposed until a real workspace has been tried (EXC-397).

- `slack-go/slack` v0.36.0 makes the requests, keeps the Socket Mode connection and checks signatures. All of it goes through the outbound client (EXC-330), also the WebSocket, for which `gorilla/websocket` is a direct dependency. The library does not repeat a request: the notifier decides about that.
- A message is a block of rich text, in which a text cannot become a mention or a link ([specification](../specs/chatops.md#slack-messages)).
- The Events API is not used: buttons and the slash command arrive without it, over Socket Mode or as signed requests over HTTP.

**Limits stated to users.** Telegram does not override a phone's silent mode. It does not replace an urgent channel; ntfy (M1b) and voice calls (M1c) cover that.

The sequence below shows an acknowledgement pressed in Telegram, with the checks made before it counts.

```mermaid
sequenceDiagram
    participant N as notifier
    participant T as Telegram Bot API
    participant U as Responder
    participant G as api, chat gateway
    participant DB as PostgreSQL

    N->>DB: store opaque 16-byte token for the Ack button
    N->>T: sendMessage with inline button, callback_data = token
    T->>U: page
    U->>T: press Ack
    G->>DB: hold the long-polling lease
    G->>T: getUpdates
    T-->>G: callback_query with token and from.id
    G->>DB: look up the token
    G->>DB: is from.id linked in chat_identity, and permitted?
    alt linked and permitted
        G->>DB: alert_group to acknowledged, DELETE pending timers
        G->>T: answerCallbackQuery, edit message to show who acked
    else not linked, or no permission
        G->>T: answerCallbackQuery with a refusal
        Note over G,DB: Nothing changes. The attempt is recorded.
    end
```

## Consequences

- Works behind NAT with no inbound port, which suits self-hosted installations.
- Safe with two replicas: no `getUpdates` conflict and no update handled twice (EXC-213).
- An acknowledgement by a linked user cancels pending steps and records the right person; an unlinked user is refused and the state does not change (EXC-215).
- A person must press Start and link an account before the bot can page them directly. The on-call API warns when someone with a shift in the next 24 hours has no verified paging channel.
- The project follows changes of the Bot API itself for the methods it uses. The adapter stays behind the notifier interface, so a library can still take its place.
- `slack-go/slack` is 0.x and has breaking changes between minor versions; upgrades are deliberate.
- Per-chat queues add delay during a storm: 100 messages to one group take more than 6 minutes. A page to a person does not wait for the group, but a page that a step sends to that group does. Grouping alerts (M1b) is the remedy. The rate limit is measured in the spike and written down.

## Alternatives considered

| Alternative | Why it was not chosen |
| --- | --- |
| `go-telegram-bot-api/telegram-bot-api` | Unmaintained since 2022; no forum topics |
| `mymmrac/telego` | Heavier dependencies, against the goal of a small binary |
| `PaulSonOfLars/gotgbot` | Release candidate only |
| Webhook as the only Telegram mode | Installations behind NAT cannot receive it |
| Putting identifiers in `callback_data` | 64-byte limit; exposes internal identifiers |
| Slack Events API only | Self-hosted installations often have no inbound port |

Sources: [go-telegram/bot](https://github.com/go-telegram/bot), [mymmrac/telego](https://github.com/mymmrac/telego), [PaulSonOfLars/gotgbot](https://github.com/PaulSonOfLars/gotgbot), [go-telegram-bot-api](https://github.com/go-telegram-bot-api/telegram-bot-api), [slack-go/slack](https://github.com/slack-go/slack).
