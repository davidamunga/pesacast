#!/bin/sh
# Runs the tests on SQLite and on a temporary Postgres, which it starts and removes.
# Needs Postgres installed (initdb and pg_ctl). It uses no network port.
set -eu
export LC_ALL=C # macOS refuses to start Postgres without a locale
cd "$(dirname "$0")"
dir=$(mktemp -d /tmp/pesacast-pg.XXXXXX) # short, because socket paths have a length limit
trap 'pg_ctl -D "$dir/data" -m immediate stop >/dev/null 2>&1 || true; rm -rf "$dir"' EXIT
initdb -D "$dir/data" -U test -A trust -E UTF8 --locale=C >/dev/null
pg_ctl -D "$dir/data" -l "$dir/log" -w -o "-k $dir -c listen_addresses='' -c max_connections=200" start >/dev/null ||
  { cat "$dir/log"; exit 1; }
PESACAST_TEST_POSTGRES_URL="postgres://test@/postgres?host=$dir" go test -race "$@" ./...
