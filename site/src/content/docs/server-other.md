---
title: Other setups
search: PesaCast server with your own Postgres
description: Run the PesaCast server with your own Postgres, beside nginx or another proxy, or move to Docker from an earlier install.
intro: Most people don't need this page. The three steps on the Server page are enough.
---

Each part changes something in [step 2](/docs/server#2-install-it). Run `docker compose up -d --wait` after it.

## Your own Postgres

Any Postgres works, also one that you rent. In `.env`, take `postgres` out of `COMPOSE_PROFILES`, remove `POSTGRES_PASSWORD`, and give the address:

```bash title=".env"
COMPOSE_PROFILES=domain
PESACAST_DATABASE_URL=postgres://user:password@host/pesacast?sslmode=require
```

- Give PesaCast a database of its own, and a user that owns it.
- Through PgBouncer, use session mode. Transaction mode doesn't work.
- If your password has a `$` in it, put the whole address in single quotes.
- The server still makes its own backup every night. A restore puts it in that Postgres.

## SQLite

For a small computer, PesaCast also works without Postgres. Its database is then one file. Take `postgres` out of `COMPOSE_PROFILES`, and leave out `POSTGRES_PASSWORD` and `PESACAST_DATABASE_URL`.

A server that was set up this way stays like this when you update. To change to Postgres, see [below](#move-from-sqlite-to-postgres).

## Beside another web server

If nginx, Apache or anything else has ports 80 and 443, let it pass your address on. Take `domain` out of `COMPOSE_PROFILES`, and open PesaCast to this server only:

```bash
cat > compose.override.yaml <<'END'
services:
  server:
    ports: ["127.0.0.1:8080:8080"]
END
```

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

1. Stop PesaCast, so that no payment arrives after the backup. Then make the backup, copy the key, and take PesaCast off ports 80 and 443. Your old data stays in `/var/lib/pesacast`:

   ```bash
   mkdir -p pesacast && cd pesacast
   systemctl stop pesacast
   pesacast backup - > old.db
   pesacast key > secret.key
   ls -l old.db secret.key
   pesacast uninstall
   ```

   Go on only if both files are there and not empty.

2. Do [step 2](/docs/server#2-install-it) with the same address, but don't start it yet.
3. Put the payments in, and start it:

   ```bash
   docker compose run --rm --user 0 -v "$PWD:/from:ro" server \
     restore /from/old.db --key /from/secret.key
   docker compose up -d --wait
   ```

Sign in, and look at your payments. Webhooks are paused until you start them, and API keys have to be made again. If you had installed it with `--docker`, your `compose.yaml` and `.env` are in `/opt/pesacast`, and you only follow [the next part](#move-from-sqlite-to-postgres) there.

## Move from SQLite to Postgres

In the folder with your `compose.yaml`:

1. Stop what lets payments in, and make a backup. For a tunnel, stop `cloudflared` in place of `caddy`. The second command says the name of the backup:

   ```bash
   docker compose stop caddy
   docker compose exec server pesacast-server backup
   docker compose stop server
   ```

2. Get the new `compose.yaml`, and add Postgres to `.env`. If you use a tunnel, write `tunnel,postgres`:

   ```bash
   curl -fsSLO https://pesacast.com/compose.yaml
   cat >> .env <<END
   COMPOSE_PROFILES=domain,postgres
   POSTGRES_PASSWORD=$(openssl rand -hex 24)
   END
   ```

3. Put that backup in Postgres, and start:

   ```bash
   docker compose run --rm server restore pesacast-DATE.db
   docker compose up -d --wait
   ```

The old database file stays where it was. Webhooks are paused until you start them, and API keys have to be made again.
