#!/bin/bash
# Follows the setup guide in Docker: runs the commands in site/src/content/docs as they are written,
# with an image built from this folder, a made-up address and Caddy's own certificate. Needs Docker.
# It has containers and volumes of its own, on free ports, and removes them.
# shellcheck disable=SC1090 # the commands come from the guide
set -euo pipefail
cd "$(dirname "$0")"
HERE=$PWD
GUIDE=$HERE/../site/src/content/docs
IMAGE=pesacast-server:test-docker
ADDRESS=pesacast.localhost # Caddy signs for this name itself
WORK=$(mktemp -d)
unset COMPOSE_PROFILES COMPOSE_FILE PESACAST_VERSION PESACAST_DOMAIN PESACAST_DATABASE_URL POSTGRES_PASSWORD 2>/dev/null || true

fail() { echo "NOT TRUE: $*" >&2; docker compose logs --no-log-prefix -n 15 server >&2 || true; exit 1; }

# The commands of one block: the first in a page that has this text. They run in this shell.
guide() { # page, text in the block
  awk -v want="$2" '
    /^ *```bash/ { inside = 1; block = ""; indent = index($0, "`") - 1; next }
    /^ *```/ && inside { inside = 0; if (index(block, want)) { printf "%s", block; exit } }
    inside { block = block substr($0, indent + 1) "\n" }' "$GUIDE/$1.md" |
    sed "s/pay\.example\.co\.ke/$ADDRESS/" >"$WORK/block-$name"
  [ -s "$WORK/block-$name" ] || fail "$1.md has no commands with: $2"
}
# What the website serves is deploy/compose.yaml.
curl() {
  if [ "$*" = "-fsSLO https://pesacast.com/compose.yaml" ]; then cp "$HERE/deploy/compose.yaml" .; else command curl "$@"; fi
}

# On a Mac, sed -i wants a name for the old file.
sed() { if [ "$1" = -i ]; then shift; command sed -i.old "$@"; else command sed "$@"; fi; }

begin() { # a name for its containers
  name=$1
  export COMPOSE_PROJECT_NAME=pesacast-guide-$name-$$ COMPOSE_FILE=compose.yaml:$WORK/test.yaml
  # The guide works in ~/pesacast. Docker keeps its own settings.
  export DOCKER_CONFIG=${DOCKER_CONFIG:-$HOME/.docker} HOME=$WORK/$name
  mkdir -p "$HOME/pesacast"
  cd "$HOME/pesacast"
  trap 'docker compose --profile "*" down -v --remove-orphans >/dev/null 2>&1 || true' EXIT
}
server() { docker compose exec -T server pesacast-server "$@"; }
web() { # path, more for curl
  path=$1; shift
  port=$(docker compose port caddy 443 | sed 's/.*://')
  command curl -ksS -m 15 --connect-to "$ADDRESS:443:127.0.0.1:$port" "https://$ADDRESS$path" "$@"
}
sql() { docker compose exec -T postgres psql -U pesacast -tAc "$1"; }

add_phone() {
  server number add --business Shop --name "Till 1" --phone 0712345678 >added
  to=$(grep -oE '/in/[^ ]+' added | head -n 1)
  token=$(grep -oE 'pct_[^ ]+' added | head -n 1)
}
pays() { # reference
  code=$(web "$to" -o /dev/null -w '%{http_code}' -H "Authorization: Bearer $token" -d '{"schema_version":1,"transactions":[{"type":"mpesa_txn",
    "ref":"'"$1"'","amount":250,"direction":"received","currency":"KES","from":"TEST SENDER","time":"2026-12-29T10:00:00+03:00","balance":1000}]}')
  [ "$code" = 200 ] || fail "the payment $1 got $code"
}

following_the_guide() {
  begin guide
  cd "$HOME"
  guide server 'POSTGRES_PASSWORD='; . "$WORK/block-$name"
  cp .env first; . "$WORK/block-$name"
  cmp .env first || fail "pasting it twice changes the password"
  [ ! -e pesacast ] && [ "$PWD" = "$HOME/pesacast" ] || fail "pasting it twice makes a folder in the folder"
  guide server 'up -d --wait'; . "$WORK/block-$name" >said
  grep -q "https://$ADDRESS/setup#" said || fail "the last command shows no link"
  code=$(grep -oE 'setup#[^ "]+' said | head -n 1 | cut -d'#' -f2)
  made=$(web /api/setup -o /dev/null -w '%{http_code}' -H 'Content-Type: application/json' -H "Origin: https://$ADDRESS" \
    -d '{"code":"'"$code"'","name":"Njeri","email":"njeri@example.com","password":"maize-kettle-42-river"}')
  case $made in 20*) ;; *) fail "the link does not make an account: $made" ;; esac
  add_phone
  pays ONE
  [ "$(sql 'select count(*) from payments')" = 1 ] || fail "the payment is not in Postgres"

  # The page on looking after it: back up, copy, restore, and nothing is lost by starting again.
  guide server-care 'cp server:/data/secret.key'; . "$WORK/block-$name" 2>/dev/null
  guide server-care 'cp server:/data/backups'; . "$WORK/block-$name" >/dev/null 2>&1
  backup=$(basename backups/*.db)
  pays TWO
  guide server-care 'restore pesacast-'
  sed "s/pesacast-2026[^ ]*db/$backup/" "$WORK/block-$name" >again; . ./again >/dev/null 2>&1
  [ "$(sql 'select count(*) from payments')" = 1 ] || fail "the restore did not put the backup back"
  pays THREE
  docker compose down >/dev/null 2>&1
  docker compose up -d --wait >/dev/null 2>&1
  [ "$(sql 'select count(*) from payments')" = 2 ] || fail "starting again lost payments"

  # What troubleshooting says after somebody changed the password.
  sed -i.bak 's/^POSTGRES_PASSWORD=.*/POSTGRES_PASSWORD=another/' .env
  ! docker compose up -d --wait >/dev/null 2>&1 || fail "it starts with a wrong password"
  docker compose logs server 2>&1 | grep -q 'password authentication failed' || fail "it does not say that the password is wrong"
  fix=$(sed -n 's/.*`\(docker compose exec postgres psql [^`]*\)`.*/\1/p' "$GUIDE/troubleshooting.md" | sed "s/THE-PASSWORD/another/; s/exec postgres/exec -T postgres/")
  [ -n "$fix" ] || fail "troubleshooting has no command for the password"
  eval "$fix" >/dev/null
  docker compose up -d --wait >/dev/null 2>&1 || fail "the command in troubleshooting does not help"

  # A new server, with only the copies.
  cp "backups/$backup" "$WORK/pesacast-2026-12-29-0300.db"; cp secret.key "$WORK/"
  docker compose --profile '*' down -v >/dev/null 2>&1
  cp "$WORK"/pesacast-2026*.db "$WORK/secret.key" .
  guide server-care 'from:ro'; . "$WORK/block-$name" >/dev/null 2>&1
  docker compose up -d --wait >/dev/null 2>&1
  [ "$(sql 'select count(*) from payments')" = 1 ] || fail "the new server does not have the payments"
  pays FOUR
}

# A server from before Postgres was the default: its .env stays as it is, and keeps SQLite.
moving_to_postgres() {
  begin sqlite
  printf 'PESACAST_VERSION=0.2.1\nPESACAST_DOMAIN=%s\nCOMPOSE_PROFILES=domain\nTUNNEL_TOKEN=\n' "$ADDRESS" >.env
  curl -fsSLO https://pesacast.com/compose.yaml
  docker compose up -d --wait >/dev/null 2>&1
  [ "$(docker compose ps --services | sort | tr '\n' ' ')" = "caddy server " ] || fail "an old .env starts something else"
  add_phone
  pays ONE
  changes_database '&,postgres'
  [ "$(sql 'select count(*) from payments')" = 1 ] || fail "the payments did not move"
  pays TWO
}

changes_database() { # text in the commands that change .env
  guide server-other 'run --rm server backup'; . "$WORK/block-$name" >said 2>&1
  backup=$(grep -oE 'pesacast-[0-9-]+\.db' said | head -n 1)
  guide server-other "$1"; . "$WORK/block-$name" 2>/dev/null
  ! docker compose up -d --wait >/dev/null 2>&1 || fail "it starts empty when the restore was forgotten"
  docker compose logs server 2>&1 | grep -q 'database is empty, but' || fail "it does not say that the restore was forgotten"
  docker compose stop >/dev/null 2>&1
  guide server-other 'restore pesacast-DATE.db'; sed "s/pesacast-DATE.db/$backup/" "$WORK/block-$name" >go; . ./go >said 2>&1 || fail "$(cat said)"
}

# The other choice in the guide, and then to SQLite from Postgres.
choosing_sqlite() {
  begin choice
  guide server 'COMPOSE_PROFILES=domain\n'; . "$WORK/block-$name"
  guide server 'up -d --wait'; . "$WORK/block-$name" >said
  grep -q "https://$ADDRESS/setup#" said || fail "the last command shows no link"
  [ "$(docker compose ps --services | sort | tr '\n' ' ')" = "caddy server " ] || fail "it starts something else than with SQLite"
  add_phone
  pays ONE
  docker compose --profile '*' down -v >/dev/null 2>&1
  rm .env
  guide server 'POSTGRES_PASSWORD='; . "$WORK/block-$name"
  docker compose up -d --wait >/dev/null 2>&1
  add_phone
  pays ONE
  changes_database ',postgres$//'
  [ "$(docker compose ps --services | sort | tr '\n' ' ')" = "caddy server " ] || fail "Postgres still runs after the move to SQLite"
  server backup >/dev/null
  docker compose cp server:/data/pesacast.db all.db >/dev/null 2>&1
  docker compose cp server:/data/backups copies >/dev/null 2>&1
  grep -aq 'TEST SENDER' all.db copies/*.db || fail "the payments did not move to SQLite"
  pays TWO
}

# Somebody else's Postgres, with a user who is not its administrator.
own_postgres() {
  begin own
  docker compose -p "$COMPOSE_PROJECT_NAME" -f - up -d --wait >/dev/null 2>&1 <<'Y'
services:
  theirs:
    image: postgres:17-alpine
    environment: { POSTGRES_PASSWORD: admin }
    healthcheck: { test: ["CMD", "pg_isready", "-U", "postgres", "-h", "127.0.0.1"], interval: 1s, retries: 60 }
Y
  theirs() { docker exec "$COMPOSE_PROJECT_NAME-theirs-1" psql -U postgres "$@"; }
  theirs -qc "CREATE USER shop PASSWORD 'pa\$s'" -c 'CREATE DATABASE shop OWNER shop'
  cat >.env <<END
PESACAST_DOMAIN=$ADDRESS
PESACAST_VERSION=0.2.1
COMPOSE_PROFILES=domain
PESACAST_DATABASE_URL='postgres://shop:pa\$s@theirs:5432/shop'
END
  curl -fsSLO https://pesacast.com/compose.yaml
  docker compose up -d --wait >/dev/null 2>&1 || fail "it does not start with another Postgres"
  [ "$(docker compose ps --services | grep -c postgres)" = 0 ] || fail "it also starts its own Postgres"
  add_phone
  pays ONE
  backup=$(server backup | grep -oE 'pesacast-[0-9-]+\.db' | head -n 1)
  pays TWO
  docker compose stop server >/dev/null 2>&1
  docker compose run --rm server restore "$backup" >said 2>&1 || fail "$(cat said)"
  docker compose up -d --wait >/dev/null 2>&1
  [ "$(theirs -d shop -tAc 'select count(*) from payments')" = 1 ] || fail "the restore did not reach the other Postgres"
}

# The other ways, without starting them.
the_rest() {
  begin rest
  unset COMPOSE_FILE
  cp "$HERE/deploy/compose.yaml" .
  has() { # settings, the containers that must be there
    printf 'PESACAST_VERSION=1\nPESACAST_DOMAIN=%s\n%b' "$ADDRESS" "$1" >.env
    [ "$(docker compose config --services | sort | tr '\n' ' ')" = "$2 " ] || fail "$1 does not give $2"
  }
  has 'COMPOSE_PROFILES=tunnel,postgres\nPOSTGRES_PASSWORD=a\nTUNNEL_TOKEN=b\n' 'cloudflared postgres server'
  has 'COMPOSE_PROFILES=\n' 'server'
  # From the example of 0.2, for Postgres.
  # shellcheck disable=SC2016
  has 'COMPOSE_PROFILES=domain,postgres\nPOSTGRES_PASSWORD=abc\nPESACAST_DATABASE_URL=postgres://pesacast:${POSTGRES_PASSWORD}@postgres:5432/pesacast\n' 'caddy postgres server'
  docker compose config | grep -q 'postgres://pesacast:abc@postgres:5432/pesacast' || fail "the old Postgres settings changed"
  guide server-other 'compose.override.yaml'; . "$WORK/block-$name"
  docker compose config | grep -q 'host_ip: 127.0.0.1' || fail "the server is open to everyone beside another web server"
  if docker compose --env-file "$HERE/deploy/.env.example" config >said 2>&1; then fail "it accepts no address"; fi
  grep -q 'Set PESACAST_DOMAIN' said || fail "it does not say that the address is missing"
}

cat >"$WORK/test.yaml" <<E2
services:
  server: { image: $IMAGE, pull_policy: never }
  caddy: { ports: !override ["127.0.0.1::443"] }
E2
echo "Building the server"
docker build -q -t "$IMAGE" -f deploy/Dockerfile .. >/dev/null
tests=${*:-following_the_guide choosing_sqlite moving_to_postgres own_postgres the_rest}
for t in $tests; do (set +e; (set -e; "$t") >"$WORK/$t.log" 2>&1; echo $? >"$WORK/$t.exit") & done
wait
failed=
for t in $tests; do
  if [ "$(cat "$WORK/$t.exit")" = 0 ]; then echo "ok      $t"; else echo "FAILED  $t"; tail -n 30 "$WORK/$t.log" | sed 's/^/        /'; failed=1; fi
done
rm -rf "$WORK"
[ -z "$failed" ]
