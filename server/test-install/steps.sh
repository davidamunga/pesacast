#!/bin/bash
# Runs inside a container of test-install.sh. $1 is like debian-nginx.
set -euo pipefail
ADDRESS=$1.pesacast.test
NEW=new-$ADDRESS
export PESACAST_FROM=/release/9.1.0
PEBBLE=https://pebble:14000/dir

step() { echo "--- $*"; }
fail() { echo "NOT TRUE: $*"; journalctl -u pesacast -n 20 --no-pager -o cat 2>/dev/null || true; exit 1; }
refuses() { # text that must be in the answer, command
  want=$1; shift
  if out=$("$@" 2>&1 </dev/null); then fail "it should have refused: $*"; fi
  grep -qF -- "$want" <<<"$out" || fail "it did not say \"$want\" but: $out"
}
# Types an answer in a terminal of its own.
typing() { # answer, command
  answer=$1; shift
  (sleep 1; echo "$answer"; sleep 1) | script -qec "$*" /dev/null
}
installs() { sh /release/9.1.0/install.sh "$ADDRESS" --yes "$@"; }
BIN=/usr/local/bin
kind() { if command -v dpkg >/dev/null; then echo deb; else echo rpm; fi; }
# As the guide says, with apt or dnf.
adds_package() { # version
  if [ "$(kind)" = deb ]; then
    apt-get install -y -qq --allow-downgrades /release/"$1"/*.deb
  else
    dnf install -y -q /release/"$1"/*.rpm
  fi
}
removes_package() { if [ "$(kind)" = deb ]; then apt-get purge -y -qq pesacast-server; else dnf remove -y -q pesacast-server; fi; }
has_package() { if [ "$(kind)" = deb ]; then dpkg -s pesacast-server 2>/dev/null | grep -q '^Status: install ok'; else rpm -q pesacast-server; fi >/dev/null 2>&1; }
with_packages() {
  BIN=/usr/bin
  export PESACAST_FROM=/release # with all versions in it
  installs() {
    has_package || adds_package 9.1.0
    sudo --preserve-env=PESACAST_FROM,PESACAST_ACME_DIRECTORY,REQUESTS_CA_BUNDLE pesacast install "$ADDRESS" --yes "$@"
  }
}
page() { curl -fsS -m 15 "https://$1/healthz" >/dev/null; }
numbers() { sqlite3 /var/lib/pesacast/pesacast.db 'select count(*) from numbers'; }
add_number() {
  (set -a; . /etc/pesacast/pesacast.env; cd /; runuser -u pesacast -- pesacast-server number add --business Shop --name "Till $1" --phone 0712345678 >/dev/null)
}

for _ in $(seq 50); do case $(systemctl is-system-running || true) in running | degraded) break ;; esac; sleep .2; done
for _ in $(seq 50); do curl -ksf https://pebble:15000/roots/0 -o /tmp/root.crt && break; sleep .2; done
if command -v update-ca-certificates >/dev/null; then
  cp /release/issuer.crt /usr/local/share/ca-certificates/issuer.crt
  cp /tmp/root.crt /usr/local/share/ca-certificates/root.crt
  update-ca-certificates >/dev/null 2>&1
  bundle=/etc/ssl/certs/ca-certificates.crt
else
  cp /release/issuer.crt /tmp/root.crt /etc/pki/ca-trust/source/anchors/
  update-ca-trust
  bundle=/etc/pki/tls/certs/ca-bundle.crt
fi
export PESACAST_ACME_DIRECTORY=$PEBBLE REQUESTS_CA_BUNDLE=$bundle

other_site_works() { [ "$(curl -s -H 'Host: other.pesacast.test' http://127.0.0.1/)" = "the other site" ] || fail "the other site stopped working"; }
start_nginx() {
  cat >/etc/nginx/conf.d/other.conf <<'N'
server { listen 80; server_name other.pesacast.test; location / { default_type text/plain; return 200 "the other site"; } }
N
  systemctl enable -q --now nginx
  other_site_works
}
start_caddy() {
  cat >/etc/caddy/Caddyfile <<C
{
	acme_ca $PEBBLE
}
http://other.pesacast.test {
	respond "the other site"
}
https://other.pesacast.test {
	tls internal
	respond "the other site"
}
C
  systemctl enable -q --now caddy
  sleep 1
  other_site_works
}

life() { # everything that somebody does with it, in the order in which they could
  step install
  installs | tee /tmp/said
  grep -q "https://$ADDRESS/setup#" /tmp/said || fail "no setup link"
  grep -q "https://pesacast.com/docs/phone" /tmp/said || fail "it does not say where the app is"
  # The package was set up with sudo here, and the script without it.
  if [ $BIN = /usr/bin ]; then hint=": sudo pesacast status"; else hint=": pesacast status"; fi
  grep -q "$hint" /tmp/said || fail "the hints do not fit how it was run"
  page "$ADDRESS" || fail "https does not work"
  [ "$(stat -c %U:%a /var/lib/pesacast)" = pesacast:700 ] || fail "others can read the data"
  [ "$(stat -c %a /etc/pesacast/pesacast.env)" = 640 ] || fail "others can read the settings"
  if command -v ufw >/dev/null && ufw status | grep -q '^Status: active'; then
    ufw status | grep -q '^80,443/tcp *ALLOW' || fail "the firewall was not opened"
  fi
  [ "$(ps -o user= -C pesacast-server | sort -u)" = pesacast ] || fail "it runs as another user"
  sudo pesacast status || fail "status sees a problem"
  add_number 1
  [ "$(numbers)" = 1 ] || fail "the number is not there"

  step "installing again repairs it, and keeps everything"
  rm /etc/systemd/system/pesacast.service
  installs >/dev/null
  page "$ADDRESS" && [ "$(numbers)" = 1 ] || fail "the second run broke it"
  if [ $BIN = /usr/bin ]; then
    refuses "already installed here, at" pesacast install "$NEW" --yes
    refuses "as a package already" sh /release/9.1.0/install.sh "$ADDRESS" --yes
    refuses "For Docker, see" pesacast install "$ADDRESS" --yes --docker
  else
    refuses "already installed here, at" sh /release/9.1.0/install.sh "$NEW" --yes
    settings() { grep -v '^#\|^Ambient\|^Capability' "$1"; }
    [ "$(settings /etc/systemd/system/pesacast.service)" = "$(settings /release/9.1.0/pesacast.service)" ] || fail "the service file for doing it by hand is another"
  fi

  step "it comes back after a crash"
  pkill -9 -x pesacast-server
  sleep 7
  page "$ADDRESS" || fail "it did not come back"

  step backup
  mkdir -p /root/copies
  pesacast backup /root/copies
  pesacast backup - >/root/copies/one.db
  [ "$(sqlite3 /root/copies/one.db 'select count(*) from numbers')" = 1 ] || fail "the backup is not a good database"
  pesacast key >/root/copies/secret.key
  [ "$(cat /root/copies/secret.key)" = "$(cat /var/lib/pesacast/secret.key)" ] || fail "the key is another"

  step "update, and go back when the new version does not start"
  [ $BIN = /usr/bin ] || export PESACAST_FROM=/release/9.2.0
  pesacast update 9.2.0 --yes
  pesacast-server version | grep -q ' 9.2.0 ' || fail "it was not updated"
  grep -q '^VERSION=9.2.0' $BIN/pesacast || fail "the command was not updated"
  if PESACAST_FROM=/release/$([ $BIN = /usr/bin ] || echo 9.3.0) pesacast update 9.3.0 --yes; then fail "a broken version was accepted"; fi
  pesacast-server version | grep -q ' 9.2.0 ' || fail "it did not go back"
  page "$ADDRESS" && [ "$(numbers)" = 1 ] || fail "it does not work after going back"

  step restore
  add_number 2
  pesacast restore /root/copies/one.db --yes
  [ "$(numbers)" = 1 ] || fail "the backup was not restored"
  if pesacast restore /etc/passwd --yes; then fail "nonsense was restored"; fi
  page "$ADDRESS" && [ "$(numbers)" = 1 ] || fail "it does not work after a bad backup"

  step "another address"
  pesacast address "$NEW" --yes
  page "$NEW" || fail "the new address does not work"
  if page "$ADDRESS" 2>/dev/null; then fail "the old address still works"; fi

  step reset
  refuses "in a terminal" setsid pesacast reset --yes
  typing nonsense pesacast reset && fail "a wrong answer reset it"
  [ "$(numbers)" = 1 ] || fail "a wrong answer reset it"
  typing "$NEW" pesacast reset
  [ "$(numbers)" = 0 ] || fail "it was not reset"
  [ "$(sqlite3 /var/lib/pesacast-before-reset-*/pesacast.db 'select count(*) from numbers')" = 1 ] || fail "the old data is gone"
  page "$NEW" || fail "it does not work after the reset"
  add_number 3

  step uninstall
  pesacast uninstall --yes
  [ ! -e $BIN/pesacast ] && [ ! -e $BIN/pesacast-server ] && [ ! -e /usr/bin/pesacast ] && ! has_package && [ ! -e /etc/systemd/system/pesacast.service ] || fail "something was left"
  [ "$(numbers)" = 1 ] || fail "the payments are gone"
  if pgrep -x pesacast-server; then fail "it still runs"; fi

  step "install again with the old data, and remove everything"
  ADDRESS=$NEW installs >/dev/null
  page "$NEW" && [ "$(numbers)" = 1 ] || fail "the old data was not used"
  typing "$NEW" pesacast uninstall --delete-data
  [ ! -e /var/lib/pesacast ] && [ ! -e /etc/pesacast ] || fail "data was left"
  if getent passwd pesacast; then fail "the user was left"; fi
}

by_apt_or_dnf() {
  step "from the script to the package, with nothing but apt or dnf"
  installs >/dev/null
  add_number 1
  with_packages
  adds_package 9.1.0
  [ ! -e /usr/local/bin/pesacast ] && [ ! -e /usr/local/bin/pesacast-server ] || fail "the script's files were left"
  for _ in $(seq 30); do page "$ADDRESS" 2>/dev/null && break; sleep 1; done
  sudo pesacast status || fail "status sees a problem"
  [ "$(numbers)" = 1 ] || fail "the payments are gone"

  step "a newer package"
  adds_package 9.2.0
  for _ in $(seq 30); do page "$ADDRESS" 2>/dev/null && break; sleep 1; done
  sudo pesacast status | grep "PesaCast 9.2.0 at" || fail "it was not updated"
  [ "$(readlink -f "/proc/$(pgrep -x pesacast-server)/exe")" = /usr/bin/pesacast-server ] || fail "the old program still runs"

  step "a newer package that does not start, and the way back"
  adds_package 9.3.0
  pesacast status >/tmp/said 2>&1 && fail "status sees no problem"
  grep -q ": pesacast update 9.2.0" /tmp/said || fail "it does not say how to go back: $(cat /tmp/said)"
  pesacast update 9.2.0 --yes
  page "$ADDRESS" && [ "$(numbers)" = 1 ] || fail "it does not work after going back"

  step "removing the package keeps the payments"
  removes_package
  if pgrep -x pesacast-server; then fail "it still runs"; fi
  [ ! -e /etc/systemd/system/pesacast.service ] && [ ! -e /etc/pesacast/install.conf ] || fail "something was left"
  [ "$(numbers)" = 1 ] || fail "the payments are gone"

  step "a package that nobody set up"
  adds_package 9.1.0 | tee /tmp/said
  [ "$(kind)" = rpm ] || grep -q ": pesacast install" /tmp/said || fail "it does not say what is next"
  removes_package
  rm -rf /var/lib/pesacast /etc/pesacast # as before the test
  userdel pesacast
}

# The commands in the guide, as people would paste them.
by_hand() {
  sed -n '/^## By hand/,/^## /p' /release/server-other.md | sed -n '/```bash/,/```/p' | sed 's/^   //' |
    awk '/^```bash/ { block = ""; next } /^```/ { if (block !~ /gh release/) printf "%s", block; next } { block = block $0 "\n" }' |
    sed "s/pay.example.co.ke/$ADDRESS/; s/linux-amd64/linux-$(uname -m | sed 's/x86_64/amd64/; s/aarch64/arm64/')/; s|^PESACAST_HTTPS=true|&\nPESACAST_ACME_DIRECTORY=$PEBBLE|" >/tmp/guide.sh
  grep -c systemctl /tmp/guide.sh
  cd /release/9.1.0
  bash -e /tmp/guide.sh
  for _ in $(seq 30); do page "$ADDRESS" 2>/dev/null && break; sleep 1; done
  page "$ADDRESS" || fail "https does not work"
  journalctl -u pesacast -o cat | grep -q "https://$ADDRESS/setup#" || fail "no setup link"
  [ "$(ps -o user= -C pesacast-server | sort -u)" = pesacast ] || fail "it runs as another user"
  [ "$(stat -c %U:%a /var/lib/pesacast)" = pesacast:700 ] || fail "others can read the data"
}

case ${1#*-} in
  hand) by_hand ;;
  package)
    by_apt_or_dnf
    life
    ;;
  package-nginx)
    start_nginx
    with_packages
    life
    other_site_works
    [ ! -e /etc/nginx/conf.d/pesacast.conf ] || fail "the site was left"
    ;;
  builtin)
    if command -v ufw >/dev/null; then
      ufw --force enable >/dev/null
      life
      ! ufw status | grep 443 || fail "the firewall was left open"
    else
      life
    fi
    ;;
  nginx)
    start_nginx
    before=$(sha256sum /etc/nginx/nginx.conf /etc/nginx/conf.d/other.conf)
    life
    other_site_works
    [ "$before" = "$(sha256sum /etc/nginx/nginx.conf /etc/nginx/conf.d/other.conf)" ] || fail "other settings of nginx changed"
    [ ! -e /etc/nginx/conf.d/pesacast.conf ] || fail "the site was left"
    ;;
  caddy)
    start_caddy
    life
    other_site_works
    [ ! -e /etc/caddy/pesacast.caddy ] && ! grep -q pesacast.caddy /etc/caddy/Caddyfile || fail "the site was left"
    ;;
  docker)
    step "an older install by hand"
    docker create --name old --label com.docker.compose.project=pesacast \
      --label com.docker.compose.project.working_dir=/root/mine ghcr.io/davidamunga/pesacast-server:9.1.0 >/dev/null
    refuses "from the folder /root/mine" sh /release/9.1.0/install.sh "$ADDRESS" --yes
    docker rm -v old >/dev/null
    step "install with Docker, behind a proxy of one's own"
    installs --docker --proxy none
    curl -fsS http://127.0.0.1:8080/healthz >/dev/null || fail "it does not answer"
    pesacast status || fail "status sees a problem"
    installs --docker >/dev/null
    pesacast backup - >/root/one.db
    [ "$(sqlite3 /root/one.db 'select count(*) from numbers')" = 0 ] || fail "the backup is not a good database"
    docker exec pesacast-server-1 pesacast-server number add --business Shop --name Till --phone 0712345678 >/dev/null
    pesacast backup - >/root/two.db
    [ "$(sqlite3 /root/two.db 'select count(*) from numbers')" = 1 ] || fail "the number is not in the backup"
    pesacast key >/root/secret.key
    pesacast restore /root/one.db --key /root/secret.key --yes
    pesacast backup - >/root/three.db
    [ "$(sqlite3 /root/three.db 'select count(*) from numbers')" = 0 ] || fail "the backup was not restored"
    if PESACAST_FROM=/release/9.2.0 pesacast update --yes; then fail "an image that does not exist was accepted"; fi
    curl -fsS http://127.0.0.1:8080/healthz >/dev/null || fail "it stopped after a failed update"
    typing "$ADDRESS" pesacast reset
    ls /var/lib/pesacast-before-reset-*/pesacast.db
    image=ghcr.io/davidamunga/pesacast-server:9.1.0
    docker tag $image kept:1 # it is not on the internet
    pesacast uninstall --yes
    docker tag kept:1 $image
    docker volume inspect pesacast_data >/dev/null || fail "the payments are gone"
    installs --docker --proxy none >/dev/null
    typing "$ADDRESS" pesacast uninstall --delete-data
    if docker volume inspect pesacast_data 2>/dev/null; then fail "data was left"; fi
    ;;
  refusals)
    nothing_changed() { [ ! -e /etc/pesacast ] && [ ! -e /usr/local/bin/pesacast ] && ! getent passwd pesacast || fail "something was changed"; }
    refuses "Give only the name" sh /release/9.1.0/install.sh "https://$ADDRESS"
    refuses "not a domain name" sh /release/9.1.0/install.sh 'a.b;reboot'
    refuses "does not exist in the DNS" sh /release/9.1.0/install.sh nothing.pesacast.test --yes
    refuses "which is not this server" sh /release/9.1.0/install.sh pebble.pesacast-elsewhere.test --yes
    refuses "no terminal" setsid sh /release/9.1.0/install.sh "$ADDRESS"
    typing n sh /release/9.1.0/install.sh "$ADDRESS" && fail "it went on after no"
    refuses "administrator" runuser -u nobody -- sh /release/9.1.0/install.sh "$ADDRESS" --yes
    nothing_changed
    cp -r /release/9.1.0 /tmp/changed
    echo x >>"$(ls /tmp/changed/pesacast-server-linux-*)"
    PESACAST_FROM=/tmp/changed refuses "not the file that was released" sh /release/9.1.0/install.sh "$ADDRESS" --yes
    nothing_changed
    step "another web server on the ports"
    systemd-run -q --unit other python3 -m http.server 80 2>/dev/null || true
    sleep 1
    if ss -ltn | grep -q ':80 '; then refuses "already used by: python3" sh /release/9.1.0/install.sh "$ADDRESS" --yes; fi
    systemctl stop other 2>/dev/null || true
    step "a site for this address, or mistakes, in nginx and Caddy"
    start_nginx
    sed "s/other.pesacast.test/$ADDRESS/" /etc/nginx/conf.d/other.conf >/etc/nginx/conf.d/mine.conf
    refuses "already has a site" sh /release/9.1.0/install.sh "$ADDRESS" --yes
    echo nonsense >/etc/nginx/conf.d/mine.conf
    refuses "has a mistake" sh /release/9.1.0/install.sh "$ADDRESS" --yes
    rm /etc/nginx/conf.d/mine.conf
    systemctl disable -q --now nginx
    printf ':80\nrespond "the other site"\n' >/etc/caddy/Caddyfile
    systemctl start caddy
    sleep 1
    nothing_changed
    cp /etc/caddy/Caddyfile /tmp/Caddyfile
    refuses "did not accept a second site" sh /release/9.1.0/install.sh "$ADDRESS" --yes --proxy caddy
    cmp /etc/caddy/Caddyfile /tmp/Caddyfile || fail "the Caddyfile was not put back"
    other_site_works
    ;;
esac
echo "all good"
