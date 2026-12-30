#!/bin/bash
# Follows the setup guide in Docker: runs the commands in site/src/content/docs as they are written,
# with an image built from this folder, a made-up address and Caddy's own certificate. Needs Docker.
# It has containers and volumes of its own, on free ports, and removes them.
# shellcheck disable=SC1090 # the commands come from the guide
set -euo pipefail # so a pipe must not end in grep -q, which stops reading early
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
# What the website serves is in deploy/.
curl() {
  case "$*" in
    "-fsSLO https://pesacast.com/"*) cp "$HERE/deploy/${2##*/}" . ;;
    "-fsSL https://pesacast.com/"*" -o "*) cp "$HERE/deploy/${2##*/}" "$4" ;;
    *) command curl "$@" ;;
  esac
}
# On a Mac, sed -i wants a name for the old file.
sed() { if [ "$1" = -i ]; then shift; command sed -i.old "$@"; else command sed "$@"; fi; }

begin() { # a name for its containers
  name=$1
  export COMPOSE_PROJECT_NAME=pesacast-guide-$name-$$ COMPOSE_FILE=compose.yaml:$WORK/test.yaml
  # The guide works in ~/pesacast. Docker keeps its own settings.
  export DOCKER_CONFIG=${DOCKER_CONFIG:-$HOME/.docker} HOME=$WORK/$name
  export THEIRS=$COMPOSE_PROJECT_NAME-theirs
  docker network create "$THEIRS" >/dev/null
  mkdir -p "$HOME/pesacast"
  cd "$HOME/pesacast"
  trap 'docker compose --profile "*" down -v --remove-orphans >/dev/null 2>&1 || true
    docker rm -fv "$THEIRS" >/dev/null 2>&1 || true
    docker network rm "$THEIRS" >/dev/null 2>&1 || true
    docker volume ls -q --filter "label=com.docker.compose.project=$COMPOSE_PROJECT_NAME" | xargs docker volume rm >/dev/null 2>&1 || true' EXIT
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

payments() { sql 'select count(*) from payments'; }
runs() { docker compose ps --services | sort | tr '\n' ' '; }
links() { grep -q "https://$ADDRESS/setup#" said || fail "the last command shows no link"; }

following_the_guide() {
  begin guide
  cd "$HOME"
  guide server 'compose.yaml'
  # First with a mistake in the address, and then again as the page says.
  sed "s/$ADDRESS/wrong.localhost/" "$WORK/block-$name" >"$WORK/wrong"; . "$WORK/wrong" >/dev/null 2>&1
  . "$WORK/block-$name" >"$HOME/pesacast/said"
  [ ! -e pesacast ] && [ "$PWD" = "$HOME/pesacast" ] || fail "pasting it twice makes a folder in the folder"
  links
  [ "$(runs)" = "caddy postgres server " ] || fail "it runs something else: $(runs)"
  # Nothing but the server gets to the database, and the database gets nowhere.
  ! docker compose exec -T caddy nc -z -w 2 postgres 5432 2>/dev/null || fail "Caddy can reach the database"
  ! docker compose exec -T postgres nc -z -w 2 1.1.1.1 443 2>/dev/null || fail "the database can reach the internet"
  [ -z "$(docker compose port postgres 5432 2>/dev/null | grep -v ':0$')" ] || fail "the database has an open port"
  code=$(grep -oE 'setup#[^ "]+' said | tail -n 1 | cut -d'#' -f2)
  made=$(web /api/setup -o /dev/null -w '%{http_code}' -H 'Content-Type: application/json' -H "Origin: https://$ADDRESS" \
    -d '{"code":"'"$code"'","name":"Njeri","email":"njeri@example.com","password":"maize-kettle-42-river"}')
  case $made in 20*) ;; *) fail "the link does not make an account: $made" ;; esac
  add_phone
  pays ONE
  [ "$(payments)" = 1 ] || fail "the payment is not in Postgres"

  # The page on looking after it: back up, copy, restore, and nothing is lost by starting again.
  guide server-care 'cp server:/data/secret.key'; . "$WORK/block-$name" 2>/dev/null
  guide server-care 'cp server:/data/backups'; . "$WORK/block-$name" >/dev/null 2>&1
  backup=$(basename backups/*.db)
  pays TWO
  guide server-care 'restore pesacast-'
  sed "s/pesacast-2026[^ ]*db/$backup/" "$WORK/block-$name" >again; . ./again >/dev/null 2>&1
  [ "$(payments)" = 1 ] || fail "the restore did not put the backup back"
  pays THREE
  docker compose down >/dev/null 2>&1
  docker compose up -d --wait >/dev/null 2>&1
  [ "$(payments)" = 2 ] || fail "starting again lost payments"

  # A new server, with only the copies.
  cp "backups/$backup" "$WORK/pesacast-2026-12-29-0300.db"; cp secret.key "$WORK/"
  docker compose --profile '*' down -v >/dev/null 2>&1
  cp "$WORK"/pesacast-2026*.db "$WORK/secret.key" .
  guide server-care 'from:ro'; . "$WORK/block-$name" >/dev/null 2>&1
  [ "$(payments)" = 1 ] || fail "the new server does not have the payments"
  pays FOUR
}

# The page about databases: SQLite, then the included Postgres, somebody's own one, and back.
changing_the_database() {
  begin change
  cd "$HOME"
  guide server-database 'curl -fsSL https://pesacast.com/compose.small.yaml -o compose.yaml\necho'; . "$WORK/block-$name" >"$HOME/pesacast/said"
  links
  [ "$(runs)" = "caddy server " ] || fail "it runs something else: $(runs)"
  add_phone
  pays ONE
  to_database 'docker compose down\ncurl -fsSLO'
  [ "$(payments)" = 1 ] || fail "the payment did not move to the included Postgres"
  pays TWO

  their_postgres
  to_database 'docker compose down\ncurl -fsSL https://pesacast.com/compose.small.yaml -o compose.yaml\ncat'
  [ "$(theirs -d shop -tAc 'select count(*) from payments')" = 2 ] || fail "the payments did not move to the other Postgres"
  [ "$(runs)" = "caddy server " ] || fail "the included Postgres still runs"
  pays THREE

  to_database 'docker compose down\ncurl -fsSL https://pesacast.com/compose.small.yaml -o compose.yaml\nsed' no
  ! grep -q DATABASE_URL .env || fail "it still has the address of the other Postgres"
  docker compose cp server:/data/pesacast.db all.db >/dev/null 2>&1
  docker compose cp server:/data/pesacast.db-wal all.wal >/dev/null 2>&1 || true
  grep -aqs THREE all.db all.wal || fail "the payments did not move to SQLite"
  pays FOUR
}
to_database() { # text in its commands, "no" if there is an earlier database, with which it would start
  guide server-database 'run --rm server backup'; . "$WORK/block-$name" >said 2>&1
  backup=$(grep -oE 'pesacast-[0-9-]+\.db' said | head -n 1)
  [ -n "$backup" ] || fail "it does not show the name of the backup"
  guide server-database "$1"; theirs_in_block; . "$WORK/block-$name" 2>/dev/null
  if [ "${2:-}" != no ]; then
    ! docker compose up -d --wait >/dev/null 2>&1 || fail "it starts empty when the restore was forgotten"
    docker compose logs server 2>&1 | grep 'database is empty, but' >/dev/null || fail "it does not say that the restore was forgotten"
    docker compose stop >/dev/null 2>&1
  fi
  guide server-database 'restore pesacast-DATE.db'; sed "s/pesacast-DATE.db/$backup/" "$WORK/block-$name" >go; . ./go >said 2>&1 || fail "$(cat said)"
}

# Somebody else's Postgres, with a user who is not its administrator.
their_postgres() {
  docker run -d --name "$THEIRS" --network "$THEIRS" --network-alias theirs -e POSTGRES_PASSWORD=admin postgres:17-alpine >/dev/null
  for _ in $(seq 60); do ! docker exec "$THEIRS" pg_isready -q -h 127.0.0.1 -U postgres || break; sleep 1; done
  theirs -qc "CREATE USER shop PASSWORD 'pa\$s'" -c 'CREATE DATABASE shop OWNER shop'
}
theirs() { docker exec "$THEIRS" psql -U postgres "$@"; }
# shellcheck disable=SC2016
theirs_in_block() { sed -i 's|user:password@host:5432/pesacast|shop:pa$s@theirs:5432/shop|' "$WORK/block-$name"; }

own_postgres() {
  begin own
  their_postgres
  cd "$HOME"
  guide server-database "cat > .env"; theirs_in_block; . "$WORK/block-$name" >"$HOME/pesacast/said"
  links
  [ "$(runs)" = "caddy server " ] || fail "it runs something else: $(runs)"
  add_phone
  pays ONE
  [ "$(theirs -d shop -tAc 'select count(*) from payments')" = 1 ] || fail "the payment is not in the other Postgres"
}

# The files of 0.2 go on working with a new image, with SQLite and with Postgres.
files_from_before() {
  begin before
  for database in sqlite postgres; do
    cp "$HERE/testdata/compose-0.2.yaml" compose.yaml
    printf 'PESACAST_VERSION=0.2.1\nPESACAST_DOMAIN=%s\nCOMPOSE_PROFILES=domain\nTUNNEL_TOKEN=\n' "$ADDRESS" >.env
    # shellcheck disable=SC2016
    [ $database = sqlite ] || printf 'COMPOSE_PROFILES=domain,postgres\nPOSTGRES_PASSWORD=abc\nPESACAST_DATABASE_URL=%s\n' \
      'postgres://pesacast:${POSTGRES_PASSWORD}@postgres:5432/pesacast' >>.env
    docker compose up -d --wait >/dev/null 2>&1 || fail "the files of 0.2 do not work any more with $database"
    add_phone
    pays ONE
    guide server-other 'compose.old.yaml'
    [ $database = sqlite ] || sed -i 's|-fsSL https://pesacast.com/compose.small.yaml -o compose.yaml|-fsSLO https://pesacast.com/compose.yaml|' "$WORK/block-$name"
    . "$WORK/block-$name"
    ! grep -q VERSION .env || fail "it stays on the old version"
    docker compose up -d --wait --remove-orphans >/dev/null 2>&1 || fail "the new files do not work with $database"
    pays TWO # the phone is still known, so the data is
    docker compose --profile '*' down -v >/dev/null 2>&1
  done
}

another_web_server() {
  begin proxy
  export COMPOSE_FILE=compose.yaml:compose.override.yaml:$WORK/test.yaml:$WORK/port.yaml
  printf 'services: { server: { ports: !override ["127.0.0.1::8080"] } }\n' >"$WORK/port.yaml"
  cd "$HOME"
  guide server-other 'compose.proxy.yaml'; . "$WORK/block-$name" >"$HOME/pesacast/said"
  links
  [ "$(runs)" = "postgres server " ] || fail "it runs something else: $(runs)"
  command curl -fsS "http://$(docker compose port server 8080)/healthz" >/dev/null || fail "the web server on this computer cannot reach it"
  # As it is without the port of this test.
  export COMPOSE_FILE=compose.yaml:compose.override.yaml
  docker compose config | grep 'host_ip: 127.0.0.1' >/dev/null || fail "everyone can reach it, without https"
}

# Without a real tunnel, only what would run.
tunnel() {
  begin tunnel
  export COMPOSE_FILE=compose.yaml:compose.override.yaml
  guide cloudflare-tunnel 'compose.tunnel.yaml'
  sed -i '/^docker compose up/d' "$WORK/block-$name"; . "$WORK/block-$name"
  [ "$(docker compose config --services | sort | tr '\n' ' ')" = "cloudflared postgres server " ] || fail "it runs something else"
  docker compose config | grep 'TUNNEL_TOKEN: eyJ' >/dev/null || fail "it does not get the token"
  ! docker compose config | grep 'published:' >/dev/null || fail "it opens a port"
  : >.env
  ! docker compose config >said 2>&1 || fail "it accepts no address"
  grep -q 'in the .env file' said || fail "it does not say what is missing"
}

# The two files must not grow apart.
same_files() {
  begin same
  for f in compose compose.small; do
    PESACAST_DOMAIN=$ADDRESS docker compose -f "$HERE/deploy/$f.yaml" --project-directory . config |
      grep -vE 'DATABASE_URL|database: null|default: null|networks:' >"$f"
  done
  extra=$(diff compose.small compose | grep -c '^<' || true)
  [ "$extra" = 0 ] || fail "compose.small.yaml has something that compose.yaml does not: $(diff compose.small compose | grep '^<')"
}

cat >"$WORK/test.yaml" <<E2
services:
  server: { image: $IMAGE, pull_policy: never, networks: [default, outside] }
  caddy: { ports: !override ["127.0.0.1::443"] }
networks:
  outside: { external: true, name: "\${THEIRS}" }
E2
echo "Building the server"
docker build -q -t "$IMAGE" -f deploy/Dockerfile .. >/dev/null
tests=${*:-following_the_guide changing_the_database own_postgres files_from_before another_web_server tunnel same_files}
for t in $tests; do (set +e; (set -e; "$t") >"$WORK/$t.log" 2>&1; echo $? >"$WORK/$t.exit") & done
wait
failed=
for t in $tests; do
  if [ "$(cat "$WORK/$t.exit")" = 0 ]; then echo "ok      $t"; else echo "FAILED  $t"; tail -n 30 "$WORK/$t.log" | sed 's/^/        /'; failed=1; fi
done
rm -rf "$WORK"
[ -z "$failed" ]
