#!/bin/sh
# SPDX-License-Identifier: Apache-2.0
#
# Spike EXC-091: run one design against a throwaway PostgreSQL container.
#
#   ./run.sh <a|b> [rate] [seconds] [payload_bytes] [workers] [image]
#
# The server container is limited to 2 CPUs. The load generator (pgbench)
# runs in a second container, so it does not use the server's CPU share.
set -eu

design="${1:?usage: run.sh <a|b> [rate] [seconds] [payload_bytes] [workers] [image]}"
rate="${2:-500}"
seconds="${3:-600}"
payload="${4:-2048}"
workers="${5:-4}"
image="${6:-postgres:18-alpine}"

case "$design" in a|b) ;; *) echo "design must be a or b" >&2; exit 2 ;; esac

here="$(cd "$(dirname "$0")" && pwd)"
name="exc091-pg-$$"
net="exc091-net-$$"
password="spike-$$"

cleanup() {
    docker stop "$name" >/dev/null 2>&1 || true
    docker network rm "$net" >/dev/null 2>&1 || true
}
trap cleanup EXIT INT TERM

docker network create "$net" >/dev/null
docker run -d --rm --name "$name" --network "$net" --cpus=2 --memory=2g \
    -e POSTGRES_PASSWORD="$password" "$image" >/dev/null

client() {
    docker run --rm -i --network "$net" -e PGPASSWORD="$password" \
        -v "$here":/spike:ro "$image" "$@"
}

i=0
until client pg_isready -h "$name" -U postgres -q; do
    i=$((i + 1)); [ "$i" -lt 60 ] || { echo "server did not start" >&2; exit 1; }
    sleep 1
done
sleep 2

echo "design=$design rate=$rate/s seconds=$seconds payload_bytes=$payload workers=$workers image=$image"
client psql -h "$name" -U postgres -q -v ON_ERROR_STOP=1 -c 'SELECT version()' -t
client psql -h "$name" -U postgres -q -v ON_ERROR_STOP=1 -f /spike/schema.sql
client psql -h "$name" -U postgres -q -c 'SELECT pg_stat_reset()' >/dev/null

# Workers run a little longer than the producer so that the queue can drain.
client pgbench -h "$name" -U postgres -n -c "$workers" -j "$workers" \
    -T "$((seconds + 15))" -f "/spike/work_$design.sql" postgres >/dev/null 2>&1 &
worker_pid=$!

echo "--- producer"
client pgbench -h "$name" -U postgres -n -c 8 -j 4 -T "$seconds" --rate="$rate" \
    -D payload_bytes="$payload" -f "/spike/produce_$design.sql" postgres 2>&1 \
    | grep -E 'transactions actually processed|failed|latency average|lag|tps'

wait "$worker_pid" || true
sleep 2
echo "--- result"
client psql -h "$name" -U postgres -q -f /spike/report.sql
