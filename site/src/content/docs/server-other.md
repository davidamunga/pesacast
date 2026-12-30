---
title: Other ways to install
search: PesaCast server with Docker or by hand
description: Install the PesaCast server with Docker, with a script or by hand, beside Apache or another proxy, or from a package you check yourself.
intro: Most people don't need this page. The three steps on the Server page are enough.
---

| You want | Do this |
|---|---|
| Docker | [The script](#with-the-script) with `--docker` |
| Apache, Traefik or another proxy | [Beside another web server](#beside-another-web-server) |
| Proof of where the package was built | [Check the package yourself](#check-the-package-yourself) |
| Linux without `.deb` or `.rpm` packages | [The script](#with-the-script) |
| To run every step yourself | [By hand](#by-hand) |

## What it does on your server

It looks at what already uses ports 80 and 443, and fits in:

| On your server | What happens |
|---|---|
| Nothing uses the ports | PesaCast serves `https` itself, and renews its own certificate |
| nginx | It adds one site to nginx, and Certbot gets the certificate |
| Caddy | It adds one site to Caddy, which gets the certificate |
| Something else | It stops and changes nothing. See [below](#beside-another-web-server) |

Your other sites stay as they are. If nginx or Caddy doesn't accept the new site, it is taken out again.

PesaCast runs as a Linux service under a user of its own, which can write only its own data. It starts again after a crash or a restart. Certificates come from Let's Encrypt, so installing means accepting [its terms](https://letsencrypt.org/repository/).

## What you trust

The packages are at [Cloudsmith](https://cloudsmith.com), which signs them. The small file from pesacast.com holds the address and the key, so your server refuses a package that someone else signed. The key's fingerprint is `736F E5AE 8FDA F0D6 0528 2650 FC7B 7A11 C918 36DD`.

To trust neither, and see that GitHub built the package from the public code, [check the package yourself](#check-the-package-yourself).

Package hosting is graciously provided by [Cloudsmith](https://cloudsmith.com), free for open source.

## Check the package yourself

This is the strongest check. It takes a few more steps, on your own computer. First [point a name at your server](/docs/server#1-point-a-name-at-your-server). Then:

1. **On your own computer**, download the package and check it. This uses GitHub's own tool, [`gh`](https://cli.github.com), after you sign in with `gh auth login`. For Ubuntu and Debian:

   ```bash
   VERSION=0.2.0
   REPO=davidamunga/pesacast
   FILE=pesacast-server_$VERSION-1_amd64.deb
   gh release download pesacast-server@$VERSION -R $REPO -p $FILE
   gh attestation verify $FILE -R $REPO
   ```

   For AlmaLinux, Rocky, Red Hat and Fedora, use this name in the third line:

   ```bash
   FILE=pesacast-server-$VERSION-1.x86_64.rpm
   ```

   On a server with an ARM processor, write `arm64` for `amd64`, or `aarch64` for `x86_64`.

2. **Go on only if it says that the verification succeeded.** Then copy the package to your server:

   ```bash
   scp $FILE root@pay.example.co.ke:
   ```

3. **On the server**, install it. On AlmaLinux and the others, the first line is `sudo dnf install ./pesacast-server-*.rpm`:

   ```bash
   sudo apt install ./pesacast-server_*.deb
   sudo pesacast install pay.example.co.ke
   ```

Then [open the link](/docs/server#3-open-the-link) that it prints. To install another version, change the first line.

**What the check proves:** GitHub built this file from PesaCast's public code, and nobody changed it since. It doesn't prove that the code has no mistakes. You can [read it](https://github.com/davidamunga/pesacast/tree/main/server).

## With the script

It does the same as the package, and downloads what it needs. On the server:

```bash
VERSION=0.2.0
SOURCE=https://github.com/davidamunga/pesacast/releases/download
curl -fLO $SOURCE/pesacast-server@$VERSION/install.sh
less install.sh
sudo sh install.sh pay.example.co.ke
```

`less` shows the script before you run it. Press **q** to leave it. The script checks its other downloads against the release's list of checksums. That finds a damaged file, but it doesn't prove where it was built. To have that proof for the script too, download it on your own computer and run `gh attestation verify install.sh -R davidamunga/pesacast`.

**For Docker,** add `--docker` to the last line. The `pesacast` commands stay the same. For all options, run `sh install.sh --help`.

To change to the package later, install it over this. Your data and settings stay.

## By hand

This runs nothing of ours as root except the server's own service. PesaCast gets its certificate itself, so ports 80 and 443 must be free. The `pesacast` command isn't there in this case.

1. On your own computer, download the program and its service file, and check them:

   ```bash
   VERSION=0.2.0
   REPO=davidamunga/pesacast
   gh release download pesacast-server@$VERSION -R $REPO \
     -p pesacast-server-linux-amd64 -p pesacast.service
   gh attestation verify pesacast-server-linux-amd64 -R $REPO
   gh attestation verify pesacast.service -R $REPO
   scp pesacast-server-linux-amd64 pesacast.service root@pay.example.co.ke:
   ```

2. On the server, put them in place, and make a user that only runs PesaCast:

   ```bash
   sudo install -m 755 pesacast-server-linux-amd64 \
     /usr/local/bin/pesacast-server
   sudo install -m 644 pesacast.service /etc/systemd/system/
   sudo useradd --system --user-group --no-create-home \
     --home-dir /var/lib/pesacast --shell /usr/sbin/nologin pesacast
   ```

3. Write the settings, with your own address:

   ```bash
   sudo mkdir -p /etc/pesacast
   sudo tee /etc/pesacast/pesacast.env <<'END'
   PESACAST_PUBLIC_URL=https://pay.example.co.ke
   PESACAST_HTTPS=true
   PESACAST_DATA_DIR=/var/lib/pesacast
   END
   ```

4. Start it. The last line shows the setup link:

   ```bash
   sudo systemctl daemon-reload
   sudo systemctl enable --now pesacast
   sudo journalctl -u pesacast -n 20 -o cat
   ```

To update, put the new program in place as in step 2 and run `sudo systemctl restart pesacast`. The server backs itself up first if its database changes.

## Beside another web server

For Apache, HAProxy, a tunnel or anything else, let PesaCast listen on the server only:

```bash
sudo pesacast install pay.example.co.ke --proxy none
```

It says which port it uses, most often 8080. Then send your address there. Whatever you use must:

- serve `https`, and pass on the `Host` and `X-Forwarded-For` headers;
- **never redirect or ask for a login.** The phone deletes a payment that is redirected, and the server has its own sign-in;
- keep quiet connections open for longer than 30 seconds, and not hold answers back. Payments are shown live.

For Apache, with `mod_proxy_http` and `mod_ssl` on, this goes in the site that has your certificate:

```apache
ProxyPreserveHost On
ProxyPass / http://127.0.0.1:8080/ flushpackets=on timeout=3600
```

**A proxy in a container,** like Traefik or Nginx Proxy Manager, can't reach that port. Set PesaCast up [with Docker by hand](#with-docker-by-hand) and `COMPOSE_PROFILES=` left empty. Then connect the proxy to the network `pesacast_default`, and send your address to `http://server:8080`.

## With Docker by hand

Use this for [Cloudflare Tunnel](/docs/cloudflare-tunnel), for a proxy in a container, or when you want to see every step. It needs [Docker](https://docs.docker.com/get-started/get-docker/) with Compose 2.23.1 or newer.

### Get the files

```bash
mkdir pesacast && cd pesacast
SOURCE=https://raw.githubusercontent.com/davidamunga/pesacast/main/server/deploy
curl -fL -o compose.yaml $SOURCE/compose.yaml
curl -fL -o .env $SOURCE/.env.example
```

For a tunnel, go on with [Cloudflare Tunnel](/docs/cloudflare-tunnel). Otherwise open `.env` in a text editor, set `PESACAST_DOMAIN` to your address, and start it. Ports 80 and 443 must be free:

```bash
docker compose up -d
docker compose logs server
```

The second line shows the setup link. The `pesacast` command isn't there in this case. Use these in its place:

```bash
docker compose exec server pesacast-server backup
docker compose cp server:/data/backups .
docker compose cp server:/data/secret.key .
```

To update, make a backup, set the new version in `.env`, and run `docker compose pull` and `docker compose up -d`.

**Never run** `docker compose down -v`. It deletes every payment, and the backups with them.

## Move from Docker Compose

Phones keep their payments while you do this. In the folder with your `compose.yaml`:

1. Stop what lets payments in, so that none arrives after the backup. For a tunnel, stop `cloudflared` in place of `caddy`. Then make the backup, copy it and the key, and take PesaCast down:

   ```bash
   docker compose stop caddy
   docker compose exec server pesacast-server backup
   docker compose cp server:/data/backups .
   docker compose cp server:/data/secret.key .
   docker compose down
   ```

2. [Install it](/docs/server) with the same address.
3. Put the newest backup back, with its key:

   ```bash
   ls backups
   sudo pesacast restore ./backups/pesacast-DATE.db --key ./secret.key
   ```

The old data stays in Docker, in the volume `pesacast_data`. Delete it when you have seen your payments in the new one. To stay with Docker, use [the script](#with-the-script) with `--docker` in step 2 and skip step 3: it goes on with that volume.

## Postgres

You don't need it. SQLite is the default, and only with SQLite does the server make its own backups. To use Postgres anyway, set `PESACAST_DATABASE_URL` before you make your account: in `/etc/pesacast/pesacast.env`, or in `.env` with Docker. Then restart. Payments don't move from one to the other.
