#!/bin/sh
# SPDX-License-Identifier: Apache-2.0
#
# Commands of the development environment (docs/development.md):
#   up      build and start everything, and wait until the server is ready
#   sample  send the sample alerts and show the messages that come out
#   logs    follow the log of the server
#   test    run the tests with the database of the environment
#   down    stop everything and keep the data
#   reset   stop everything, delete the data and the secrets
set -eu
cd "$(dirname "$0")"

compose() { docker compose --file compose.yaml --env-file .env "$@"; }

# The argument is the number of random bytes.
secret() { od -An -N"$1" -tx1 /dev/urandom | tr -d ' \n'; }

write_env() {
	if [ -f .env ]; then
		# An environment from before the server needed this key.
		grep -q '^DEV_MASTER_KEY=' .env || printf '\nDEV_MASTER_KEY=%s\n' "$(secret 32)" >>.env
		return
	fi
	# A volume without its password would refuse every connection.
	if docker volume inspect excubitor-dev_postgres >/dev/null 2>&1; then
		echo "dev/.env is missing, but a database of an earlier environment exists." >&2
		echo "Put the file back, or delete that database with: make dev-reset" >&2
		exit 1
	fi
	(
		umask 077
		cat >.env <<-EOF
			# Written by dev/dev.sh for this machine only. Not in git.
			DEV_DATABASE_PASSWORD=$(secret 24)
			DEV_INGEST_TOKEN=$(secret 24)
			DEV_MASTER_KEY=$(secret 32)

			# Change a port here when it is taken.
			DEV_SERVER_PORT=${DEV_SERVER_PORT:-8080}
			DEV_API_PORT=${DEV_API_PORT:-8082}
			DEV_TELEGRAM_PORT=${DEV_TELEGRAM_PORT:-8081}
			DEV_INTERNAL_PORT=${DEV_INTERNAL_PORT:-9464}
			DEV_POSTGRES_PORT=${DEV_POSTGRES_PORT:-5432}

			# To use the real Telegram, set these three.
			#DEV_TELEGRAM_API_URL=https://api.telegram.org
			#DEV_TELEGRAM_BOT_TOKEN=
			#DEV_TELEGRAM_CHAT_ID=
		EOF
	)
	echo "Wrote dev/.env with new secrets."
}

load_env() {
	if [ ! -f .env ]; then
		echo "The environment is not set up. Run: make dev-up" >&2
		exit 1
	fi
	# shellcheck source=/dev/null
	. ./.env
}

up() {
	write_env
	load_env
	compose up --build --detach
	tries=0
	until curl --silent --fail --output /dev/null "http://127.0.0.1:$DEV_INTERNAL_PORT/readyz"; do
		tries=$((tries + 1))
		if [ "$tries" -ge 60 ]; then
			echo "The server is not ready after a minute. Its log:" >&2
			compose logs --tail 20 migrate server >&2
			exit 1
		fi
		sleep 1
	done
	echo "Ready. The server is at http://127.0.0.1:$DEV_SERVER_PORT. Try: make dev-sample"
}

sent() {
	curl --silent --show-error --fail "http://127.0.0.1:$DEV_TELEGRAM_PORT/_control/requests"
}

sample() {
	load_env
	curl --silent --show-error --fail --request DELETE "http://127.0.0.1:$DEV_TELEGRAM_PORT/_control/requests"
	count=0
	for file in samples/*.json; do
		# The token comes from a file descriptor, so that no process list shows it.
		curl --silent --show-error --fail --output /dev/null --data-binary "@$file" --config - \
			"http://127.0.0.1:$DEV_SERVER_PORT/v1/ingest/generic" <<-EOF
				header = "Authorization: Bearer $DEV_INGEST_TOKEN"
			EOF
		echo "sent $file"
		count=$((count + 1))
	done
	if [ -n "${DEV_TELEGRAM_API_URL:-}" ]; then
		echo "$count alerts accepted. Look into your Telegram chat."
		return
	fi
	tries=0
	until [ "$(sent | grep -o '"method":' | wc -l)" -ge "$count" ]; do
		tries=$((tries + 1))
		if [ "$tries" -ge 20 ]; then
			echo "Fewer than $count messages arrived. See: make dev-logs" >&2
			exit 1
		fi
		sleep 1
	done
	echo "$count messages arrived at the fake Telegram:"
	sent
	echo
}

run_tests() {
	load_env
	EXCUBITOR_TEST_DATABASE_URL="postgres://excubitor:$DEV_DATABASE_PASSWORD@127.0.0.1:$DEV_POSTGRES_PORT/excubitor?sslmode=disable" \
		make -C .. test
}

reset() {
	# Compose wants the variables even to delete.
	DEV_DATABASE_PASSWORD=unused DEV_INGEST_TOKEN=unused DEV_MASTER_KEY=unused \
		docker compose --file compose.yaml down --volumes --remove-orphans
	rm -f .env
}

case "${1:-}" in
up) up ;;
sample) sample ;;
logs) load_env && compose logs --follow server ;;
test) run_tests ;;
down) load_env && compose down ;;
reset) reset ;;
*)
	sed -n 's/^#   //p' "$0" >&2
	exit 2
	;;
esac
