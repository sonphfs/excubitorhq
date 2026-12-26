# Set up a development environment

You get a running server with a database and a fake Telegram, and send it a few alerts. It should take less than 10 minutes. If it takes longer, or a step fails, please open an issue: that is a bug in this page.

## What you need

- [Docker](https://docs.docker.com/get-started/get-docker/) with Compose v2 or later, and about 2 GB of free space for it.
- `git`, `make` and `curl`.

Go is not needed to run the server, only to work on it.

## Run it

```sh
git clone https://github.com/sonphfs/excubitorhq.git
cd excubitorhq
make dev-up
make dev-sample
```

`make dev-up` builds the images, writes `dev/.env` with random secrets, creates the database and waits until the server is ready. `make dev-sample` sends the alerts in `dev/samples` and prints the messages that arrive at the fake Telegram. One of the alerts has no title on purpose, to show what the server makes of it.

| Address | What is there |
| --- | --- |
| `http://127.0.0.1:8080` | The server. [running.md](running.md) shows a request; the token is `DEV_INGEST_TOKEN` in `dev/.env` |
| `http://127.0.0.1:8082` | The REST API. [running.md](running.md#the-first-admin) shows how to create an admin and sign in |
| `http://127.0.0.1:9464` | `/healthz`, `/readyz`, `/metrics` |
| `http://127.0.0.1:8081/_control/requests` | The messages that arrived. [testing.md](testing.md) lists what else the fake Telegram can do, such as fail |
| `127.0.0.1:5432` | PostgreSQL 16, user and database `excubitor`, password `DEV_DATABASE_PASSWORD` in `dev/.env` |

Only your own machine can reach these ports.

## Work on it

| Command | Effect |
| --- | --- |
| `make dev-up` | Builds your changes, applies new migrations and restarts the server |
| `make dev-logs` | Follows the log of the server |
| `make dev-test` | Runs all tests, with the database of the environment. Needs Go |
| `make dev-down` | Stops everything and keeps the data |
| `make dev-reset` | Stops everything, and deletes the data and `dev/.env` |
| `make image` | Builds the image for users as `excubitor:local`, from the `Dockerfile` in the root. Needs Go. `make image-check` then tests it. The environment above uses `dev/Dockerfile` instead |

To work on the code, install the Go version of the `toolchain` line in `go.mod`, or any newer Go from 1.26 on, which fetches that version by itself. Then run once:

```sh
git config core.hooksPath .githooks
```

Next, read [CONTRIBUTING.md](../CONTRIBUTING.md) for the checks and the commit format, [ADR-0015](adr/0015-package-structure-and-dependency-rules.md) for what belongs in which package, [store.md](store.md) for queries and [testing.md](testing.md) for tests.

| Directory | Content |
| --- | --- |
| `cmd/excubitor` | The binary and its subcommands |
| `internal/app` | The roles of the server: `ingest`, `engine`, `notifier` |
| `internal/httpapi`, `internal/auth` | The role `api`: REST API, sign-in and permissions |
| `internal/store` | Queries on business data |
| `internal/notify` | Notification channels |
| `internal/platform` | Database, queue, logs and metrics |
| `migrations` | The database schema |
| `tools/check` | The checks behind `make check` and `make deps-check` |
| `dev` | This environment |

## Use the real Telegram

Set the three `DEV_TELEGRAM_…` lines at the end of `dev/.env` and run `make dev-up`. Create the bot with [@BotFather](https://core.telegram.org/bots#how-do-i-create-a-bot), and write to it once, because a bot cannot start a chat.

## When something fails

| Message | What to do |
| --- | --- |
| `port is already allocated`, `address already in use` | Another program uses the port. Change it in `dev/.env` and run `make dev-up` again |
| `dev/.env is missing, but a database … exists` | Put the file back, or run `make dev-reset` to start over |
| `No space left on device` in the log of `postgres` | The disk of Docker is full. `docker system df` shows what uses it |
| `The server is not ready after a minute` | The log is printed below it |
