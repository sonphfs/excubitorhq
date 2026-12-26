#!/bin/sh
# SPDX-License-Identifier: Apache-2.0
#
# Installs the binary with systemd the way docs/install.md says (backlog task
# EXC-256), and sends an alert that has to reach the fake Telegram. It changes
# the machine it runs on, so run it only on one that is thrown away afterwards.
# Needs root, systemd and a PostgreSQL server that runs.
#   test.sh EXCUBITOR_BINARY FAKE_TELEGRAM_BINARY
set -eu
binary=$1
fake=$2
unit=$(cd "$(dirname "$0")/../.." && pwd)/deploy/systemd/excubitor.service

fail() {
	echo "FAILED: $1" >&2
	systemctl status excubitor --no-pager >&2 || true
	journalctl --unit excubitor --no-pager --lines 30 >&2 || true
	exit 1
}
[ ! -e /etc/excubitor ] || fail "Excubitor is installed on this machine"

install -m 755 "$fake" /usr/local/bin/fake-telegram
# The server never sends a request to a loopback address.
address=$(ip -4 route get 192.0.2.1 | sed -n 's/.* src \([0-9.]*\).*/\1/p')
systemd-run --quiet --unit fake-telegram /usr/local/bin/fake-telegram -listen "$address:8081"

install -m 755 "$binary" /usr/local/bin/excubitor
install -m 644 "$unit" /etc/systemd/system/excubitor.service
password=$(openssl rand -hex 32)
runuser -u postgres -- psql --quiet --set ON_ERROR_STOP=1 <<-END
	CREATE ROLE excubitor LOGIN PASSWORD '$password';
	CREATE DATABASE excubitor OWNER excubitor;
END
install -d -m 700 /etc/excubitor
(
	umask 077
	cat >/etc/excubitor/excubitor.env <<-END
		EXCUBITOR_DATABASE_URL=postgres://excubitor:$password@127.0.0.1:5432/excubitor?sslmode=disable
		EXCUBITOR_MASTER_KEY=$(excubitor keys new)
		EXCUBITOR_INGEST_TOKEN=$(openssl rand -hex 32)
		EXCUBITOR_TELEGRAM_BOT_TOKEN=1:made-up
		EXCUBITOR_TELEGRAM_CHAT_ID=42
		EXCUBITOR_TELEGRAM_API_URL=http://$address:8081
		EXCUBITOR_OUTBOUND_PRIVATE_NETWORKS=10.0.0.0/8,172.16.0.0/12,192.168.0.0/16
	END
)
with_settings() {
	systemd-run --quiet --pipe --wait --property DynamicUser=yes \
		--property EnvironmentFile=/etc/excubitor/excubitor.env /usr/local/bin/excubitor "$@"
}
with_settings migrate >/dev/null
systemctl daemon-reload
systemctl enable --now excubitor
tries=0
until excubitor healthcheck 2>/dev/null; do
	tries=$((tries + 1))
	[ "$tries" -lt 60 ] || fail "the server is not ready"
	sleep 0.5
done
with_settings admin create -email ann@example.com -name Ann >/dev/null

token=$(sed -n 's/^EXCUBITOR_INGEST_TOKEN=//p' /etc/excubitor/excubitor.env)
curl --silent --show-error --fail --output /dev/null --data '{"title": "Test alert"}' --config - \
	http://127.0.0.1:8080/v1/ingest/generic <<-END
		header = "Authorization: Bearer $token"
	END
tries=0
until curl --silent --fail "http://$address:8081/_control/requests" | grep -q "Test alert"; do
	tries=$((tries + 1))
	[ "$tries" -lt 40 ] || fail "the alert did not reach the fake Telegram"
	sleep 0.5
done

[ "$(ps -o user= -p "$(systemctl show --property MainPID --value excubitor)")" != root ] || fail "the server runs as root"
# 0 is the best mark and 10 the worst.
systemd-analyze security excubitor --no-pager --threshold=20 >/tmp/security || {
	cat /tmp/security >&2
	fail "the unit gives the server more rights than it needs"
}
tail -1 /tmp/security
systemctl kill --signal KILL excubitor
sleep 6
systemctl is-active --quiet excubitor || fail "the server does not come back after a crash"
systemctl stop excubitor
[ "$(systemctl show --property Result --value excubitor)" = success ] || fail "the server does not stop cleanly"
echo "The binary, its unit, a test alert, a crash and a stop work"
