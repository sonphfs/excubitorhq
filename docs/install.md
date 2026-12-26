# Install Excubitor

This page goes from an empty directory, or a fresh Linux machine, to a test alert in Telegram. There are two ways:

| | [Docker Compose](#install-with-docker-compose) | [Binary with systemd](#install-the-binary-with-systemd) |
| --- | --- | --- |
| You bring | Docker Engine 25 or later, with Compose | Linux with systemd, and PostgreSQL 16 or later |
| You get | Server and database in containers, set up by one command | A service that uses your database |

Both run one server, on amd64 or arm64. For two servers and a database with a standby, see [Run Excubitor with high availability](ha.md). The server needs little: the setup allows it 512 MB of memory, and PostgreSQL 1 GB with Compose. These numbers are a proposal that no load test has confirmed.

> **There is no release yet.** The commands below name version 0.2.0, the first one that is planned to have an image. Until then, build the image yourself: run `make image` in a clone of this repository (needs Go and Docker), use `excubitor:local` as the image in the commands, and add `-image excubitor:local` after `init`. `make build` gives you the binary `bin/excubitor`.
>
> Excubitor is an early version: do not use it as your only paging tool.

## Before you start: a Telegram bot

1. In Telegram, write to [@BotFather](https://core.telegram.org/bots#how-do-i-create-a-bot) and send `/newbot`. It answers with the token of the bot, such as `123456:ABC...`. Use a bot of its own for each installation.
2. Decide which chat gets the alerts. For a group, add the bot to it. For yourself, open the bot and press Start, because a bot cannot write first.
3. Find the ID of the chat. Send a message to the bot, or one that starts with `/` to the group. Then open `https://api.telegram.org/bot<token>/getUpdates` in a browser and read the number at `"chat":{"id":`. The ID of a group is negative. Do this before the server runs, because afterwards the server takes these messages.

## Install with Docker Compose

**1. Write the files.** In an empty directory:

```sh
docker run --rm --user "$(id -u):$(id -g)" --volume "$PWD:/work" \
  ghcr.io/sonphfs/excubitorhq:v0.2.0 init
```

You now have two files. `init` never changes one that exists.

| File | Content |
| --- | --- |
| `.env` | The master key, the token for alert sources and the password of the database, all new and random, and your settings. Only you can read it. Never put it into git |
| `compose.yaml` | The containers, with the version of the image you ran. It has no secret |

To check the signature of the image first, see [Verify the image](verify-release.md#verify-the-image).

**2. Fill in the two Telegram lines** at `EXCUBITOR_TELEGRAM_BOT_TOKEN` and `EXCUBITOR_TELEGRAM_CHAT_ID` in `.env`.

**3. Keep a copy of the line `EXCUBITOR_MASTER_KEY`** in your password manager. Without it, nobody can read the secrets in the database, not even from a backup.

**4. Start.**

```sh
docker compose up --detach --wait
```

The command ends when the server is ready. Go on with the [test alert](#send-a-test-alert).

What the containers may do: they run without root rights and Linux capabilities, on a read-only file system. The database has no published port and sits in a network that only the server shares. The server is published at `127.0.0.1:8080` for alert sources and `127.0.0.1:8082` for the API, so only this machine reaches it until you [put a proxy in front](#let-other-machines-reach-it).

## Install the binary with systemd

**1. Get the binary.** Download `excubitor_0.2.0_linux_amd64.tar.gz`, or `arm64`, from the [releases](https://github.com/sonphfs/excubitorhq/releases) and [verify it](verify-release.md). Then:

```sh
tar -xzf excubitor_0.2.0_linux_amd64.tar.gz
sudo install -m 755 excubitor /usr/local/bin/excubitor
sudo install -m 644 deploy/systemd/excubitor.service /etc/systemd/system/excubitor.service
```

**2. Create the database.** This is for a PostgreSQL on the same machine. Keep the shell open, because step 3 uses the password.

```sh
password=$(openssl rand -hex 32)
sudo -u postgres psql --set ON_ERROR_STOP=1 <<END
CREATE ROLE excubitor LOGIN PASSWORD '$password';
CREATE DATABASE excubitor OWNER excubitor;
END
```

**3. Write the settings.** Fill in the two Telegram values.

```sh
sudo install -d -m 700 /etc/excubitor
sudo sh -c 'umask 077; cat >/etc/excubitor/excubitor.env' <<END
EXCUBITOR_DATABASE_URL=postgres://excubitor:$password@127.0.0.1:5432/excubitor?sslmode=disable
EXCUBITOR_MASTER_KEY=$(excubitor keys new)
EXCUBITOR_INGEST_TOKEN=$(openssl rand -hex 32)
EXCUBITOR_TELEGRAM_BOT_TOKEN=
EXCUBITOR_TELEGRAM_CHAT_ID=
END
sudoedit /etc/excubitor/excubitor.env
```

Only root can read the file, and systemd hands the values to the server. Keep a copy of the line `EXCUBITOR_MASTER_KEY` in your password manager: without it, nobody can read the secrets in the database. If the database is on another machine, use `sslmode=verify-full`.

**4. Create the tables and start.** `systemd-run` gives a single command the same settings as the service:

```sh
sudo systemd-run --pipe --wait --property DynamicUser=yes \
  --property EnvironmentFile=/etc/excubitor/excubitor.env \
  /usr/local/bin/excubitor migrate
sudo systemctl daemon-reload
sudo systemctl enable --now excubitor
excubitor healthcheck
```

`ok` means that the server is ready, which takes a few seconds. If it stays away, `journalctl --unit excubitor` says why. When a setting is missing or wrong, the service stops and does not try again: correct the file and run `sudo systemctl restart excubitor`.

The unit runs the server as a user without rights that exists only while the service runs, and closes the rest of the system to it.

## Send a test alert

With Compose, from the directory of the installation:

```sh
token=$(sed -n 's/^EXCUBITOR_INGEST_TOKEN=//p' .env)
```

With systemd:

```sh
token=$(sudo sed -n 's/^EXCUBITOR_INGEST_TOKEN=//p' /etc/excubitor/excubitor.env)
```

Then:

```sh
curl -i http://127.0.0.1:8080/v1/ingest/generic \
  -H "Authorization: Bearer $token" \
  -d '{"title": "Test alert", "labels": {"purpose": "test"}}'
```

The answer is `202`, and the message arrives in your chat within a few seconds. Close the alert again:

```sh
curl -i http://127.0.0.1:8080/v1/ingest/generic \
  -H "Authorization: Bearer $token" \
  -d '{"title": "Test alert", "labels": {"purpose": "test"}, "status": "resolved"}'
```

If no message arrives:

| What you see | Reason |
| --- | --- |
| `401` | The token is wrong |
| `202`, and `chat not found` or `Forbidden` in the log | The chat ID is wrong, or the bot is not in the group, or you have not pressed Start |
| `202`, and `Unauthorized` or `Not Found` in the log | The token of the bot is wrong |
| `Conflict` in the log | Another program uses the same bot |

The log is in `docker compose logs server` or `journalctl --unit excubitor`.

## Create the first admin

There is no default password. The command makes one up and prints it once:

```sh
docker compose exec server excubitor admin create -email ann@example.com -name "Ann Lee" -time-zone Europe/Berlin
```

With systemd, use `sudo systemd-run --pipe --wait --property DynamicUser=yes --property EnvironmentFile=/etc/excubitor/excubitor.env /usr/local/bin/excubitor admin create ...`.

[Run the server](running.md#the-first-admin) shows how to sign in to the API, and how people link their Telegram accounts so that they can be paged.

## Configuration

Settings are environment variables: lines in `.env` with Compose, lines in `/etc/excubitor/excubitor.env` with systemd. The table of all of them is in [Run the server](running.md#settings). After a change, run `docker compose up --detach --wait`, or `sudo systemctl restart excubitor`.

- In `.env`, put a value that has a `$` or a `#` into single quotes.
- With Compose, `compose.yaml` sets the address of the database and the addresses inside the container. Change where this machine listens with `PUBLISH_INGEST` and `PUBLISH_API`.
- Set `EXCUBITOR_BREAK_GLASS_CHAT_ID` too, for example to the same chat. It hears of it [when paging is down](running.md#hear-of-it-when-paging-is-down) because the database is.
- `POSTGRES_PASSWORD` counts only when the database is created. Changing the line later locks the server out.

## Let other machines reach it

The server speaks plain HTTP, and its requests carry tokens. Put a proxy with TLS in front of it. The paths under `/v1/ingest/` go to port 8080 and all others to port 8082. With [Caddy](https://caddyserver.com/), which gets the certificate by itself, this is the whole `Caddyfile`:

```text
oncall.example.com {
	handle /v1/ingest/* {
		reverse_proxy 127.0.0.1:8080
	}
	handle {
		reverse_proxy 127.0.0.1:8082
	}
}
```

Then tell the server to believe the address of the sender that the proxy reports. Otherwise all senders share one [limit](running.md#limits-for-alert-sources):

- With systemd: `EXCUBITOR_TRUSTED_PROXIES=127.0.0.1`
- With Compose, where the proxy on this machine seems to come from the Docker network: `EXCUBITOR_TRUSTED_PROXIES=172.16.0.0/12`. If the log still says `a proxy that is not trusted`, use the address that it names.

The port 9464 for metrics and health has no password. Do not publish it.

## Back up

Back up the database, and keep the master key somewhere else:

```sh
docker compose exec -T postgres pg_dump --username=excubitor --format=custom excubitor >excubitor.dump
```

To restore the backup, with the `.env` of that installation. **This deletes what the database holds now:**

```sh
docker compose stop server
docker compose exec -T postgres psql --username=excubitor --dbname=postgres \
  --command='DROP DATABASE excubitor' --command='CREATE DATABASE excubitor'
docker compose exec -T postgres pg_restore --username=excubitor --dbname=excubitor <excubitor.dump
docker compose up --detach --wait
```

With systemd, back up with `sudo -u postgres pg_dump --format=custom excubitor >excubitor.dump`, and restore the same way with the service stopped.

## Upgrade

Before v0.3.0 every release may break something. Read its notes and [back up](#back-up) first. Going back to an older version means restoring the backup.

- **Compose:** in `compose.yaml`, change the version in the line `image:` of the service `migrate`, which the service `server` shares, and run `docker compose up --detach --wait`. This also upgrades the tables. To get the `compose.yaml` of the new version, rename yours, run `init` with the new image, and compare the two.
- **systemd:** install the new binary over the old one, run `migrate` as above, then `sudo systemctl restart excubitor`.

[Run the server](running.md#upgrade) explains what the server does when the tables and the program do not fit together.

A new major version of PostgreSQL cannot read the data of the old one. Move the data with `pg_dump` and `pg_restore`.

### Let Renovate propose the upgrades

There is no tag `latest`: an installation names its version ([reason](versioning.md#image-tags)). If the directory is in a git repository, [Renovate](https://docs.renovatebot.com/) can open a pull request for each new version. Commit `compose.yaml`, put `.env` into `.gitignore`, and add this `renovate.json`:

```json
{
  "$schema": "https://docs.renovatebot.com/renovate-schema.json",
  "extends": ["config:recommended", "docker:pinDigests"],
  "packageRules": [
    {
      "matchPackageNames": ["ghcr.io/sonphfs/excubitorhq"],
      "automerge": false
    },
    {
      "matchPackageNames": ["postgres"],
      "matchUpdateTypes": ["major"],
      "enabled": false
    }
  ]
}
```

- `docker:pinDigests` adds the digest to the version, so that you run exactly the image whose signature you [checked](verify-release.md#verify-the-image). The PostgreSQL image is pinned from the start.
- Merging a pull request changes only the file. Run `docker compose up --detach --wait` on the machine, or let your deployment do it.

## Remove it

`docker compose down` stops everything and keeps the data. `docker compose down --volumes` also deletes the database for good.
