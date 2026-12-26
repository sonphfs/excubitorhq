#!/bin/sh
# SPDX-License-Identifier: Apache-2.0
#
# The end-to-end tests (docs/testing.md). SUITE chooses one: "smoke", "replicas"
# with two servers, "faults" with a database and a provider that fail, or "ha"
# with the reference deployment of docs/ha.md. The make targets "smoke",
# "replicas", "faults" and "ha" build the images and run it:
#   run     install like a user, test the installation and delete it
#   up      only install and start it
#   test    only test it; needs a new installation
#   down    delete it with its data
#
# It has a project name and secrets of its own, and Docker picks free ports,
# so it touches no other installation on this machine.
set -eu
here=$(cd "$(dirname "$0")" && pwd)
root=$(dirname "$(dirname "$here")")
suite=${SUITE:-smoke}
directory=$root/bin/$suite
services=server
[ "$suite" = smoke ] || services="server proxy"
image=${IMAGE:-excubitor:local}
overlay=$here/$suite.yaml
case $suite in
ha) overlay=$directory/ha/compose.ha.yaml ;;
faults) overlay=$here/replicas.yaml:$here/faults.yaml ;;
esac

export FAKE_TELEGRAM_IMAGE="${FAKE_TELEGRAM_IMAGE:-excubitor-fake-telegram:local}"
export COMPOSE_PROJECT_NAME="${COMPOSE_PROJECT_NAME:-excubitor-$suite}"
export COMPOSE_FILE="$directory/compose.yaml:$overlay:$root/tools/compose/fake-telegram.yaml"
export PUBLISH_INGEST=127.0.0.1:0 PUBLISH_API=127.0.0.1:0 PUBLISH_FAKE_TELEGRAM=0

up() {
	mkdir -p "$directory"
	docker run --rm --user "$(id -u):$(id -g)" --volume "$directory:/work" \
		--env EXCUBITOR_TELEGRAM_BOT_TOKEN=1:made-up --env EXCUBITOR_TELEGRAM_CHAT_ID=42 "$image" init -image "$image"
	if [ "$suite" = ha ]; then # as docs/ha.md tells
		cp -R "$root/deploy/ha" "$directory/ha"
		printf 'PATRONI_%s_PASSWORD=made-up\n' SUPERUSER REPLICATION >> "$directory/.env"
		docker compose build --quiet
	fi
	docker compose up --detach --wait --wait-timeout 180 $services
}

run_test() {
	(cd "$here" && EXCUBITOR_SMOKE="$suite" ${GO:-go} test -count=1 -v -timeout 15m .) && return
	echo "The log of the installation:" >&2
	docker compose logs --no-color --tail 200 >&2
	return 1
}

down() {
	[ ! -f "$directory/compose.yaml" ] || docker compose down --volumes --remove-orphans
	rm -rf "$directory"
}

case "${1:-}" in
run)
	trap down EXIT
	up
	run_test
	;;
up) up ;;
test) run_test ;;
down) down ;;
*)
	sed -n 's/^#   //p' "$0" >&2
	exit 2
	;;
esac
