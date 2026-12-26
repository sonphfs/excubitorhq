#!/bin/sh
# SPDX-License-Identifier: Apache-2.0
#
# Installs the server the way a user does (backlog tasks EXC-254 and EXC-255):
# "init" from the image into an empty directory, then "docker compose up", then
# an alert that has to reach the fake Telegram. Checks what the containers may
# do. Deletes everything at the end.
#   test.sh IMAGE FAKE_TELEGRAM_IMAGE
# Ports and the project name can be changed in the environment.
set -eu
image=$1
export FAKE_TELEGRAM_IMAGE=$2
here=$(cd "$(dirname "$0")" && pwd)
export COMPOSE_PROJECT_NAME="${COMPOSE_PROJECT_NAME:-excubitor-install-test}"
export PUBLISH_INGEST="${PUBLISH_INGEST:-127.0.0.1:18080}"
export PUBLISH_API="${PUBLISH_API:-127.0.0.1:18082}"
export PUBLISH_FAKE_TELEGRAM="${PUBLISH_FAKE_TELEGRAM:-18081}"
telegram="http://127.0.0.1:$PUBLISH_FAKE_TELEGRAM/_control/requests"

directory=$(mktemp -d)
cd "$directory"
compose() { docker compose --file compose.yaml --file "$here/fake-telegram.yaml" "$@"; }
finish() {
	code=$?
	if [ "$code" -ne 0 ]; then
		compose ps --all || true
		compose logs --tail 30 || true
	fi
	compose down --volumes --timeout 5 >/dev/null 2>&1 || true
	rm -rf "$directory"
	exit "$code"
}
trap finish EXIT
fail() {
	echo "FAILED: $1" >&2
	exit 1
}

init() { docker run --rm --user "$(id -u):$(id -g)" --volume "$directory:/work" "$@"; }

init "$image" init -image "$image"
[ "$(find . -name .env -perm 600)" = ./.env ] || fail "others can read .env"
if compose config --quiet 2>message; then
	fail "Compose accepts an .env without a Telegram bot"
fi
# Before version 5, Compose names only one of the missing settings, any of them.
grep -E "EXCUBITOR_TELEGRAM_(BOT_TOKEN|CHAT_ID)" message || fail "the message does not name a missing setting: $(cat message)"
mv .env aside
if compose config --quiet 2>message; then
	fail "Compose accepts an installation without secrets"
fi
rm message aside compose.yaml

EXCUBITOR_TELEGRAM_BOT_TOKEN=1:made-up EXCUBITOR_TELEGRAM_CHAT_ID=42 \
	init --env EXCUBITOR_TELEGRAM_BOT_TOKEN --env EXCUBITOR_TELEGRAM_CHAT_ID "$image" init -image "$image"
cp .env before
init "$image" init -image "$image"
cmp before .env || fail "a second init changed the secrets"

compose up --detach --wait --wait-timeout 90
for service in postgres server; do
	container=$(compose ps --quiet "$service")
	[ "$(docker inspect --format '{{.State.Health.Status}}' "$container")" = healthy ] || fail "$service is not healthy"
	[ "$(docker inspect --format '{{.HostConfig.Memory}}' "$container")" -gt 0 ] || fail "$service has no memory limit"
done

# Only these three belong to an installation.
for service in postgres migrate server; do
	container=$(compose ps --all --quiet "$service")
	allowed=$(docker inspect --format \
		'{{.HostConfig.ReadonlyRootfs}} {{.HostConfig.CapDrop}} {{.HostConfig.CapAdd}} {{.HostConfig.SecurityOpt}} {{.HostConfig.Privileged}}' "$container")
	[ "$allowed" = "true [ALL] [] [no-new-privileges:true] false" ] || fail "$service is not hardened: $allowed"
	case $(docker inspect --format '{{.Config.User}}' "$container") in
	'' | 0 | 0:* | root*) fail "$service runs as root" ;;
	esac
done
[ -z "$(docker port "$(compose ps --quiet postgres)")" ] || fail "the database has a published port"
if compose exec -T postgres psql --no-password --host=postgres --username=excubitor --command='SELECT 1' >/dev/null 2>&1; then
	fail "the database lets anybody in without a password"
fi

compose exec -T server excubitor admin create -email ann@example.com -name Ann >/dev/null
token=$(sed -n 's/^EXCUBITOR_INGEST_TOKEN=//p' .env)
curl --silent --show-error --fail --output /dev/null --data '{"title": "Test alert"}' --config - \
	"http://$PUBLISH_INGEST/v1/ingest/generic" <<-END
		header = "Authorization: Bearer $token"
	END
tries=0
until curl --silent --fail "$telegram" | grep -q "Test alert"; do
	tries=$((tries + 1))
	[ "$tries" -lt 20 ] || fail "the alert did not reach the fake Telegram"
	sleep 0.5
done

# The database, the key and the password have to fit after a restart.
compose down --timeout 35 >/dev/null 2>&1
compose up --detach --wait --wait-timeout 90 >/dev/null 2>&1 || fail "the installation does not start again"
echo "init, up, a test alert and a restart work with $image"
