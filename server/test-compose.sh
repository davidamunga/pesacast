#!/bin/sh
# Checks that deploy/compose.yaml with deploy/.env.example gives the right containers. Starts nothing.
set -eu
cd "$(dirname "$0")/deploy"
unset COMPOSE_PROFILES COMPOSE_FILE 2>/dev/null || true
env=$(mktemp)
trap 'rm -f "$env"' EXIT

check() { # what to change in the example file, the containers that must be there
  sed -e 's/^PESACAST_DOMAIN=$/PESACAST_DOMAIN=pay.example.co.ke/' -e "$1" .env.example > "$env"
  got=$(docker compose --env-file "$env" config --services | sort | tr '\n' ' ')
  if [ "$got" != "$2 " ]; then
    echo "expected: $2"
    echo "got:      $got"
    exit 1
  fi
}

check '' 'caddy server'
check 's/^COMPOSE_PROFILES=.*/COMPOSE_PROFILES=tunnel/' 'cloudflared server'
check 's/^COMPOSE_PROFILES=.*/COMPOSE_PROFILES=domain,postgres/; s/^#POSTGRES_PASSWORD=/POSTGRES_PASSWORD=abc/; s/^#PESACAST_D/PESACAST_D/' 'caddy postgres server'
docker compose --env-file "$env" config | grep -q 'postgres://pesacast:abc@postgres:5432/pesacast'

# Without a domain it must stop, and say why.
if docker compose --env-file .env.example config >/dev/null 2>&1; then
  echo "it started without a domain"
  exit 1
fi
echo ok
