#!/bin/sh
# Installs a PesaCast server on Linux, and looks after it later as the command `pesacast`.
# How and why: docs/server/setup.md and docs/adr/0028-server-installer.md
#
#   sh install.sh pay.example.co.ke
#
# The .deb and .rpm packages have it too, as /usr/bin/pesacast. There apt or dnf puts the files in place.
#
# It is plain sh, and everything runs from main on the last line, so half a download does nothing.
set -eu
umask 022

VERSION=0.2.0
RELEASES=https://github.com/davidamunga/pesacast/releases/download
RELEASE_LIST='https://api.github.com/repos/davidamunga/pesacast/releases?per_page=100'
GUIDE=https://pesacast.com/docs/server

CONF_DIR=/etc/pesacast
CONF=$CONF_DIR/install.conf         # what this script chose, one name=value on each line
SETTINGS=$CONF_DIR/pesacast.env     # the server's own settings
DATA=/var/lib/pesacast
PROGRAM=/usr/local/bin/pesacast-server
PREVIOUS=/usr/local/lib/pesacast/pesacast-server.previous
HELPER=/usr/local/bin/pesacast
UNIT=/etc/systemd/system/pesacast.service
COMPOSE_DIR=/opt/pesacast
CADDY_SITE=/etc/caddy/pesacast.caddy
MARK='# Made by the PesaCast installer'

PACKAGE=/usr/bin/pesacast
PACKAGED=no
SELF=$(readlink -f "$0" 2>/dev/null) || SELF=
# The commands in our messages start with sudo only for who uses it. A small Debian does not have it.
SUDO='sudo '
if [ "$(id -u)" = 0 ] && [ -z "${SUDO_USER:-}" ]; then SUDO=''; fi
INSTALL="${SUDO}sh install.sh"
if [ "$SELF" = "$PACKAGE" ]; then
  PACKAGED=yes
  PROGRAM=/usr/bin/pesacast-server
  INSTALL="${SUDO}pesacast install"
fi

usage() {
  cat <<EOF
Install a PesaCast server:

  $INSTALL pay.example.co.ke [options]

  --docker          Run it with Docker, in place of an ordinary Linux service. Not with the package
  --proxy <which>   How it is reached. Without this, the installer looks for itself.
                      builtin  PesaCast serves HTTPS itself. Ports 80 and 443 must be free
                      nginx    add a site to the nginx on this server
                      caddy    add a site to the Caddy on this server
                      none     listen on this server only, for a proxy or tunnel of your own
  --port <number>   The port on this server only (default: the first free one from 8080)
  --skip-dns-check  Go on when the address does not seem to point here
  --yes             Do not ask

Afterwards:

  pesacast status              What runs, and what needs attention
  pesacast logs                What the server says. Ctrl+C stops it
  pesacast setup-link          A new link to make the first account
  pesacast reset-owner         A link that sets a new password for the owner
  pesacast update [version]    Back up, then update. Goes back by itself if it does not start
  pesacast backup [folder]     Make a backup, and copy it to a folder. With - it goes to the output
  pesacast key                 Print the key that belongs to the backups. Keep it secret
  pesacast restore <file>      Put a backup back [--key <file> | --new-key]
  pesacast address <address>   Use another address
  pesacast reset               Start again with no data. The old data is kept aside
  pesacast uninstall           Remove PesaCast. Payments stay, unless you add --delete-data

These take --yes too, except where data would be deleted.
EOF
}

# ------------------------------------------------------------------------------------------------
# Talking

if [ -t 1 ]; then BOLD=$(printf '\033[1m') PLAIN=$(printf '\033[0m'); else BOLD='' PLAIN=''; fi
say() { printf '%s\n' "$*"; }
ok() { printf '  ok  %s\n' "$*"; }
warn() { printf '  !   %s\n' "$*" >&2; }
die() {
  printf '\n%s\n' "$1" >&2
  shift
  for line in "$@"; do printf '%s\n' "$line" >&2; done
  exit 1
}

YES=no
has_terminal() { (: </dev/tty) 2>/dev/null; }

# The script itself may be coming in through a pipe, so answers come from the terminal.
confirm() {
  [ "$YES" = yes ] && return 0
  has_terminal || die "This asks a question, and there is no terminal to answer in. Add --yes to go on without."
  printf '%s [y/N] ' "$1" >/dev/tty
  read -r answer </dev/tty || answer=
  case $answer in y | Y | yes | Yes | YES) return 0 ;; esac
  return 1
}

# For what cannot be undone. --yes is not enough here.
confirm_by_typing() { # the word, the question
  has_terminal || die "This has to be confirmed in a terminal."
  printf '%s\nType %s to go on: ' "$2" "$1" >/dev/tty
  read -r answer </dev/tty || answer=
  [ "$answer" = "$1" ] || die "Nothing was changed."
}

have() { command -v "$1" >/dev/null 2>&1; }

# ------------------------------------------------------------------------------------------------
# Settings. Read line by line and never run, so a strange value cannot become a command.

setting() { # file, name
  [ -f "$1" ] || return 0
  sed -n "s/^$2=//p" "$1" | tail -n 1
}

set_setting() { # file, name, value
  touch "$1"
  new=$(mktemp "$1.XXXXXX")
  grep -v "^$2=" "$1" >"$new" || true
  printf '%s=%s\n' "$2" "$3" >>"$new"
  chmod --reference="$1" "$new"
  chown --reference="$1" "$new"
  mv "$new" "$1"
}

load() {
  [ -f "$CONF" ] || die "PesaCast was not installed with this script." "How to install it: $GUIDE"
  MODE=$(setting "$CONF" MODE)
  [ "$PACKAGED$MODE" != yesdocker ] ||
    die "PesaCast runs here with Docker, so this package does nothing. Remove the package, and use: ${SUDO}$HELPER"
  PROXY=$(setting "$CONF" PROXY)
  ADDRESS=$(setting "$CONF" ADDRESS)
  PORT=$(setting "$CONF" PORT)
}

check_address() {
  case $1 in
    http://* | https://* | */*) die "Give only the name, without https:// or a path, like pay.example.co.ke" ;;
  esac
  printf '%s' "$1" | grep -Eq '^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z][a-z0-9-]{0,61}[a-z0-9]$' ||
    die "\"$1\" is not a domain name in lower case, like pay.example.co.ke"
}

check_version() {
  printf '%s' "$1" | grep -Eq '^[0-9]+\.[0-9]+\.[0-9]+$' || die "\"$1\" is not a version, like 0.2.0"
}

# ------------------------------------------------------------------------------------------------
# What is on this computer

need_root() {
  [ "$(id -u)" = 0 ] || die "This needs administrator rights. Put sudo in front of the command."
}

check_system() {
  [ "$(uname -s)" = Linux ] || die "This installer is for Linux. For other computers, see $GUIDE"
  case $(uname -m) in
    x86_64 | amd64) ARCH=amd64 ;;
    aarch64 | arm64) ARCH=arm64 ;;
    *) die "PesaCast has no download for this processor ($(uname -m)). It needs 64-bit Intel, AMD or ARM." ;;
  esac
  for tool in curl sha256sum ss getent; do
    have $tool || die "The command $tool is missing. Install it first (ss is in iproute2 or iproute)."
  done
  if [ "$MODE" = docker ]; then
    have docker || die "Docker is not installed. Install it first: https://docs.docker.com/engine/install/" \
      "Or leave out --docker: PesaCast does not need it."
    docker info >/dev/null 2>&1 || die "Docker is installed, but it is not running."
    compose=$(docker compose version --short 2>/dev/null | sed 's/^v//') || compose=
    at_least "${compose:-0}" 2.23.1 || die "Docker Compose 2.23.1 or newer is needed. This is ${compose:-missing}."
  else
    { [ -d /run/systemd/system ] && have systemctl && have runuser; } ||
      die "This system does not use systemd. Install Docker, and run this again with --docker."
  fi
}

at_least() { # a version, the lowest that is good
  [ "$(printf '%s\n%s\n' "$1" "$2" | sort -V | head -n 1)" = "$2" ]
}

# The programs that listen on a port, once each.
on_port() {
  ss -H -ltnp "sport = :$1" 2>/dev/null | sed '/users:/!s/.*/"another program"/; s/.*users:((\(.*\))).*/\1/' |
    awk '{ gsub(/\),\(/, "\n"); print }' | sed 's/^"\([^"]*\)".*/\1/' | sort -u
}

free_port() {
  for p in $(seq 8080 8099); do
    if [ -z "$(on_port "$p")" ]; then
      echo "$p"
      return
    fi
  done
  die "Ports 8080 to 8099 are all in use. Choose another with --port."
}

# Ours do not count: this may be a second run.
choose_proxy() {
  owners=$( (on_port 80; on_port 443) | sort -u | grep -vx pesacast-server | paste -sd ' ' - || true)
  if [ "$MODE" = docker ] && [ "$(setting "$CONF" PROXY)" = builtin ]; then owners=; fi
  if [ -n "$PROXY" ]; then
    if [ "$PROXY" = builtin ] && [ -n "$owners" ]; then
      die "Ports 80 and 443 must be free for this, but they are used by: $owners"
    fi
    return
  fi
  case $owners in
    '') PROXY=builtin ;;
    nginx) PROXY=nginx ;;
    caddy) PROXY=caddy ;;
    *)
      die "Ports 80 and 443 are already used by: $owners" "" \
        "The installer can add PesaCast to nginx or Caddy by itself, but not to this. Nothing was changed." \
        "Run it again with --proxy none, and then connect your own web server or tunnel:" \
        "$GUIDE#beside-another-web-server"
      ;;
  esac
}

# The older way, by hand with Docker, uses the same project name.
check_older_install() {
  [ -f "$CONF" ] && return
  have docker || return 0
  found=$(docker ps -aq --filter label=com.docker.compose.project=pesacast 2>/dev/null | head -n 1) || found=
  [ -n "$found" ] || return 0
  where=$(docker inspect -f '{{index .Config.Labels "com.docker.compose.project.working_dir"}}' "$found")
  die "PesaCast already runs here with Docker, from the folder $where" "" \
    "Nothing was changed. Update it there, or move it to this installer first:" \
    "$GUIDE#move-from-docker-compose"
}

own_addresses() {
  ip -o addr show scope global 2>/dev/null | awk '{ sub("/.*", "", $4); print $4 }'
}

# The issuer allows only a few failures an hour, so a wrong address is found here first.
check_dns() {
  [ "$PROXY" = none ] && return
  points_to=$(getent ahosts "$ADDRESS" | awk '{ print $1 }' | sort -u) || points_to=
  if [ -z "$points_to" ]; then
    dns_problem "$ADDRESS does not exist in the DNS yet."
    return
  fi
  case $points_to in 127.* | ::1)
    warn "$ADDRESS is this computer's own name, so its DNS record could not be checked."
    return ;;
  esac
  mine=$(own_addresses)
  wrong=
  for a in $points_to; do echo "$mine" | grep -qxF "$a" || wrong="$wrong $a"; done
  if [ -n "$wrong" ]; then
    # Behind a cloud's network a server does not know its public address. Cloudflare says what it sees.
    seen=$(curl -4 -fsS -m 8 https://1.1.1.1/cdn-cgi/trace 2>/dev/null | sed -n 's/^ip=//p') || seen=
    left=
    for a in $wrong; do [ "$a" = "$seen" ] || left="$left $a"; done
    wrong=$left
  fi
  if [ -n "$wrong" ]; then
    dns_problem "$ADDRESS points to$wrong, which is not this server${seen:+ ($seen)}."
    return
  fi
  ok "$ADDRESS points to this server"
}

dns_problem() {
  if [ "$SKIP_DNS" = yes ]; then
    warn "$1 Going on, as you asked."
    return
  fi
  die "$1" "" \
    "Where you manage your domain, add an A record with this server's IPv4 address. Remove an AAAA record" \
    "that points elsewhere. At Cloudflare, set the record to \"DNS only\". A new record can take a few minutes." \
    "Then run this again. If you are sure that it is right, add --skip-dns-check."
}

# ------------------------------------------------------------------------------------------------
# Downloads

WORK=
cleanup() { [ -z "$WORK" ] || rm -rf "$WORK"; }

work_folder() {
  [ -n "$WORK" ] && return
  WORK=$(mktemp -d)
  trap cleanup EXIT
  trap 'exit 130' INT TERM
}

# PESACAST_FROM is a folder with the files of a release, for a server without internet and for tests.
fetch() { # version, file
  if [ -n "${PESACAST_FROM:-}" ]; then
    from=$PESACAST_FROM
    [ ! -d "$from/$1" ] || from=$from/$1 # it can have a folder for each version
    cp "$from/$2" "$WORK/$2" || die "$from has no $2."
    return
  fi
  curl -fsSL --proto '=https' --retry 3 -o "$WORK/$2" "$RELEASES/pesacast-server@$1/$2" ||
    die "Could not download $2 of version $1." "If the internet works here, that version may not have it: only 0.2.0 and newer do."
}

fetch_checked() { # version, file
  fetch "$1" SHA256SUMS
  fetch "$1" "$2"
  released=$(awk -v f="$2" '$2 == f { print $1 }' "$WORK/SHA256SUMS")
  got=$(sha256sum "$WORK/$2" | awk '{ print $1 }')
  { [ -n "$released" ] && [ "$released" = "$got" ]; } || die "$2 is not the file that was released. Nothing was installed."
}

latest_version() {
  if [ -n "${PESACAST_FROM:-}" ]; then
    setting "$PESACAST_FROM/install.sh" VERSION
    return
  fi
  curl -fsSL -m 20 --proto '=https' "$RELEASE_LIST" 2>/dev/null |
    sed -n 's/.*"tag_name": *"pesacast-server@\([0-9]*\.[0-9]*\.[0-9]*\)".*/\1/p' | sort -V | tail -n 1
}

# ------------------------------------------------------------------------------------------------
# The server, as a Linux service or with Docker

compose() { docker compose --project-directory "$COMPOSE_DIR" "$@"; }

# Runs a command of the server itself, with its settings and never as root.
server() {
  if [ "$MODE" = docker ]; then
    compose exec -T server pesacast-server "$@"
    return
  fi
  (
    while IFS= read -r line; do
      case $line in PESACAST_*=*) export "${line?}" ;; esac
    done <"$SETTINGS"
    cd "$DATA"
    exec runuser -u pesacast -- "$PROGRAM" "$@"
  )
}

start() {
  if [ "$MODE" = docker ]; then
    compose up -d --quiet-pull
  else
    systemctl reset-failed pesacast 2>/dev/null || true # or systemd refuses after a few quick starts
    systemctl restart pesacast
  fi
}

stop() {
  if [ "$MODE" = docker ]; then compose stop server; else systemctl stop pesacast; fi
}

# A new version can need minutes to update a large database, and must not be stopped in the middle. So
# this gives up early only when the server keeps stopping by itself.
wait_until_healthy() {
  for second in $(seq 1 600); do
    server health >/dev/null 2>&1 && return 0
    [ "$(times_stopped)" -lt 3 ] || return 1
    [ "$second" != 20 ] || say "  Still starting. Updating a large database can take some minutes..."
    sleep 1
  done
  return 1
}

times_stopped() {
  if [ "$MODE" = docker ]; then
    id=$(compose ps -aq server 2>/dev/null) || id=
    [ -n "$id" ] || { echo 3; return; } # it was not even made
    docker inspect -f '{{if eq .State.Status "created"}}3{{else}}{{.RestartCount}}{{end}}' "$id"
  else
    n=$(systemctl show -p NRestarts --value pesacast 2>/dev/null) || n=
    echo "${n:-0}"
  fi
}

show_problem() {
  say "" >&2
  say "The last lines that the server wrote:" >&2
  # A setup link is a secret until it is used.
  if [ "$MODE" = docker ]; then compose logs --no-log-prefix -n 15 server; else journalctl -u pesacast -n 15 --no-pager -o cat; fi 2>&1 |
    sed 's/#.*$/#(hidden)/' >&2
}

uses_postgres() {
  if [ "$MODE" = docker ]; then
    [ -n "$(setting "$COMPOSE_DIR/.env" PESACAST_DATABASE_URL)" ]
  else
    [ -n "$(setting "$SETTINGS" PESACAST_DATABASE_URL)" ]
  fi
}

write_unit() {
  rights='CapabilityBoundingSet='
  if [ "$PROXY" = builtin ]; then
    rights='AmbientCapabilities=CAP_NET_BIND_SERVICE
CapabilityBoundingSet=CAP_NET_BIND_SERVICE'
  fi
  cat >"$UNIT" <<EOF
$MARK. Settings are in $SETTINGS
[Unit]
Description=PesaCast server
Documentation=$GUIDE
After=network-online.target
Wants=network-online.target

[Service]
User=pesacast
Group=pesacast
EnvironmentFile=$SETTINGS
ExecStart=$PROGRAM serve
Restart=always
RestartSec=5
TimeoutStopSec=20
StateDirectory=pesacast
StateDirectoryMode=0700
UMask=0077

# It may write its own data, use the network, and nothing else.
$rights
NoNewPrivileges=yes
ProtectSystem=strict
ProtectHome=yes
PrivateTmp=yes
PrivateDevices=yes
ProtectClock=yes
ProtectHostname=yes
ProtectControlGroups=yes
ProtectKernelLogs=yes
ProtectKernelModules=yes
ProtectKernelTunables=yes
RestrictAddressFamilies=AF_INET AF_INET6 AF_UNIX
RestrictNamespaces=yes
RestrictRealtime=yes
RestrictSUIDSGID=yes
LockPersonality=yes
MemoryDenyWriteExecute=yes
SystemCallArchitectures=native
SystemCallFilter=@system-service
SystemCallErrorNumber=EPERM

[Install]
WantedBy=multi-user.target
EOF
  systemctl daemon-reload
}

write_settings() {
  if [ "$MODE" = docker ]; then
    set_setting "$COMPOSE_DIR/.env" PESACAST_DOMAIN "$ADDRESS"
    old=$(setting "$COMPOSE_DIR/.env" COMPOSE_PROFILES | tr ',' '\n' | grep -vxE 'domain|tunnel' | tr '\n' ',' | sed 's/,$//') || old=
    if [ "$PROXY" = builtin ]; then
      set_setting "$COMPOSE_DIR/.env" COMPOSE_PROFILES "domain${old:+,$old}"
      rm -f "$COMPOSE_DIR/compose.override.yaml"
    else
      set_setting "$COMPOSE_DIR/.env" COMPOSE_PROFILES "$old"
      cat >"$COMPOSE_DIR/compose.override.yaml" <<EOF
$MARK: the web server on this computer reaches PesaCast here.
services:
  server:
    ports:
      - "127.0.0.1:$PORT:8080"
EOF
    fi
    return
  fi
  if [ ! -f "$SETTINGS" ]; then
    printf '%s\n' "$MARK. After a change: systemctl restart pesacast" \
      "# All settings: https://github.com/davidamunga/pesacast/blob/main/server/README.md#settings" >"$SETTINGS"
  fi
  chown root:pesacast "$SETTINGS"
  chmod 640 "$SETTINGS"
  set_setting "$SETTINGS" PESACAST_PUBLIC_URL "https://$ADDRESS"
  set_setting "$SETTINGS" PESACAST_LISTEN "127.0.0.1:$PORT"
  set_setting "$SETTINGS" PESACAST_DATA_DIR "$DATA"
  if [ "$PROXY" = builtin ]; then
    set_setting "$SETTINGS" PESACAST_HTTPS true
    [ -z "${PESACAST_ACME_DIRECTORY:-}" ] || set_setting "$SETTINGS" PESACAST_ACME_DIRECTORY "$PESACAST_ACME_DIRECTORY"
  else
    set_setting "$SETTINGS" PESACAST_HTTPS false
  fi
}

install_program() {
  if [ "$MODE" = docker ]; then
    mkdir -p "$COMPOSE_DIR"
    cp "$WORK/compose.yaml" "$COMPOSE_DIR/compose.yaml"
    [ -f "$COMPOSE_DIR/.env" ] || install -m 600 "$WORK/env.example" "$COMPOSE_DIR/.env"
    set_setting "$COMPOSE_DIR/.env" PESACAST_VERSION "$VERSION"
    return
  fi
  if ! getent passwd pesacast >/dev/null; then
    shell=$(command -v nologin || echo /bin/false)
    useradd --system --user-group --home-dir "$DATA" --no-create-home --shell "$shell" pesacast
  fi
  mkdir -p "$DATA"
  chown -R pesacast:pesacast "$DATA"
  chmod 700 "$DATA"
  [ "$PACKAGED" = no ] || return 0
  # A new file in place of the old one, because a running program cannot be written over.
  install -m 755 "$WORK/pesacast-server-linux-$ARCH" "$PROGRAM.new"
  mv -f "$PROGRAM.new" "$PROGRAM"
  ! have restorecon || restorecon "$PROGRAM" || true
}

install_helper() {
  [ "$PACKAGED" = no ] || return 0
  install -m 755 "$WORK/install.sh" "$HELPER.new"
  mv -f "$HELPER.new" "$HELPER"
  # On Red Hat's relatives, sudo does not look in /usr/local/bin.
  if [ ! -e "$PACKAGE" ] && grep -qs '^Defaults.*secure_path' /etc/sudoers &&
    ! grep -q '^Defaults.*secure_path.*/usr/local/bin' /etc/sudoers; then
    ln -s "$HELPER" "$PACKAGE"
  fi
}

# What the script put in place, when a package or nothing comes after it.
remove_own_files() {
  rm -rf "$(dirname "$PREVIOUS")"
  rm -f /usr/local/bin/pesacast-server /usr/local/bin/pesacast-server.new "$HELPER"
  [ ! -L "$PACKAGE" ] || rm -f "$PACKAGE"
}

# ------------------------------------------------------------------------------------------------
# The package

package_is_installed() { [ -f "$PACKAGE" ] && [ ! -L "$PACKAGE" ]; }
is_deb() { have dpkg && dpkg -s pesacast-server >/dev/null 2>&1; }

package_file() { # version
  if is_deb; then
    echo "pesacast-server_$1-1_$ARCH.deb"
  else
    echo "pesacast-server-$1-1.$(uname -m).rpm"
  fi
}

# Not with apt or dnf: everything it needs is there already, and going back must work without internet.
put_package() { # version. The package restarts the server, with after_package
  export PESACAST_UPDATING=yes # which leaves the waiting to us
  if is_deb; then
    dpkg -i "$WORK/$(package_file "$1")"
  else
    rpm -U --oldpackage --replacepkgs "$WORK/$(package_file "$1")"
  fi >"$WORK/package.log" 2>&1 || {
    tail -n 12 "$WORK/package.log" >&2
    return 1
  }
}

update_package() { # the version that runs now
  # The old one first, or there would be no way back.
  fetch_checked "$1" "$(package_file "$1")"
  fetch_checked "$want" "$(package_file "$want")"
  ok "Downloaded version $want, and it is the released one"
  back_up_first
  if ! put_package "$want"; then
    put_package "$1" || true
    die "The package of version $want could not be installed. See: ${SUDO}pesacast status"
  fi
  if ! wait_until_healthy; then
    show_problem
    warn "Version $want did not start. Going back to $1."
    put_package "$1" || die "Version $1 could not be put back. Install its package yourself: $GUIDE#install-it"
    wait_until_healthy || die "Version $1 does not start either. See: ${SUDO}pesacast logs"
    die "Version $1 runs again. No payments were lost."
  fi
  ok "PesaCast $want runs. Phones send what came in meanwhile"
}

# The package runs this after apt or dnf put new files in place, also over an install by the script.
after_package() {
  if [ "$(setting "$CONF" MODE)" = docker ]; then
    warn "PesaCast runs here with Docker, so this package does nothing. Remove it."
    return
  fi
  load
  remove_own_files
  before=$(setting "$CONF" VERSION)
  [ "$before" = "$VERSION" ] || set_setting "$CONF" PREVIOUS "$before"
  set_setting "$CONF" VERSION "$VERSION"
  [ -d /run/systemd/system ] || return 0
  write_unit
  start
  [ -z "${PESACAST_UPDATING:-}" ] || return 0
  # apt and dnf cannot be used from here, so going back is one command for the owner.
  if wait_until_healthy; then
    ok "PesaCast $VERSION runs"
  else
    warn "PesaCast $VERSION does not start, so no payments arrive. Phones keep them for now."
    how_to_go_back >&2
  fi
}

how_to_go_back() {
  before=$(setting "$CONF" PREVIOUS)
  [ "$PACKAGED" = no ] || [ -z "$before" ] || say "      To go back to the version before: ${SUDO}pesacast update $before"
}

fetch_program() {
  if [ "$MODE" = docker ]; then
    fetch_checked "$VERSION" compose.yaml
    fetch_checked "$VERSION" env.example
  else
    fetch_checked "$VERSION" "pesacast-server-linux-$ARCH"
  fi
  fetch_checked "$VERSION" install.sh
}

# ------------------------------------------------------------------------------------------------
# The web server in front

reload_nginx() { systemctl reload nginx 2>/dev/null || nginx -s reload; }
reload_caddy() { systemctl reload caddy; }

# Looks only, so that a problem is found before anything is changed.
check_proxy() {
  case $PROXY in
    nginx)
      have nginx || die "nginx is not installed on this server. If it runs in a container, use --proxy none."
      nginx -t >/dev/null 2>&1 || die "nginx has a mistake in its own settings already. Run: ${SUDO}nginx -t" "Nothing was changed."
      other=$(nginx -T 2>/dev/null | awk -v name="$ADDRESS" -v ours=/pesacast.conf: '
        /^# configuration file / { file = $4 }
        index(file, ours) == 0 {
          sub(/#.*/, "")
          parts = split($0, part, /[;{}]/)
          for (p = 1; p <= parts; p++) {
            words = split(part[p], word)
            for (w = 2; word[1] == "server_name" && w <= words; w++)
              if (word[w] == name) { sub(":$", "", file); print file; exit }
          }
        }')
      [ -z "$other" ] || die "nginx already has a site for $ADDRESS, in $other" "Remove it, or use another address. Nothing was changed."
      if have getenforce && [ "$(getenforce)" = Enforcing ] && [ "$(getsebool httpd_can_network_connect 2>/dev/null)" != "httpd_can_network_connect --> on" ]; then
        die "SELinux does not let nginx pass visitors on to other programs. Allow it, and run this again:" "" \
          "  ${SUDO}setsebool -P httpd_can_network_connect 1" "" "It counts for all sites in nginx. Nothing was changed."
      fi
      ;;
    caddy)
      { have caddy && [ -f /etc/caddy/Caddyfile ] && systemctl is-active --quiet caddy; } ||
        die "Caddy does not run as a service with /etc/caddy/Caddyfile here. Use --proxy none, and add PesaCast to it yourself:" \
          "$GUIDE#beside-another-web-server"
      ! grep -vE '^[[:space:]]*#' /etc/caddy/Caddyfile | grep -qwF "$ADDRESS" ||
        die "Caddy already has a site for $ADDRESS, in /etc/caddy/Caddyfile" "Remove it, or use another address. Nothing was changed."
      caddy_is_valid || die "Caddy has a mistake in its own settings already. Run: caddy validate --config /etc/caddy/Caddyfile" "Nothing was changed."
      ;;
  esac
}

# As Caddy's own user, because checking can make log files, which root would then own.
caddy_is_valid() {
  if getent passwd caddy >/dev/null; then
    (cd / && HOME=$(getent passwd caddy | cut -d: -f6) runuser -u caddy -- caddy validate --config /etc/caddy/Caddyfile --adapter caddyfile >/dev/null 2>&1)
  else
    caddy validate --config /etc/caddy/Caddyfile --adapter caddyfile >/dev/null 2>&1
  fi
}

add_nginx() {
  site=$(setting "$CONF" SITE)
  # Certbot has written the certificate into it already.
  if [ -n "$site" ] && [ -f "$site" ] && grep -q "server_name $ADDRESS;" "$site"; then
    sed -i "s|proxy_pass http://127.0.0.1:[0-9]*;|proxy_pass http://127.0.0.1:$PORT;|" "$site"
    nginx -t >/dev/null 2>&1 || die "nginx does not accept $site any more. Run: ${SUDO}nginx -t"
    reload_nginx
  else
    v6=
    [ ! -f /proc/net/if_inet6 ] || v6='    listen [::]:80;'
    site=
    for folder in conf.d sites-enabled; do
      [ -d "/etc/nginx/$folder" ] || continue
      try=/etc/nginx/$folder/pesacast.conf
      cat >"$try" <<EOF
$MARK
server {
    listen 80;
$v6
    server_name $ADDRESS;

    client_max_body_size 2m;

    # Never add a redirect or a login page here: the phone deletes a payment that is redirected.
    location / {
        proxy_pass http://127.0.0.1:$PORT;
        proxy_http_version 1.1;
        proxy_set_header Connection "";
        proxy_set_header Host \$host;
        # In place of what the visitor sent, which could be anything.
        proxy_set_header X-Forwarded-For \$remote_addr;
        proxy_set_header X-Forwarded-Proto \$scheme;
        # Payments shows new ones over a connection that stays open.
        proxy_read_timeout 1h;
    }
}
EOF
      # Not every nginx reads both folders.
      if nginx -t >/dev/null 2>&1 && nginx -T 2>/dev/null | grep -qF "# configuration file $try:"; then
        site=$try
        break
      fi
      rm -f "$try"
    done
    [ -n "$site" ] || die "nginx does not read /etc/nginx/conf.d or sites-enabled, or did not accept the site." \
      "Your other sites were not changed. Use --proxy none, and add PesaCast to nginx yourself."
    set_setting "$CONF" SITE "$site"
    reload_nginx
  fi
  ok "nginx has a site for PesaCast, in $site"
  get_nginx_certificate
}

get_nginx_certificate() {
  if ! have certbot || ! certbot plugins 2>/dev/null | grep -q '^\* nginx'; then
    say "  Installing Certbot, which gets the certificate for nginx..."
    if have apt-get; then
      apt-get update -qq >/dev/null && DEBIAN_FRONTEND=noninteractive apt-get install -y -qq certbot python3-certbot-nginx >/dev/null
    elif have dnf; then
      # On Red Hat's relatives it is in their extra packages, EPEL.
      dnf install -y -q certbot python3-certbot-nginx >/dev/null 2>&1 ||
        { dnf install -y -q epel-release >/dev/null && dnf install -y -q certbot python3-certbot-nginx >/dev/null; }
    else
      false
    fi || die "Could not install Certbot with its nginx plugin. Install both, and run this again: https://certbot.eff.org"
  fi
  [ -e "/etc/letsencrypt/renewal/$ADDRESS.conf" ] || set_setting "$CONF" CERTIFICATE "$ADDRESS"
  # Browsers are sent on to https. A phone only ever uses https.
  set -- --nginx -d "$ADDRESS" --cert-name "$ADDRESS" --non-interactive --agree-tos --register-unsafely-without-email --redirect --keep-until-expiring
  [ -z "${PESACAST_ACME_DIRECTORY:-}" ] || set -- "$@" --server "$PESACAST_ACME_DIRECTORY"
  certbot "$@" >"$WORK/certbot.log" 2>&1 || {
    tail -n 12 "$WORK/certbot.log" >&2
    die "Certbot could not get a certificate for $ADDRESS. Its reason is above." \
      "PesaCast is installed, but it is not reachable yet. Correct the reason, and run the installer again."
  }
  ok "Certbot got a certificate, and renews it"
}

add_caddy() {
  cat >"$CADDY_SITE" <<EOF
$MARK
# Never add a redirect or a login page here: the phone deletes a payment that is redirected.
$ADDRESS {
	reverse_proxy 127.0.0.1:$PORT
}
EOF
  chmod 644 "$CADDY_SITE"
  if ! grep -qxF "import $CADDY_SITE" /etc/caddy/Caddyfile; then
    cp -p /etc/caddy/Caddyfile "$WORK/Caddyfile"
    printf '\nimport %s\n' "$CADDY_SITE" >>/etc/caddy/Caddyfile
    if ! caddy_is_valid; then
      cat "$WORK/Caddyfile" >/etc/caddy/Caddyfile
      rm -f "$CADDY_SITE"
      die "Caddy did not accept a second site, so its settings were put back." \
        "A Caddyfile without { } around its site can only have one. Add them, and run this again."
    fi
  fi
  reload_caddy || die "Caddy did not accept the new settings. Run: journalctl -u caddy -n 20"
  ok "Caddy has a site for PesaCast, in $CADDY_SITE"
}

remove_proxy() {
  case $PROXY in
    nginx)
      site=$(setting "$CONF" SITE)
      certificate=$(setting "$CONF" CERTIFICATE)
      if [ -n "$site" ] && [ -f "$site" ]; then
        rm -f "$site"
        if nginx -t >/dev/null 2>&1; then reload_nginx || true; else warn "nginx has a mistake in its settings: ${SUDO}nginx -t"; fi
        ok "nginx no longer has a site for PesaCast"
      fi
      if [ -n "$certificate" ] && have certbot; then
        certbot delete --cert-name "$certificate" --non-interactive >/dev/null 2>&1 || true
      fi
      set_setting "$CONF" SITE ""
      set_setting "$CONF" CERTIFICATE ""
      ;;
    caddy)
      if grep -qxF "import $CADDY_SITE" /etc/caddy/Caddyfile 2>/dev/null; then
        grep -vxF "import $CADDY_SITE" /etc/caddy/Caddyfile >"$WORK/Caddyfile" || true
        cat "$WORK/Caddyfile" >/etc/caddy/Caddyfile
        rm -f "$CADDY_SITE"
        reload_caddy || warn "Caddy did not accept its settings: journalctl -u caddy -n 20"
        ok "Caddy no longer has a site for PesaCast"
      fi
      ;;
  esac
}

firewall() { # open or close
  if have ufw && ufw status 2>/dev/null | grep -q '^Status: active'; then
    if [ "$1" = close ]; then
      ufw delete allow proto tcp to any port 80,443 >/dev/null
    elif ! ufw status | grep -qE '^80,443/tcp +ALLOW'; then
      ufw allow proto tcp to any port 80,443 comment PesaCast >/dev/null
      set_setting "$CONF" FIREWALL ufw
      ok "The firewall (ufw) lets in ports 80 and 443"
    fi
  elif have firewall-cmd && firewall-cmd --state >/dev/null 2>&1; then
    for service in http https; do
      if [ "$1" = close ]; then
        firewall-cmd -q --permanent --remove-service=$service
      elif ! firewall-cmd -q --query-service=$service; then
        firewall-cmd -q --permanent --add-service=$service
        set_setting "$CONF" FIREWALL firewalld
      fi
    done
    firewall-cmd -q --reload
    [ "$1" = close ] || ok "The firewall (firewalld) lets in ports 80 and 443"
  fi
}

connect_proxy() {
  case $PROXY in
    builtin) firewall open ;;
    nginx) add_nginx ;;
    caddy) add_caddy ;;
  esac
}

reaches_https() { # asks this computer, because some networks cannot reach their own public address
  curl -fsS -m 20 -o /dev/null --resolve "$ADDRESS:443:127.0.0.1" "https://$ADDRESS/healthz" 2>/dev/null
}

wait_for_https() {
  [ "$PROXY" = none ] && return 0
  for _ in $(seq 1 30); do
    if reaches_https; then
      ok "https://$ADDRESS works"
      return 0
    fi
    sleep 2
  done
  [ "$PROXY" != builtin ] || show_problem
  warn "https://$ADDRESS does not work yet. PesaCast keeps trying to get its certificate."
  warn "Check that ports 80 and 443 are open at the company you rent from. Then see: pesacast status"
}

# ------------------------------------------------------------------------------------------------
# Commands

install_pesacast() {
  check_address "$ADDRESS"
  [ "$PACKAGED$MODE" != yesdocker ] || die "The package is for a Linux service. For Docker, see $GUIDE#other-ways-to-install"
  if [ -f "$CONF" ]; then
    asked_mode=$MODE asked_proxy=$PROXY asked_port=$PORT asked_address=$ADDRESS
    load
    [ "$ADDRESS" = "$asked_address" ] || die "PesaCast is already installed here, at $ADDRESS." "To change that: ${SUDO}pesacast address $asked_address"
    [ "${asked_mode:-$MODE} ${asked_proxy:-$PROXY}" = "$MODE $PROXY" ] ||
      die "PesaCast is already installed here in another way ($MODE, $PROXY)." "Uninstall it first. Your payments stay: ${SUDO}pesacast uninstall"
    PORT=${asked_port:-$PORT}
    installed=$(setting "$CONF" VERSION)
    at_least "$VERSION" "${installed:-0}" || die "Version $installed is installed, which is newer than this installer ($VERSION)."
    say "PesaCast is already installed. This checks and repairs it."
  fi
  MODE=${MODE:-service}
  say ""
  say "${BOLD}Looking at this server${PLAIN}"
  check_system
  check_older_install
  choose_proxy
  check_proxy
  check_dns
  PORT=${PORT:-$(free_port)}

  say ""
  say "${BOLD}This will be done${PLAIN}"
  if [ "$MODE" = docker ]; then
    say "  - Run PesaCast $VERSION with Docker, from $COMPOSE_DIR"
  else
    say "  - Install PesaCast $VERSION as a service with a user of its own. Its data goes in $DATA"
  fi
  case $PROXY in
    builtin) say "  - Serve https://$ADDRESS on ports 80 and 443, also in this server's firewall if it has one" ;;
    nginx)
      say "  - Add a site for $ADDRESS to nginx. Your other sites stay as they are"
      have certbot || say "  - Install Certbot, which gets the certificate"
      ;;
    caddy) say "  - Add a site for $ADDRESS to Caddy. Your other sites stay as they are" ;;
    none) say "  - Listen on 127.0.0.1:$PORT only. You connect your own web server or tunnel" ;;
  esac
  [ "$PROXY" = none ] || say "  - Get a certificate from Let's Encrypt, which means accepting its terms: https://letsencrypt.org/repository/"
  [ "$MODE" = docker ] || [ ! -f "$DATA/pesacast.db" ] || say "  - Use the payments that are already in $DATA"
  say ""
  confirm "Go on?" || die "Nothing was changed."

  say ""
  say "${BOLD}Installing${PLAIN}"
  work_folder
  if [ "$PACKAGED" = no ]; then
    fetch_program
    ok "Downloaded version $VERSION, and it is the released one"
  fi
  mkdir -p "$CONF_DIR"
  set_setting "$CONF" MODE "$MODE"
  set_setting "$CONF" PROXY "$PROXY"
  set_setting "$CONF" ADDRESS "$ADDRESS"
  set_setting "$CONF" PORT "$PORT"
  install_program
  install_helper
  write_settings
  if [ "$MODE" = service ]; then
    write_unit
    systemctl enable -q pesacast
  fi
  start || true
  if ! wait_until_healthy; then
    show_problem
    die "PesaCast was installed, but it did not start. The reason should be above." \
      "Run the installer again after you correct it, or remove it: ${SUDO}pesacast uninstall"
  fi
  set_setting "$CONF" VERSION "$VERSION"
  ok "PesaCast runs, and starts again with the server"
  connect_proxy
  wait_for_https

  say ""
  if link=$(server setup-link 2>/dev/null) && [ -n "$link" ]; then
    say "$link"
    say ""
    say "Next, you need the PesaCast app on the phone that gets the M-PESA messages:"
    say "  https://pesacast.com/docs/phone"
  else
    say "PesaCast is already set up. Sign in at https://$ADDRESS"
  fi
  if [ "$PROXY" = none ]; then
    say ""
    say "First connect your web server or tunnel to http://127.0.0.1:$PORT. How: $GUIDE#beside-another-web-server"
  fi
  say ""
  say "To see how it is doing: ${SUDO}pesacast status"
  say "To see everything else it can do: pesacast help"
}

show_status() {
  load
  bad=0
  problem() { bad=1; warn "$@"; }
  version=$(setting "$CONF" VERSION)
  say "${BOLD}PesaCast $version at https://$ADDRESS${PLAIN} ($MODE, $PROXY)"
  if server health >/dev/null 2>&1; then ok "The server and its database answer"; else problem "The server does not answer. See: ${SUDO}pesacast logs"; how_to_go_back; fi
  if [ "$PROXY" != none ]; then
    if reaches_https; then
      ends=$(curl -sv -m 20 -o /dev/null --resolve "$ADDRESS:443:127.0.0.1" "https://$ADDRESS/healthz" 2>&1 | sed -n 's/^\* *expire date: //p')
      ok "HTTPS works${ends:+. The certificate is good until $ends, and is renewed before}"
    else
      problem "HTTPS does not work"
      [ "$PROXY" != builtin ] || [ "$MODE" = docker ] ||
        journalctl -u pesacast -n 200 --no-pager -o cat 2>/dev/null | sed -n 's/.*could not get a certificate.*problem="\([^"]*\)".*/      \1/p' | tail -n 1 >&2
    fi
  fi
  if uses_postgres; then
    say "      Your Postgres makes the backups, not PesaCast"
  elif [ "$MODE" = service ]; then
    last=$(find "$DATA/backups" -name 'pesacast-*.db' 2>/dev/null | sort | tail -n 1)
    if [ -n "$last" ]; then ok "The last backup is $(basename "$last"). Copy it to another computer too"; else say "      There is no backup yet. One is made every night"; fi
  fi
  folder=$DATA
  [ "$MODE" = service ] || folder=$COMPOSE_DIR
  full=$(df -P "$folder" | awk 'NR == 2 { sub("%", "", $5); print $5 }')
  if [ "$full" -ge 90 ]; then problem "The disk is $full% full"; else ok "The disk is $full% full"; fi
  newest=$(latest_version) || newest=
  if [ -z "$newest" ]; then
    say "      Could not look for a newer version"
  elif at_least "$version" "$newest"; then
    ok "This is the newest version"
  else
    say "      Version $newest is out. To update: ${SUDO}pesacast update"
  fi
  return $bad
}

update() {
  load
  check_system
  work_folder
  want=${1:-$(latest_version)}
  [ -n "$want" ] || die "Could not find out what the newest version is. Try again later, or name one: pesacast update 0.2.0"
  check_version "$want"
  now=$(setting "$CONF" VERSION)
  if [ "$want" = "$now" ]; then
    say "Version $now is the newest."
    if [ "$MODE" = docker ] && [ "$PROXY" = builtin ]; then
      compose pull -q caddy && compose up -d
      ok "Caddy is up to date too"
    fi
    return
  fi
  say "PesaCast $now will become $want."
  say "What changed: https://github.com/davidamunga/pesacast/blob/main/server/CHANGELOG.md"
  confirm "Go on?" || die "Nothing was changed."
  if [ "$PACKAGED" = yes ]; then
    update_package "$now"
    return
  fi
  # The new version's own script does the rest, because it knows what the new version needs.
  fetch_checked "$want" install.sh
  sh "$WORK/install.sh" finish-update "$now"
}

back_up_first() {
  if uses_postgres; then
    warn "The database is Postgres, so no backup is made here."
  elif server backup >/dev/null 2>&1; then
    ok "Made a backup"
  elif server health >/dev/null 2>&1; then
    die "Could not make a backup first, so nothing was changed. See: ${SUDO}pesacast logs"
  else
    warn "The version that is here now does not run, so it could not make a backup."
  fi
}

finish_update() { # the version that runs now
  load
  check_system
  work_folder
  fetch_program
  ok "Downloaded version $VERSION, and it is the released one"
  back_up_first
  if [ "$MODE" = docker ]; then
    cp "$COMPOSE_DIR/compose.yaml" "$WORK/compose.yaml.old"
    install_program
    compose pull -q || {
      cp "$WORK/compose.yaml.old" "$COMPOSE_DIR/compose.yaml"
      set_setting "$COMPOSE_DIR/.env" PESACAST_VERSION "$1"
      die "Could not download the new image. Version $1 still runs."
    }
  else
    mkdir -p "$(dirname "$PREVIOUS")"
    cp -p "$PROGRAM" "$PREVIOUS"
    install_program
    write_unit
  fi
  start || true
  if ! wait_until_healthy; then
    show_problem
    warn "Version $VERSION did not start. Going back to $1."
    if [ "$MODE" = docker ]; then
      cp "$WORK/compose.yaml.old" "$COMPOSE_DIR/compose.yaml"
      set_setting "$COMPOSE_DIR/.env" PESACAST_VERSION "$1"
    else
      cp -p "$PREVIOUS" "$PROGRAM.new"
      mv -f "$PROGRAM.new" "$PROGRAM"
    fi
    start || true
    wait_until_healthy || die "Version $1 does not start either. See: ${SUDO}pesacast logs"
    die "Version $1 runs again. No payments were lost."
  fi
  install_helper
  set_setting "$CONF" VERSION "$VERSION"
  if [ "$MODE" = docker ]; then docker image rm "ghcr.io/davidamunga/pesacast-server:$1" >/dev/null 2>&1 || true; fi
  ok "PesaCast $VERSION runs. Phones send what came in meanwhile"
}

backup() {
  load
  ! uses_postgres || die "The database is Postgres. Back it up with pg_dump, or let its host do it."
  made=$(server backup) || die "Could not make a backup."
  name=$(printf '%s\n' "$made" | sed -n 's|^Made a backup: .*/\([^/]*\)$|\1|p')
  [ -n "$name" ] || die "Could not find the backup that was made."
  case ${1:-} in
    '')
      say "Made a backup: $name"
      say "It is on the same disk as the payments. To copy it to your own computer, run this there:"
      say ""
      say "  ssh root@$ADDRESS pesacast backup - > pesacast.db"
      ;;
    -) read_data "backups/$name" ;;
    *)
      [ -d "$1" ] || die "There is no folder $1"
      (umask 077 && read_data "backups/$name" >"$1/$name")
      say "Made a backup: $1/$name"
      ;;
  esac
}

read_data() { # a file in the data folder, to the output
  if [ "$MODE" = docker ]; then
    compose cp "server:/data/$1" - 2>/dev/null | tar -xOf -
  else
    cat "$DATA/$1"
  fi
}

restore() {
  load
  file='' key='' new_key=no
  while [ $# -gt 0 ]; do
    case $1 in
      --key) key=${2:?--key needs a file}; shift ;;
      --new-key) new_key=yes ;;
      -*) die "restore does not know $1" ;;
      *) file=$1 ;;
    esac
    shift
  done
  [ -n "$file" ] || die "Which backup? Like: ${SUDO}pesacast restore pesacast-2026-12-29-0300.db"
  for f in "$file" "$key"; do
    case $f in */*) [ -f "$f" ] || die "There is no file $f" ;; esac
  done
  confirm "Put $file in the place of all payments? Those that came after it are moved aside." || die "Nothing was changed."
  work_folder
  # The server's user cannot read other people's folders.
  from=$WORK/from
  mkdir "$from"
  if [ -f "$file" ]; then
    cp "$file" "$from/backup.db"
    if [ "$MODE" = docker ]; then set -- /from/backup.db; else set -- "$from/backup.db"; fi
  else
    set -- "$file" # one that the server keeps
  fi
  if [ -n "$key" ]; then
    cp "$key" "$from/secret.key"
    if [ "$MODE" = docker ]; then set -- "$@" --key /from/secret.key; else set -- "$@" --key "$from/secret.key"; fi
  fi
  [ "$new_key" = no ] || set -- "$@" --new-key
  stop
  done_well=yes
  if [ "$MODE" = docker ]; then
    compose run --rm -T --user 0 -v "$from:/from:ro" server restore "$@" || done_well=no
  else
    chmod 711 "$WORK"
    chown -R pesacast "$from"
    server restore "$@" | sed 's/ Start the server again\.$//' >"$WORK/said" || true
    # The pipe hides whether it worked.
    [ -s "$WORK/said" ] || done_well=no
    cat "$WORK/said"
  fi
  start
  wait_until_healthy || { show_problem; die "The server does not start."; }
  [ "$done_well" = yes ] || die "The backup was not restored. The server runs again as it was."
  ok "The server runs again"
}

change_address() {
  load
  old=$ADDRESS
  ADDRESS=${1:-}
  [ -n "$ADDRESS" ] || die "Which address? Like: ${SUDO}pesacast address pay.example.co.ke"
  check_address "$ADDRESS"
  [ "$ADDRESS" != "$old" ] || die "That is the address already."
  SKIP_DNS=${SKIP_DNS:-no}
  check_system
  check_proxy
  check_dns
  say "Afterwards, every phone needs the new address, and passkeys made on $old stop working. Passwords still work."
  confirm "Move PesaCast from $old to $ADDRESS?" || die "Nothing was changed."
  work_folder
  remove_proxy
  set_setting "$CONF" ADDRESS "$ADDRESS"
  write_settings
  start
  wait_until_healthy || { show_problem; die "The server does not start."; }
  connect_proxy
  wait_for_https
  say "On each phone, change the address under Destinations > Your server."
}

reset() {
  load
  ! uses_postgres || die "The payments are in Postgres. Empty that database yourself."
  confirm_by_typing "$ADDRESS" "PesaCast will start again with no accounts, phones or payments. What is there now is moved aside."
  aside=/var/lib/pesacast-before-reset-$(date +%Y-%m-%d-%H%M%S)
  if [ "$MODE" = docker ]; then
    stop
    mkdir -m 700 "$aside"
    compose cp server:/data/. "$aside" || { start; die "Could not copy the old data, so nothing was reset."; }
    compose rm -sf server >/dev/null
    docker volume rm pesacast_data >/dev/null
  else
    stop
    mv "$DATA" "$aside"
    chown root:root "$aside"
    mkdir -m 700 "$DATA"
    # The issuer gives only a few new certificates a week for one address.
    [ ! -d "$aside/certificates" ] || cp -Rp "$aside/certificates" "$DATA/"
    chown -R pesacast:pesacast "$DATA"
  fi
  start
  wait_until_healthy || { show_problem; die "The server does not start. The old data is in $aside"; }
  say ""
  say "What was there before is in $aside"
  say "It holds all payments. Delete it when you are sure that you do not need it."
  server setup-link
}

uninstall() {
  load
  if [ "$DELETE_DATA" = yes ]; then
    ! uses_postgres || warn "The payments are in Postgres. Those stay there."
    confirm_by_typing "$ADDRESS" "PesaCast is removed, with every payment, backup and key on this server. This cannot be undone."
  else
    confirm "Remove PesaCast? Your payments stay on this server." || die "Nothing was changed."
  fi
  work_folder
  remove_proxy
  case $(setting "$CONF" FIREWALL) in ufw | firewalld) firewall close ;; esac
  if [ "$MODE" = docker ]; then
    image=ghcr.io/davidamunga/pesacast-server:$(setting "$CONF" VERSION)
    if [ "$DELETE_DATA" = yes ]; then
      compose down -v
      rm -rf "$COMPOSE_DIR"
    else
      compose down
      left="the Docker volume pesacast_data, and $COMPOSE_DIR"
    fi
    docker image rm "$image" >/dev/null 2>&1 || true
  else
    systemctl disable -q --now pesacast 2>/dev/null || true
    rm -f "$UNIT"
    systemctl daemon-reload
    systemctl reset-failed pesacast 2>/dev/null || true
    if [ "$DELETE_DATA" = yes ]; then
      rm -rf "$DATA" "$SETTINGS"
      userdel pesacast 2>/dev/null || true
    else
      left="$DATA, and its settings in $SETTINGS"
    fi
  fi
  remove_own_files
  rm -f "$CONF"
  rmdir "$CONF_DIR" 2>/dev/null || true
  if [ "$PACKAGED" = yes ] && [ "$KEEP_PACKAGE" = no ]; then
    if is_deb; then dpkg -r pesacast-server; else rpm -e pesacast-server; fi >/dev/null ||
      warn "The package is still there. Remove pesacast-server with apt or dnf."
  fi
  ok "PesaCast is removed"
  if [ "$DELETE_DATA" = no ]; then
    say "Your payments are still in $left."
    say "Install PesaCast again in the same way to go on with them."
  fi
  for old in /var/lib/pesacast-before-reset-*; do
    [ ! -d "$old" ] || say "Older data is still in $old"
  done
}

# ------------------------------------------------------------------------------------------------

main() {
  MODE='' PROXY='' PORT='' ADDRESS='' SKIP_DNS=no DELETE_DATA=no KEEP_PACKAGE=no
  if [ "$PACKAGED" = no ] && [ "$SELF" = "$HELPER" ] && package_is_installed && [ "$(setting "$CONF" MODE)" != docker ]; then
    exec "$PACKAGE" "$@"
  fi
  command=${1:-help}
  case $command in
    *.*) command=install ;; # an address
    -h | --help | help) usage; exit 0 ;;
    -*) command=install ;;
    *) shift ;;
  esac

  # The options that several commands share. The rest stays in place.
  rest=0
  total=$#
  while [ "$rest" -lt "$total" ]; do
    arg=$1
    shift
    rest=$((rest + 1))
    case $command:$arg in
      *:--yes) YES=yes ;;
      install:--docker) MODE=docker ;;
      install:--proxy | install:--port)
        [ "$rest" -lt "$total" ] || die "$arg needs a value."
        if [ "$arg" = --port ]; then PORT=$1; else PROXY=$1; fi
        shift
        rest=$((rest + 1))
        ;;
      install:--skip-dns-check | address:--skip-dns-check) SKIP_DNS=yes ;;
      uninstall:--delete-data) DELETE_DATA=yes ;;
      install:-*) die "The installer does not know $arg. See: sh install.sh --help" ;;
      install:*) [ -z "$ADDRESS" ] || die "Give one address only."; ADDRESS=$arg ;;
      *) set -- "$@" "$arg" ;;
    esac
  done
  case $PROXY in '' | builtin | nginx | caddy | none) ;; *) die "--proxy is builtin, nginx, caddy or none." ;; esac
  case $PORT in *[!0-9]* | ??????*) die "--port needs a number." ;; esac

  need_root
  case $command in
    install)
      [ -n "$ADDRESS" ] || die "Which address? Like: $INSTALL pay.example.co.ke"
      [ "$PACKAGED" = yes ] || ! package_is_installed ||
        die "PesaCast is here as a package already. Go on with it: ${SUDO}pesacast install $ADDRESS"
      install_pesacast
      ;;
    status) show_status ;;
    logs)
      load
      if [ "$MODE" = docker ]; then compose logs -n 100 -f server; else journalctl -u pesacast -n 100 -f; fi
      ;;
    setup-link | reset-owner) load; server "$command" "$@" ;;
    update) update "$@" ;;
    finish-update) finish_update "$@" ;;
    after-package) after_package ;;
    before-removal) # apt or dnf removes the rest
      [ "$(setting "$CONF" MODE)" = service ] || return 0
      YES=yes KEEP_PACKAGE=yes
      uninstall
      ;;
    backup) backup "$@" ;;
    key) load; read_data secret.key ;;
    restore) restore "$@" ;;
    address) change_address "$@" ;;
    reset) reset ;;
    uninstall) uninstall ;;
    *) die "There is no command \"$command\". See: pesacast help" ;;
  esac
}

main "$@"
