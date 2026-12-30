---
title: Other setups
search: PesaCast server beside nginx or Apache
description: Run the PesaCast server beside nginx, Apache or another proxy, check where it was built, or move to Docker from an earlier install.
intro: Most people don't need this page. The three steps on the Server page are enough.
---

## Beside another web server

If nginx, Apache or anything else has ports 80 and 443, let it pass your address on. Paste this in place of the commands in [step 2](/docs/server#2-install-it):

```bash
mkdir -p ~/pesacast && cd ~/pesacast
curl -fsSLO https://pesacast.com/compose.yaml
curl -fsSL https://pesacast.com/compose.proxy.yaml -o compose.override.yaml
echo "PESACAST_DOMAIN=pay.example.co.ke" > .env
docker compose up -d --wait
docker compose logs server
```

PesaCast is then at `http://127.0.0.1:8080`, which only this server can open. The link works once your web server passes it on.

For nginx, add this site. Then let Certbot add the certificate with `certbot --nginx`:

```nginx
server {
    listen 80;
    server_name pay.example.co.ke;
    client_max_body_size 2m;

    location / {
        proxy_pass http://127.0.0.1:8080;
        proxy_http_version 1.1;
        proxy_set_header Connection "";
        proxy_set_header Host $host;
        proxy_set_header X-Forwarded-For $remote_addr;
        proxy_read_timeout 1h;
    }
}
```

For Apache, with `mod_proxy_http` and `mod_ssl` on, this goes in the site that has your certificate:

```apache
ProxyPreserveHost On
ProxyPass / http://127.0.0.1:8080/ flushpackets=on timeout=3600
```

Whatever you use must:

- serve `https`, and pass on the `Host` and `X-Forwarded-For` headers;
- **never redirect or ask for a login.** The phone deletes a payment that is redirected, and the server has its own sign-in;
- keep quiet connections open for longer than 30 seconds, and not hold answers back. Payments are shown live.

**A proxy in a container,** like Traefik or Nginx Proxy Manager, doesn't need the port. Connect it to the network `pesacast_default`, and send your address to `http://server:8080`.

## Check where it was built

GitHub builds the image from the public code, and signs a proof of that. To check it, with [`gh`](https://cli.github.com):

```bash
gh attestation verify -R davidamunga/pesacast \
  oci://ghcr.io/davidamunga/pesacast-server:VERSION
```

## Move from the package

Version 0.2 could also be installed with `apt`, `dnf` or a script. Newer versions need Docker. What you have keeps working, but gets no updates.

Phones keep their payments while you do this. On the server:

1. Stop PesaCast, make a backup, and copy the key:

   ```bash
   mkdir -p ~/pesacast && cd ~/pesacast
   systemctl disable --now pesacast
   pesacast backup - > old.db
   pesacast key > secret.key
   ls -l old.db secret.key
   ```

   Go on only if both files are there and not empty. If not, `systemctl enable --now pesacast` starts it again as it was.

2. Get the new one, with the same address as before:

   ```bash
   curl -fsSLO https://pesacast.com/compose.yaml
   echo "PESACAST_DOMAIN=pay.example.co.ke" > .env
   ```

   **If nginx or another web server passes your address on,** also run this. Its settings stay as they are:

   ```bash
   curl -fsSL https://pesacast.com/compose.proxy.yaml -o compose.override.yaml
   ```

   It uses port 8080. If `grep PORT /etc/pesacast/install.conf` shows another one, like 8081, change `127.0.0.1:8080` to `127.0.0.1:8081` in `compose.override.yaml`.

3. Put the payments in, and start it:

   ```bash
   docker compose run --rm --user 0 -v "$PWD:/from:ro" server \
     restore /from/old.db --key /from/secret.key &&
     docker compose up -d --wait
   ```

Sign in, and look at your payments. Webhooks are paused until you start them, and API keys have to be made again.

**To go back,** run `docker compose down`, then `systemctl enable --now pesacast`. The old data stays in `/var/lib/pesacast`, but payments that came in the meantime are only in the new one.

**Leave the old package installed for now.** It does nothing any more, but `apt remove` also takes PesaCast's site out of nginx. To remove it and keep the site, first run `rm /etc/pesacast/install.conf`.

## Update from version 0.2 in Docker

Your files from 0.2 also work with newer versions: change `PESACAST_VERSION` in `.env`, and run `docker compose up -d --wait`.

The new file is simpler, and gets fixes without changing a version number. It has no Postgres in it, so if you use the one that came with 0.2, first change the version as above, then [move to SQLite](/docs/server-database#move-the-payments). In the folder with your `compose.yaml`, which is `/opt/pesacast` if you used the script:

```bash
cp compose.yaml compose.old.yaml
curl -fsSLO https://pesacast.com/compose.yaml
sed -i '/^PESACAST_VERSION=/d' .env
```

- **You use a tunnel:** also run `curl -fsSL https://pesacast.com/compose.tunnel.yaml -o compose.override.yaml`
- **You use nginx or another web server:** the same, with `compose.proxy.yaml`

Then start it. Your payments stay where they are:

```bash
docker compose pull
docker compose up -d --wait --remove-orphans
```
