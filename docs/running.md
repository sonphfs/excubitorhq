# Run the server

> **Early development version.** Without further setup, every new alert, and its end, becomes one message to one fixed chat in Telegram or Slack. Teams, schedules and escalation policies can be created through the REST API. People who have linked their Telegram or Slack account can be paged, and can acknowledge, snooze and resolve an alert with the buttons below its message. This has been tested against a fake Telegram and a fake Slack only. Do not rely on it to wake anyone.

To set up a server, with Docker Compose or as a service of systemd, follow [Install Excubitor](install.md). This page is the reference for the settings and for what the server does.

## Settings

The server reads environment variables. `excubitor serve -h` lists them too.

| Variable | Needed by | Meaning |
| --- | --- | --- |
| `EXCUBITOR_DATABASE_URL` | `migrate`, `serve` | PostgreSQL 16 or later |
| `EXCUBITOR_DATABASE_POLL_ONLY` | `serve` | `true` if the database is behind PgBouncer in transaction mode. Default `false`. See [below](#behind-pgbouncer) |
| `EXCUBITOR_AUTO_MIGRATE` | `serve` | `true` upgrades the schema at start. Only for an installation with one process that has all roles. Default `false`. See [Upgrade](#upgrade) |
| `EXCUBITOR_MASTER_KEY` | `serve`, `keys rotate` | The [master key](#the-master-key): 64 hexadecimal digits, which are 32 random bytes. Without it the server does not start. All replicas need the same value |
| `EXCUBITOR_OTHER_MASTER_KEYS` | `serve`, `keys rotate` | Further master keys that can only decrypt, separated by commas. Needed only while you [change the key](#change-the-master-key) |
| `EXCUBITOR_INGEST_TOKEN` | role `ingest` | Token that alert sources send. At least 32 characters. The database keeps only its hash. All replicas need the same value: the one that starts last sets it, and the token before it stops working |
| `EXCUBITOR_INGEST_SOURCE_TYPE` | role `ingest` | Preset that reads the alerts sent with the token: `generic`, `alertmanager` or `grafana`. Default `generic` |
| `EXCUBITOR_INGEST_MAX_BODY_BYTES` | role `ingest` | Largest payload of an alert source, from 1024 to 16777216 bytes. Default `1048576`, which is 1 MiB |
| `EXCUBITOR_INGEST_RATE_PER_SECOND` | role `ingest` | How many requests a second each integration may send to one process, from 1 to 100000. Default `100`. See [Limits](#limits-for-alert-sources) |
| `EXCUBITOR_INGEST_DAILY_BYTES` | role `ingest` | How many bytes in the database the alerts of each integration may use on a UTC day. Default `1073741824` (1 GiB), at least 4 times `EXCUBITOR_INGEST_MAX_BODY_BYTES`, or `0` for no limit. See [Limits](#limits-for-alert-sources) |
| `EXCUBITOR_TRUSTED_PROXIES` | roles `ingest`, `api` | Networks and addresses of proxies in front of the server, such as `127.0.0.1,10.1.0.0/16`. The server believes their `X-Forwarded-For`, and nobody else's. Default: none |
| `EXCUBITOR_EVENT_RETENTION_DAYS` | role `engine` | How many days received payloads are kept, from 1 to 3650. Default `90`. The server deletes older ones for good, a whole UTC day at a time. Alert groups and their log stay. Give every replica the same value: the smallest one decides |
| `EXCUBITOR_TELEGRAM_BOT_TOKEN` | role `notifier`, unless it has Slack | Token of your bot. The role `api` runs without it, but then nobody can link a Telegram account |
| `EXCUBITOR_TELEGRAM_CHAT_ID` | role `engine`, unless it has a Slack channel | The chat for every alert of an integration without an escalation policy, and for the notices of a team without a shared channel |
| `EXCUBITOR_LISTEN_ADDRESS` | role `ingest` | Default `:8080` |
| `EXCUBITOR_API_ADDRESS` | role `api` | Listener of the REST API. Default `127.0.0.1:8082`, so only the machine itself reaches it |
| `EXCUBITOR_TELEGRAM_API_URL` | roles `notifier`, `api` | Default `https://api.telegram.org`. Tests point it at the fake Telegram ([testing.md](testing.md)) |
| `EXCUBITOR_TELEGRAM_WEBHOOK_URL` | role `api` | Turns on [webhook mode](#let-telegram-call-the-server) |
| `EXCUBITOR_TELEGRAM_WEBHOOK_SECRET` | role `api` | The secret of the webhook |
| `EXCUBITOR_BREAK_GLASS_CHAT_ID` | every process | A Telegram chat that hears of it [when paging is down](#hear-of-it-when-paging-is-down). Without it only the log does |
| `EXCUBITOR_BREAK_GLASS_BOT_TOKEN` | every process | Token of another bot for that chat. Default: the one in `EXCUBITOR_TELEGRAM_BOT_TOKEN` |
| `EXCUBITOR_SLACK_BOT_TOKEN` | roles `notifier`, `api` | Turns on [Slack](#use-slack), beside Telegram or in its place |
| `EXCUBITOR_SLACK_APP_TOKEN` | role `api` | Token for Socket Mode |
| `EXCUBITOR_SLACK_SIGNING_SECRET` | role `api` | Signing secret for requests over HTTP, in place of Socket Mode |
| `EXCUBITOR_SLACK_CHANNEL_ID` | role `engine` | Does in Slack what `EXCUBITOR_TELEGRAM_CHAT_ID` does. If both are set, Telegram is used |
| `EXCUBITOR_SLACK_API_URL` | roles `notifier`, `api` | Default `https://slack.com/api/`. Tests point it at the fake Slack |
| `EXCUBITOR_OUTBOUND_PRIVATE_NETWORKS` | roles `notifier`, `api` | Private networks that the server may send requests to, such as `10.1.0.0/16,192.168.7.9`. Default: none. See [below](#requests-to-other-machines) |
| `EXCUBITOR_SMTP_ADDRESS` | roles `engine`, `notifier` | Host and port of a mail server. Without it there is no email. See [below](#copies-by-email) for this and the next six |
| `EXCUBITOR_SMTP_SECURITY` | role `notifier` | `starttls` (default), `tls` or `none` |
| `EXCUBITOR_SMTP_USERNAME` | role `notifier` | Empty if the mail server asks for no sign-in |
| `EXCUBITOR_SMTP_PASSWORD` | role `notifier` | The password |
| `EXCUBITOR_SMTP_PASSWORD_FILE` | role `notifier` | A file that holds the password, in place of the variable above |
| `EXCUBITOR_SMTP_FROM` | role `notifier` | Address of the sender |
| `EXCUBITOR_INSTALLATION_NAME` | role `notifier` | Name of this server in the last line of an email. Default: the domain of the sender |
| `EXCUBITOR_INTERNAL_ADDRESS` | `serve` | Listener of `/healthz`, `/readyz`, `/metrics` and `/debug/pprof/` ([observability.md](observability.md)). Default `127.0.0.1:9464`. It has no password: keep it private |
| `EXCUBITOR_LOG_LEVEL` | `serve` | `debug`, `info` (default), `warn` or `error` |
| `EXCUBITOR_LOG_FORMAT` | `serve` | `json` (default) or `text` |

The server speaks plain HTTP. Put a [reverse proxy with TLS](install.md#let-other-machines-reach-it) in front of it before a token crosses a network.

## The master key

The server encrypts every secret that it stores and has to read back. The key for this is not in the database, so a backup of the database gives nobody a secret. Make a key once for an installation, and put it into the environment of every server:

```sh
excubitor keys new
```

- **Keep a copy of the key, apart from the backups of the database.** Nothing else can decrypt the secrets.
- The server never makes a key by itself. Without one, `serve` ends with a message that names the variable.
- The first server that starts binds the database to its key. From then on, a server with another key ends with the message `the database needs another master key` and the ID of the right one. The ID is computed from the key and is not secret.

So far, this binding is the only thing that is encrypted. The Telegram token is read from the environment and is not stored. Tokens, sessions and passwords are not encrypted either: the database holds only their hashes.

### Change the master key

1. Make a new key with `excubitor keys new`.
2. With more than one server, add the new key to `EXCUBITOR_OTHER_MASTER_KEYS` of each and restart them one by one. This way, each can read what another one writes in the next step.
3. Set `EXCUBITOR_MASTER_KEY` to the new key and `EXCUBITOR_OTHER_MASTER_KEYS` to the old one, and restart the servers.
4. When all of them run with the new key, run `excubitor keys rotate` with the same two variables. It moves every secret to the new key, or none if it fails, and can be repeated. The servers can keep running.
5. Remove `EXCUBITOR_OTHER_MASTER_KEYS` and restart. If a secret still needed the old key, the server would refuse to start. Keep the old key for as long as you keep backups from before the change.

## The first admin

There is no default password, and nobody becomes admin by being the first to visit. After `excubitor migrate`, create an admin where `EXCUBITOR_DATABASE_URL` is set:

```sh
excubitor admin create -email ann@example.com -name "Ann Lee" -time-zone Europe/Berlin
```

The command makes up a password and prints it once. If somebody has lost theirs, `excubitor admin reset-password -email ann@example.com` prints a new one and ends all their sessions. It works for every user, not only for admins.

Then sign in to the REST API ([OpenAPI document](../api/openapi.yaml)) and create a token for scripts:

```sh
curl -si http://127.0.0.1:8082/v1/session -d '{"email": "ann@example.com", "password": "..."}'
curl -s http://127.0.0.1:8082/v1/api_tokens -H 'Cookie: <from Set-Cookie>' -H 'X-CSRF-Token: <csrf_token>' -d '{"name": "setup"}'
curl -s http://127.0.0.1:8082/v1/integrations -H "Authorization: Bearer $EXCUBITOR_API_TOKEN"
```

The token can do what you can do. Add `"scope": "read"` for one that can only read, and `"expires_at": "2027-06-30T00:00:00Z"` for one that ends. For a machine, an admin creates a service token under `/v1/service_tokens` with a `role` as well. It belongs to nobody and stays when its creator leaves. Lists show when each token was last used.

Before another machine reaches the API, put a proxy with TLS in front of it. The proxy sends the paths under `/v1/ingest/` to `EXCUBITOR_LISTEN_ADDRESS` and all others to `EXCUBITOR_API_ADDRESS`. A browser sends the session cookie over HTTPS only. There is no web UI yet.

## The audit log

Every change through the API leaves one record of who made it: in the table `audit_log`, and as a line of JSON on the standard output of the role `api`. The server log goes to the standard error, so the two can be collected apart. A wrong password leaves a record too. So do `admin create`, `admin reset-password` and `keys rotate`, but only in the table. There is no page or operation that shows the records yet. Read them with SQL:

```sql
SELECT occurred_at, actor, user_id, address, action, resource, outcome, detail FROM audit_log ORDER BY occurred_at DESC LIMIT 20;
```

A record names the fields of a request but not their values, apart from the role of a user. The database refuses to change or delete records, also for the user that owns the table. They are kept forever.

## Apply a configuration file

One YAML file can hold the users, teams, schedules, escalation policies, services and integrations ([format](specs/yaml-config.md), [example for a team of five](../examples/small-team.yaml)). `excubitor apply` sends it to the REST API, with a token of an admin:

```sh
export EXCUBITOR_API_TOKEN=...
excubitor apply -file config.yaml -preview
excubitor apply -file config.yaml
```

- With `-preview` it shows what would change, and changes nothing.
- A file is applied as a whole or not at all. Each mistake is reported with its line and column.
- Applying the same file again changes nothing. Objects that are not in the file stay as they are.
- The token of a new integration is printed once. The database keeps only its hash.
- A warning names everyone who is on call and cannot be paged, because no [Telegram account](#link-a-telegram-account) is linked.
- A new user has no password. `excubitor admin reset-password` makes the first one.
- `EXCUBITOR_API_URL` is the address of the API, by default `http://127.0.0.1:8082`.

## Import from another on-call system

`excubitor import` brings users, teams, schedules, overrides, escalation policies and integrations along from another system. It reads a file and never calls that system. For Opsgenie the file is the neutral JSON of the [export tool](opsgenie/convert.md):

```sh
export EXCUBITOR_API_TOKEN=...
excubitor import opsgenie -in export.json -dry-run
excubitor import opsgenie -in export.json -ingest-url https://oncall.example.com > report.txt
```

- With `-dry-run` the server makes every check and changes nothing. Read this report first.
- The report lists what changes its meaning, every object that is not imported with the reason, the old and the new webhook URLs, and the people on call who cannot be paged yet.
- Everything is imported in one step, or nothing.
- A second run changes nothing. If the source has changed, it brings those changes along and overwrites what was changed here since.
- Users who are here already stay as they are. New ones get the role `user`.
- The new webhook URLs hold tokens that are shown once. Keep the report as you keep a password.

For Grafana OnCall, save its configuration to a file first. That only reads, and works as long as the old system runs:

```sh
export GRAFANA_ONCALL_TOKEN=...
excubitor grafana-oncall capture -url https://old-oncall.example.com -out oncall.json
excubitor import grafana-oncall -in oncall.json -dry-run
```

The file holds personal data and the secret webhook URLs of the old system. Delete it after the import.

[The rules](specs/import.md) say what becomes of each object.

## Link a Telegram account

A step of an escalation policy that names a person pages their Telegram account. Each person links their own, once:

1. Sign in, and ask for a code with the session. An API token cannot do this:

   ```sh
   curl -s -X POST http://127.0.0.1:8082/v1/telegram_link_codes -H 'Cookie: <from Set-Cookie>' -H 'X-CSRF-Token: <csrf_token>'
   ```

2. Open the `url` of the answer and press Start, or send the `code` to the bot in a private chat. The code works once, for 15 minutes.
3. The bot answers `Linked to <name>`.

To end the link, send `/unlink` to the bot, or delete the contact method through the API. It counts at once, also for pages that are waiting to be sent.

Somebody with a linked account can take over on-call duty from the chat: `/override Primary 2h` puts them on call in the schedule Primary for 2 hours, from 15 minutes (`15m`) to 24 hours. It works while no other override of the schedule is in the way. The API ends it earlier.

A bot belongs to one installation. If a second one uses the same token, or the bot has a webhook, Telegram refuses and the log says `Conflict`.

### Let Telegram call the server

By default the server asks Telegram for what people send and press. That works behind NAT, and nothing has to reach the server. If Telegram can reach it, it can deliver instead. Set both on every process with the role `api`:

```sh
EXCUBITOR_TELEGRAM_WEBHOOK_URL=https://pager.example.com/telegram/webhook
EXCUBITOR_TELEGRAM_WEBHOOK_SECRET=<output of: openssl rand -hex 32>
```

- The address must be `https` and end in `/telegram/webhook`. The proxy sends that path to `EXCUBITOR_API_ADDRESS`. Telegram takes only the ports 443, 80, 88 and 8443, and a certificate that is not self-signed.
- Without a secret of 32 to 256 letters, digits, `_` and `-` the server does not start. Telegram sends it with each delivery, and a request without it gets `401`.
- The server registers the webhook when it starts. If Telegram refuses, the server logs an error and tries again.
- To go back, unset both, and delete the webhook once: `curl https://api.telegram.org/bot<token>/deleteWebhook`. Until then the log says `Conflict`.

## Use Slack

Slack works beside Telegram or alone. A person who has linked both is paged in both.

1. Create an app in your workspace at `https://api.slack.com/apps`. Under "OAuth & Permissions" give its bot the scopes `chat:write` and `commands`, then install it. The token that begins with `xoxb-` is `EXCUBITOR_SLACK_BOT_TOKEN`.
2. Choose how the server hears what people do. Set one of the two, on every process with the role `api`:
   - **Socket Mode** needs no public address. Turn it on in the app, and make an app-level token with the scope `connections:write`. It begins with `xapp-` and is `EXCUBITOR_SLACK_APP_TOKEN`.
   - **HTTP:** set `EXCUBITOR_SLACK_SIGNING_SECRET` to the signing secret of the app. Slack has to reach `/slack/webhook` at `EXCUBITOR_API_ADDRESS` through your proxy with TLS. A request with a wrong signature, or one older than 5 minutes, gets `401`.
3. Add the slash command `/excubitor` and turn on "Interactivity". For HTTP both need the address `https://<your server>/slack/webhook`.
4. Set `EXCUBITOR_SLACK_CHANNEL_ID` to the ID of a channel, such as `C0123ABCD`, and invite the app to it. Do the same for the channel of each team.

To get pages there, a person signs in, asks for a code with `POST /v1/slack_link_codes`, and sends the `command` of the answer in any channel of Slack. Nobody else sees it. `/excubitor unlink` ends the link.

- `/excubitor override Primary 2h` puts the sender on call in the schedule Primary from now on, as in Telegram.
- The bot, the buttons and the texts are listed in [ChatOps actions](specs/chatops.md).
- One installation serves one workspace.
- To run without Telegram under Docker Compose, delete the two lines `EXCUBITOR_TELEGRAM_...` in `compose.yaml` too: they stop Compose when they are empty.
- In Socket Mode every process with the role `api` has a connection, and `excubitor_chat_slack_connected` shows it.

## Copies by email

If a mail server is set, every page of a person also goes to their verified email addresses. Give the settings to every process with the role `engine` or `notifier`:

```sh
EXCUBITOR_SMTP_ADDRESS=smtp.example.com:587
EXCUBITOR_SMTP_USERNAME=pager
EXCUBITOR_SMTP_PASSWORD_FILE=/run/secrets/smtp_password
EXCUBITOR_SMTP_FROM=pager@example.com
```

- **An email is a copy, not a page.** It wakes nobody and has no buttons. A person who has only an email address is skipped, and an email that arrives does not count when every Telegram message of a step fails.
- **An admin decides which addresses count.** An address is verified if an admin has added it, with `POST /v1/users/<id>/contact_methods` and `{"type": "email", "address": "ann@example.com"}`. One that a user adds without being an admin gets nothing, because the server cannot check yet whose it is. The address to sign in with is not used by itself.
- `starttls` is for port 587 and `tls` for port 465. Without TLS nothing is sent, and the certificate must be valid for the host. `none` is for a mail server on the same machine that asks for no sign-in.
- The server signs in with the method PLAIN. A mail server that offers only LOGIN or OAuth does not work.
- A status 4xx, an outage and a refused password or sender are tried again, like a message to Telegram. If the server refuses the recipient or the mail with 5xx, the email is given up and an error is logged.
- The emails of one alert group are in one thread.

## Send a test page

To see whether a page reaches a person, run this with the same environment as the server:

```sh
excubitor test-page -email ann@example.com -channel telegram
```

It sends one message to each Telegram account that the person has linked, with `-channel slack` to each Slack account, or with `-channel email` to each verified address. It makes no alert, and it works while no server runs, because it sends by itself. If the person has no such account or address, or the provider refuses the message, the command says so and ends with exit code 1.

The table `notification_attempt` has a row for every try to send a message, with `is_test` for a test page. Nobody can change or delete the rows, and nothing removes old ones yet:

```sql
SELECT finished_at, is_test, channel, attempt_number, outcome, error
FROM notification_attempt ORDER BY id DESC LIMIT 20;
```

`accepted` means that the provider took the message, not that somebody has read it.

## Hear of it when paging is down

Without PostgreSQL the server accepts no alerts and pages nobody. Set `EXCUBITOR_BREAK_GLASS_CHAT_ID` to a Telegram chat, and it says so there. This break-glass channel needs only the settings, not the database.

- The message `Paging is down` comes within 90 seconds, after the database could not be used for 60. `Paging works again` follows when it can.
- Each process checks the database every 10 seconds, with a write, so a full disk or a server that only reads is an outage too. The check leaves nothing behind.
- Each process sends its own messages with its host name. With two replicas you get two of each.
- The message comes once for each outage. A process that starts again during one sends it again.
- The bot must be allowed to write to the chat: start a chat with it, or add it to the group. A bot of its own, set with `EXCUBITOR_BREAK_GLASS_BOT_TOKEN`, still works if somebody revokes the token of the other one.
- To test it, stop PostgreSQL for two minutes when nobody depends on the server.
- It does not notice that the server itself is gone, or that Telegram cannot be reached.

If it is not set up, the log says so at the start and every hour, and the metric `excubitor_break_glass_configured` is 0.

## Requests to other machines

The server sends HTTP requests only to services that you configure, such as Telegram. Each connection is checked when it is made, after the name is resolved:

| Address | Reached? |
| --- | --- |
| Public | Yes |
| Private, such as `10.0.0.0/8`, `172.16.0.0/12`, `192.168.0.0/16`, `100.64.0.0/10` or `fc00::/7` | Only if it is in `EXCUBITOR_OUTBOUND_PRIVATE_NETWORKS` |
| The machine itself (loopback), link-local, and the metadata services of clouds | Never. No setting opens them |

- List only the addresses that you need, for example the one of your own server for push messages. A service on the same machine is reached through the private address of the machine, not through `localhost`.
- The server follows no redirect.
- The server ignores `HTTP_PROXY` and `HTTPS_PROXY`, because it could not check where a proxy connects to. It needs a direct way out.
- If an address is blocked, the log says `the address is blocked`, and the message is tried again like after an outage.

The mail server and the database are not covered: only an operator can name them.

## Behind PgBouncer

In transaction mode PgBouncer gives every transaction another connection. Set `EXCUBITOR_DATABASE_POLL_ONLY=true` for `excubitor serve`. The server then keeps no state in a connection:

- The loops look for work once a second and are not woken in between. An alert can reach Telegram up to about 2 seconds later than without PgBouncer.
- The server cannot set its limits for a statement ([below](#connections-to-postgresql)). Set it yourself: `ALTER ROLE excubitor SET statement_timeout = '10s'`.
- For the same reason, set `ALTER ROLE excubitor SET idle_in_transaction_session_timeout = '5s'`. Without it a server that hangs can keep its timers and messages from the other replicas. PgBouncer finds dead servers with its own settings `tcp_keepalive` and `tcp_keepidle`.

`excubitor migrate` needs a direct connection to PostgreSQL. It limits how long it waits for a lock, with a setting that PgBouncer refuses.

## Connections to PostgreSQL

Each role has its own connections and its own limit for a statement, so a slow query of one role cannot hold up another. One process with all roles uses up to 25 connections:

| Role | Connections | Limit for a statement |
| --- | ---: | --- |
| `ingest` | 8 | 5 s |
| `engine` | 6 | 10 s |
| `notifier` | 4 | 5 s |
| `api` | 6 | 10 s |
| `main` | 1 | 4 s |

Every process has the one of `main`. It checks that the database [can be used](#hear-of-it-when-paging-is-down).

A transaction that does nothing for 5 seconds is ended, and a connection whose other side is gone after about 10 seconds. If only a proxy or a pooler still answers for PostgreSQL, a statement ends 5 seconds after its limit. So a replica that hangs or loses its network does not hold up the others. PostgreSQL then logs `terminating connection due to idle-in-transaction timeout`.

Plan for one replica more than you run, because during an upgrade the old and the new one can overlap:

| Replicas | In use, up to | During an upgrade, one replica at a time |
| ---: | ---: | ---: |
| 1 | 25 | 50 |
| 2 | 50 | 75 |
| 3 | 75 | 100 |
| 4 | 100 | 125 |

PostgreSQL allows 100 connections by default and keeps 3 of them for superusers. `excubitor migrate`, backups and your own sessions need some too. So the default is enough for 2 replicas. For more, raise `max_connections` or use PgBouncer. The numbers are a proposal that no benchmark has confirmed ([ADR-0011](adr/0011-listen-notify-pgbouncer-and-connection-budget.md)).

## Start it and send an alert

```sh
export EXCUBITOR_MASTER_KEY=<the output of: excubitor keys new>
excubitor migrate
excubitor serve
```

```sh
curl -i http://localhost:8080/v1/ingest/generic \
  -H "Authorization: Bearer $EXCUBITOR_INGEST_TOKEN" \
  -d '{"title": "Disk is full"}'
```

- `202` means that the alert is committed to the database. It is sent even if the server is killed right after.
- After no answer, or a status that is not listed here, send the alert again.
- `413` means that the payload is larger than the limit, and `400` that its JSON is nested deeper than 100 levels. Nothing is stored then, and sending it again does not help. A request has 5 seconds for its headers and 30 seconds in all; after that the answer is `408`, or none.
- `429` means that the source has sent [too much](#limits-for-alert-sources). Nothing is stored. Send the alert again after the seconds in `Retry-After`.
- `503` means that the server cannot use PostgreSQL, also while it starts. The alert is not stored, or it is not certain that it is. Send it again after 5 seconds. The answer can take 20 seconds if the database does not react at all.
- The same alert again is counted, not sent. An alert is the same if it has the same `fingerprint`, or without one the same `labels`, or without those the same `title`.
- Send `"status": "resolved"` with the same fingerprint, labels or title when the problem is over. That sends a message and closes the alert. If the alert comes back, it is sent again.
- **Without an escalation policy, an alert that is never resolved is sent once and never again.** The source closes it, or a linked user with the button Resolve. The buttons work only while a process with the role `api` runs, because that role reads what people press.
- A payload without a `title` is sent too, with a note that it could not be read. This is so each time.
- `/v1/ingest/alertmanager` and `/v1/ingest/grafana` take the webhooks of Alertmanager and Grafana. One webhook is one alert: a notification group of the tool, which fires as long as one of its members does. Set `EXCUBITOR_INGEST_SOURCE_TYPE` to `alertmanager` or `grafana`, on every replica the same: the token decides how a payload is read, not the path. To read another format as well, create an integration through the REST API. It gets a token of its own.
- A source that cannot send a header can put the token at the end of the URL: `/v1/ingest/generic/<token>`. Prefer the header, because a proxy can write URLs to its log.
- A failed send is repeated after 2 seconds, then after longer waits of up to 5 minutes, or as long as Telegram asks. A page waits 15 seconds at most, and it is given up when it has reached the person on another account. If Telegram answers 400 or 403 (no such chat, bot blocked), the server gives up on that message and logs an error.
- A chat gets one message at a time. In a storm a private chat gets one a second after the first 10, and a group one in 4 seconds after the first 5. The others wait in the database, and pages of an escalation go first.
- After a crash in the middle of a send, the same message can arrive twice ([ADR-0006](adr/0006-notification-delivery-semantics-and-idempotency-key.md)).

## Limits for alert sources

| Limit | Value | Above it |
| --- | --- | --- |
| Requests of one integration | 100 a second for each process, `EXCUBITOR_INGEST_RATE_PER_SECOND` | `429`, reason `integration_rate` |
| Requests without a valid token from one address | 100 a second for each process | `429`, reason `address_rate` |
| Bytes of one integration | 1 GiB on a UTC day for all processes together, `EXCUBITOR_INGEST_DAILY_BYTES` | `429` until midnight UTC, reason `daily_quota` |

- After a quiet time, a source can send as much as in 20 seconds at once. With the default that is 2000 requests.
- **Alertmanager does not try again after a `429`.** It sends the notification again with the next `group_interval`, which is 5 minutes by default. If the log says `alerts refused`, raise the limit or group the alerts of that source.
- **Behind a proxy, set `EXCUBITOR_TRUSTED_PROXIES`.** Without it, all senders have the address of the proxy, and one that guesses tokens can lock out the others. The log then says `requests come through a proxy that is not trusted`, with its address.
- **An integration that has used up its daily bytes pages nobody until midnight UTC.** Before that, at 80%, the log says `the integration has used most of its daily bytes`, and at the end `alerts refused until the next day in UTC`. Raise `EXCUBITOR_INGEST_DAILY_BYTES` and restart to let it send again.
- The daily bytes are about what the alerts take in the table `alert_event`: twice the payload and 1 KiB for each request. A payload of 2 KB counts as about 5 KB, so 1 GiB is enough for about 200,000 of them on a day. For the disk, count with this limit, the number of integrations and the days of `EXCUBITOR_EVENT_RETENTION_DAYS`.
- Processes share the count once a second, so together they can go over the limit by what they receive in about a second. A crash loses the count of the last second, but no alert.
- The metric `excubitor_ingest_rejected_total` counts what was refused, by reason. The log names the integration, once a minute.

## Upgrade

1. Back up the database.
2. Run `excubitor migrate` of the new release. The servers of the old release keep running.
3. Replace the servers, one by one.

`migrate` needs a direct connection to PostgreSQL.

- Two `migrate` commands at the same time are safe. One waits for the other and then finds nothing to do.
- A change that waits longer than 2 seconds for a table gives up, so that alerts do not queue up behind it. The command then ends with an error. What it applied before stays, and you can run it again.
- `serve` does not change the schema. If the schema lacks a change that the server needs, the server ends with `the database schema is too old for this program` and both versions. Run `migrate` then.
- A server keeps running with a newer schema, until a release takes away something that the server uses. From then on, it ends at its next start with `the database schema is too new for this program`. Install the newer release then.

With only one server you can leave out step 2: set `EXCUBITOR_AUTO_MIGRATE=true`, and the server upgrades the schema when it starts. The process must have all roles. If another server is connected to the database, the schema stays as it is, and you have to run `migrate`.

## Restart without a gap

With two servers on one database, one can stop while the other goes on. All roles may run on both. A proxy in front has to send a request again to the other server when one goes away. This is safe, because the server makes one alert group out of an alert that comes twice. With Caddy:

```text
handle /v1/ingest/* {
	reverse_proxy 10.0.0.1:8080 10.0.0.2:8080 {
		lb_try_duration 10s
		fail_duration 5s
		lb_retry_match path /v1/ingest/*
		request_buffers 2MB
	}
}
```

- `lb_try_duration` looks for another server for 10 seconds, and `fail_duration` leaves out one that did not answer.
- `lb_retry_match` also repeats a request that was already on its way. By default, Caddy does this only for `GET`.
- `request_buffers` keeps the body for that. Without it the proxy answers 502. It has to be larger than `EXCUBITOR_INGEST_MAX_BODY_BYTES`.

Then stop one server, start it, wait until [`/readyz`](observability.md) answers with 200, and go on with the other one. A test does this on every change, with 200 requests a second: no request fails, and every alert is one message.

## Stop it

On SIGTERM or Ctrl+C the server takes no new alerts and finishes the requests and sends that have begun. This takes at most 25 seconds. What is not finished by then is left behind: the server logs `server stopped too early` and ends with exit code 1. Give it 30 seconds before you kill it. A second signal ends it at once. Alerts that were answered with `202` are not lost either way.
