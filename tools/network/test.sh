#!/bin/sh
# SPDX-License-Identifier: Apache-2.0
#
# Proves that the server sends nothing that nobody has configured (requirement
# N22, backlog task EXC-333). It runs in a network of its own that leads
# nowhere, and strace lists every address that it tries to reach, also those
# that a filter would have to let through first.
#
#   1. Without any provider, it may reach nothing at all.
#   2. With Telegram configured, it may reach that address and no other.
#   3. With the default address of Telegram, the attempt has to be found:
#      otherwise this test could not find anything.
#
#   test.sh EXCUBITOR_BINARY FAKE_TELEGRAM_BINARY [SECONDS]
# Needs Linux, root, strace, iproute2 and curl, and a PostgreSQL that runs and
# lets the user postgres in through its socket. It leaves nothing behind.
# Requirement N22 (network test).
set -eu
[ -n "${EXCUBITOR_NETWORK_TEST:-}" ] || EXCUBITOR_NETWORK_TEST=1 exec unshare --net "$0" "$@"

seconds=${3:-60}
socket=${PGHOST:-/var/run/postgresql}
database=excubitor_network_test
fake=10.77.0.1 # a private address of this network only
directory=$(mktemp -d)
install -m 755 "$1" "$directory/excubitor"
install -m 755 "$2" "$directory/fake-telegram"
install -d -m 777 "$directory/traces"
chmod 755 "$directory"
cd "$directory"

as_postgres() { runuser -u postgres -- "$@"; }
finish() {
	code=$?
	pkill -KILL -f "^$directory/" || true
	wait
	as_postgres dropdb --if-exists --force "$database" || true
	[ "$code" -eq 0 ] || tail -n 30 ./*.log >&2 || true
	rm -rf "$directory"
	exit "$code"
}
trap finish EXIT
fail() {
	echo "FAILED: $1" >&2
	exit 1
}

# The default route leads into an interface that drops everything.
ip link set lo up
ip link add nowhere type dummy
ip address add "$fake/24" dev nowhere
ip link set nowhere up
ip route add default dev nowhere

# traced NAME COMMAND...: writes what the command tries to reach to traces/NAME.
traced() {
	name=$1
	shift
	as_postgres env EXCUBITOR_DATABASE_URL="postgres:///$database?user=postgres&host=$socket" \
		EXCUBITOR_MASTER_KEY="$key" "$@"
}
trace() { echo "strace --follow-forks --quiet=all --signal=none --trace=connect,sendto,sendmsg,sendmmsg --output=traces/$1"; }
# reached NAME: the internet addresses in a trace, one per line.
reached() { grep -ohE 'sin6?_port=.*(inet_addr|inet_pton)\([^)]*\)' "traces/$1" | sort | uniq -c || true; }
silent() { [ -z "$(reached "$1")" ] || fail "$1 tried to reach: $(reached "$1")"; }
ready() {
	tries=0
	until ./excubitor healthcheck 2>/dev/null; do
		tries=$((tries + 1))
		[ "$tries" -lt 60 ] || fail "the server is not ready"
		sleep 0.5
	done
}
# Ends the server itself. strace, which watches it, ends with it.
stop() {
	pkill -TERM -f "^$directory/excubitor serve"
	wait "$server" || true
}

key=$(./excubitor keys new)
token=$(./excubitor keys new) # any 64 characters
as_postgres createdb "$database"
# shellcheck disable=SC2046 # the words of the command
{
	traced setup $(trace version) "$directory/excubitor" version >/dev/null
	traced setup $(trace migrate) "$directory/excubitor" migrate >migrate.log 2>&1
	traced setup $(trace admin) "$directory/excubitor" admin create -email ann@example.com -name Ann >/dev/null
}
for name in version migrate admin; do silent "$name"; done

# 1. The roles that start without a provider.
# shellcheck disable=SC2046
traced plain env EXCUBITOR_INGEST_TOKEN="$token" $(trace plain) "$directory/excubitor" serve -roles ingest,api >plain.log 2>&1 &
server=$!
ready
sleep $((seconds / 4))
stop
silent plain

# 2. Everything, with an alert that has to reach the fake Telegram.
"$directory/fake-telegram" -listen "$fake:8081" >telegram.log 2>&1 &
# shellcheck disable=SC2046
traced complete env EXCUBITOR_INGEST_TOKEN="$token" EXCUBITOR_TELEGRAM_BOT_TOKEN=1:made-up EXCUBITOR_TELEGRAM_CHAT_ID=42 \
	EXCUBITOR_TELEGRAM_API_URL="http://$fake:8081" EXCUBITOR_OUTBOUND_PRIVATE_NETWORKS="$fake" \
	$(trace complete) "$directory/excubitor" serve >complete.log 2>&1 &
server=$!
ready
curl --silent --show-error --fail --output /dev/null --data '{"title": "Test alert"}' \
	--header "Authorization: Bearer $token" http://127.0.0.1:8080/v1/ingest/generic
sleep "$seconds"
curl --silent --fail "http://$fake:8081/_control/requests" | grep -q "Test alert" || fail "the alert did not reach the fake Telegram"
stop
others=$(reached complete | grep -vF "sin_port=htons(8081), sin_addr=inet_addr(\"$fake\")" || true)
[ -z "$others" ] || fail "the server tried to reach more than Telegram: $others"

# 3. The same with the real address, which this network does not reach.
# shellcheck disable=SC2046
traced control env EXCUBITOR_INGEST_TOKEN="$token" EXCUBITOR_TELEGRAM_BOT_TOKEN=1:made-up EXCUBITOR_TELEGRAM_CHAT_ID=42 \
	$(trace control) "$directory/excubitor" serve >control.log 2>&1 &
server=$!
ready
tries=0
until [ -n "$(reached control)" ]; do
	tries=$((tries + 1))
	[ "$tries" -lt 20 ] || fail "this test does not notice an attempt to reach Telegram"
	sleep 0.5
done
stop
echo "In $seconds seconds the server reached for no address that was not configured"
