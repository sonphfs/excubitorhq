#!/bin/sh
# SPDX-License-Identifier: Apache-2.0
#
# Checks an image of the server (backlog task EXC-250): the user is not root,
# there is no shell, the licenses are inside, and the health check runs with
# what is in the image. Usage: check.sh IMAGE
set -eu
image=$1
name="excubitor-image-check-$$"

fail() {
	echo "$image: $1" >&2
	exit 1
}

user=$(docker image inspect --format '{{.Config.User}}' "$image")
case $user in
0 | 0:* | *:0 | '' | *[!0-9:]*) fail "the user is \"$user\", not a number other than 0" ;;
esac

docker run --rm "$image" version
for shell in /bin/sh /bin/bash /busybox/sh; do
	if docker run --rm --entrypoint "$shell" "$image" -c true 2>/dev/null; then
		fail "it has the shell $shell"
	fi
done

trap 'docker rm --force "$name" >/dev/null 2>&1' EXIT
# Nothing listens at the address of the database: the server is alive and not
# ready.
docker run --detach --name "$name" --read-only --cap-drop ALL --memory 256m \
	--health-interval 1s --health-start-period 1ms --health-retries 1 \
	--env EXCUBITOR_DATABASE_URL=postgres://nobody@127.0.0.1:1/none \
	--env EXCUBITOR_MASTER_KEY="$(printf %064d 1)" \
	--env EXCUBITOR_INGEST_TOKEN=a-made-up-token-of-32-characters \
	--env EXCUBITOR_TELEGRAM_BOT_TOKEN=1:made-up --env EXCUBITOR_TELEGRAM_CHAT_ID=42 \
	"$image" >/dev/null
docker cp "$name:/usr/share/doc/excubitor/THIRD_PARTY_LICENSES" - >/dev/null || fail "it has no license texts"

tries=0
until docker exec "$name" excubitor healthcheck -live 2>/dev/null; do
	tries=$((tries + 1))
	if [ "$tries" -ge 20 ]; then
		docker logs "$name" >&2
		fail "the server does not answer"
	fi
	sleep 1
done
tries=0
until [ "$(docker inspect --format '{{.State.Health.Status}}' "$name")" = unhealthy ]; do
	tries=$((tries + 1))
	[ "$tries" -lt 20 ] || fail "the health check does not notice that the database is away"
	sleep 1
done
docker inspect --format '{{(index .State.Health.Log 0).Output}}' "$name" | grep "answers 503" ||
	fail "the health check fails for another reason than the state of the server"
echo "$image: user $user, no shell, health check works"
