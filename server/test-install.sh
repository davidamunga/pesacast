#!/bin/bash
# Installs, updates, repairs, resets and removes the server on real Linux systems in containers, with
# a certificate issuer for tests (Pebble) that really connects to ports 80 and 443. Needs Docker, Go
# and the built pages (build:ui). Changes nothing on this computer besides its own containers.
#
#   sh test-install.sh                 # all of them, at the same time
#   sh test-install.sh debian-nginx    # one of them
set -euo pipefail
cd "$(dirname "$0")"

ALL="debian-builtin ubuntu-builtin alma-builtin debian-nginx alma-nginx debian-caddy ubuntu-docker debian-refusals debian-package alma-package ubuntu-package-nginx debian-hand alma-hand"
RUN=pesacast-install-$$
OUT=$(mktemp -d)
FILES=$OUT/files
cleanup() {
  docker ps -aq --filter "label=$RUN" | xargs docker rm -fv >/dev/null 2>&1 || true
  docker network rm "$RUN" >/dev/null 2>&1 || true
  rm -rf "$OUT"
}
trap cleanup EXIT

[ -f ui/dist/app/index.html ] || { echo "Build the pages first: pnpm --filter pesacast-server build:ui"; exit 1; }
case $(docker version -f '{{.Server.Arch}}') in arm64) arch=arm64 ;; *) arch=amd64 ;; esac

# Three releases: one to install, one to update to, and one that does not start.
release() { # version
  mkdir -p "$FILES/$1"
  sed "s/^VERSION=.*/VERSION=$1/" deploy/install.sh >"$FILES/$1/install.sh"
  cp deploy/compose.yaml deploy/pesacast.service "$FILES/$1/"
  sed "s/^PESACAST_VERSION=.*/PESACAST_VERSION=$1/" deploy/.env.example >"$FILES/$1/env.example"
  if [ "$1" = 9.3.0 ]; then
    printf '#!/bin/sh\necho broken >&2\nexit 1\n' >"$FILES/$1/pesacast-server-linux-$arch"
  else
    CGO_ENABLED=0 GOOS=linux GOARCH=$arch go build -trimpath -ldflags "-s -w -X main.version=$1" \
      -o "$FILES/$1/pesacast-server-linux-$arch" ./cmd/pesacast-server
  fi
  sh deploy/package/package.sh "$1" "$arch" "$FILES/$1/pesacast-server-linux-$arch" "$FILES/$1/install.sh" "$FILES/$1"
  (cd "$FILES/$1" && shasum -a 256 -- * >"$OUT/sums-$1" && mv "$OUT/sums-$1" SHA256SUMS)
}
release 9.1.0 & release 9.2.0 & release 9.3.0 & wait
cp test-install/steps.sh ../site/src/content/docs/server-other.md "$FILES/"

which=${*:-$ALL}
docker network create "$RUN" >/dev/null
cat >"$FILES/pebble.json" <<'J'
{"pebble": {"listenAddress": "0.0.0.0:14000", "managementListenAddress": "0.0.0.0:15000",
  "certificate": "/test/certs/localhost/cert.pem", "privateKey": "/test/certs/localhost/key.pem",
  "httpPort": 80, "tlsPort": 443, "ocspResponderURL": "", "externalAccountBindingRequired": false}}
J
docker create --name "$RUN-pebble" --label "$RUN" --network "$RUN" --network-alias pebble --network-alias pebble.pesacast-elsewhere.test \
  -e PEBBLE_VA_NOSLEEP=1 -e PEBBLE_WFE_NONCEREJECT=0 ghcr.io/letsencrypt/pebble:latest -config /pebble.json >/dev/null
docker cp -q "$FILES/pebble.json" "$RUN-pebble:/pebble.json"
docker cp -q "$RUN-pebble:/test/certs/pebble.minica.pem" "$FILES/issuer.crt"
docker start "$RUN-pebble" >/dev/null

image() { case $1 in debian) echo debian:13 ;; ubuntu) echo ubuntu:24.04 ;; alma) echo almalinux:10 ;; esac; }
for system in $(printf '%s\n' $which | cut -d- -f1 | sort -u); do
  docker build -q -t "pesacast-install-test:$system" --build-arg "BASE=$(image "$system")" test-install >"$OUT/build-$system" 2>&1 &
done
case $which in *docker*) docker build -q -t ghcr.io/davidamunga/pesacast-server:9.1.0 --build-arg VERSION=9.1.0 -f deploy/Dockerfile .. >"$OUT/build-image" 2>&1 & ;; esac
wait

one() {
  name=$RUN-$1
  docker run -d --name "$name" --label "$RUN" --privileged --cgroupns=private --tmpfs /run --tmpfs /tmp -v /var/lib/docker -v /var/lib/containerd \
    --network "$RUN" --network-alias "$1.pesacast.test" --network-alias "new-$1.pesacast.test" \
    "pesacast-install-test:${1%%-*}" >/dev/null
  docker cp -q "$FILES" "$name:/release"
  if [ "${1#*-}" = docker ]; then
    docker exec "$name" systemctl start docker
    docker save ghcr.io/davidamunga/pesacast-server:9.1.0 | docker exec -i "$name" docker load -q
  fi
  docker exec "$name" bash /release/steps.sh "$1"
}
failed=
for t in $which; do (set +e; (set -e; one "$t") >"$OUT/$t.log" 2>&1; echo $? >"$OUT/$t.exit") & done
wait
for t in $which; do
  if [ "$(cat "$OUT/$t.exit")" = 0 ]; then
    echo "ok      $t"
  else
    echo "FAILED  $t"
    sed 's/^/        /' "$OUT/$t.log" | tail -n 45
    failed=1
  fi
done
[ -z "$failed" ]
