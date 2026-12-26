#!/bin/sh
# SPDX-License-Identifier: Apache-2.0
#
# Patroni runs this once, on the first primary: the user and the database of
# Excubitor. $1 is how to connect.
set -eu
psql --no-psqlrc --set ON_ERROR_STOP=1 --set password="$POSTGRES_PASSWORD" "$1" <<'SQL'
CREATE ROLE excubitor LOGIN PASSWORD :'password';
CREATE DATABASE excubitor OWNER excubitor;
SQL
