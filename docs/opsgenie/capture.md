# Saving an Opsgenie account to disk

`excubitor opsgenie capture` saves the configuration and the on-call history of an Opsgenie account to a directory on your machine, as unmodified API responses. It needs no server and no database.

> **Status: experimental, not released.** The code is tested against a fake server only. It has not been run on a real Opsgenie account (EXC-057). The first release that contains it is planned as v0.1.0 ([ROADMAP.md](../../ROADMAP.md)).

**What it does not do.** It only saves data. [convert.md](convert.md) describes the step that turns it into neutral JSON; nothing can import the result yet. It does not save alerts, incidents, notification rules, forwarding rules, team routing rules, services, heartbeats, maintenance windows or policies.

## Before you start

1. **Create an API key for this purpose.** Prefer a key that can read the configuration and nothing else, and delete it after the capture. The tool only sends `GET` requests, whatever the key allows.
2. **Choose a private place for the result.** The capture holds names, email addresses and phone numbers, and may hold secrets of your integrations. Do not commit it, upload it or attach it to an issue.

## Run it

Build the binary with `make build`, which needs Go. Then put the key in the environment variable `OPSGENIE_API_KEY`. In a POSIX shell this reads it without showing it or storing it in the history:

```bash
printf 'API key: '; stty -echo; read -r OPSGENIE_API_KEY; stty echo; export OPSGENIE_API_KEY
```

```bash
./bin/excubitor opsgenie capture -out opsgenie-capture
```

| Flag | Default | Meaning |
| --- | --- | --- |
| `-out` | none, required | The directory to create. It must not exist |
| `-region` | `us` | `us` for `api.opsgenie.com`, `eu` for `api.eu.opsgenie.com` |
| `-history-months` | `12` | Months of on-call history to save, from 0 to 60. How far back the API answers is not documented |

There is no flag for the key, because a flag would show up in the shell history and the process list. There is no flag that turns off certificate checks.

## What you get

| Path | Content |
| --- | --- |
| `manifest.json` | Every file with its request, time and SHA-256, and every request that failed |
| `users/`, `teams/`, `schedules/`, `escalations/`, `integrations/` | The list responses (`list.json`, or `list-0001.json` and so on for users) and one file per object |
| `overrides/` | One file per schedule |
| `history/<schedule>/` | One timeline per calendar month, including the current month and the next one |

A file is named after the identifier of the object. An identifier with unusual characters is replaced by its hash; `manifest.json` gives the original.

## Check the result

| Exit code | Meaning |
| --- | --- |
| 0 | Every request succeeded; `complete` in `manifest.json` is `true` |
| 1 | Something is missing. What was saved is kept, and `failures` in `manifest.json` lists the rest |
| 2 | The command line is wrong or the key is not set |

A request that is throttled, that fails with a server error or that loses the connection is sent again, up to 8 times. An object the key may not read is recorded as a failure and the capture goes on. A rejected key stops it.

To try again, name a new directory: the tool never writes into an existing one.

## Limits

- **Proxies are ignored.** The tool connects to the Opsgenie API directly and does not read `HTTPS_PROXY`.
- **File permissions on Windows.** On Linux and macOS only the owner can read the files. On Windows the files inherit the permissions of the parent directory, so choose a private one.

The threats considered and the control for each are in [export-threat-model.md](export-threat-model.md).
