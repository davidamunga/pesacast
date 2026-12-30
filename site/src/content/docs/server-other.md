---
title: Other setups
search: PesaCast server with your own Postgres
description: Run the PesaCast server with your own Postgres, beside nginx or another proxy, or move to Docker from an earlier install.
intro: Most people don't need this page. The three steps on the Server page are enough.
---

Each part changes something in [step 2](/docs/server#2-install-it). Run `docker compose up -d --wait` after it.

## Your own Postgres

Any Postgres works, also one that you rent. In step 2, paste the **SQLite** block. Then add the address to `.env`:

```bash title=".env"
PESACAST_DATABASE_URL=postgres://user:password@host/pesacast?sslmode=require
```

- Give PesaCast a database of its own, and a user that owns it.
- Through PgBouncer, use session mode. Transaction mode doesn't work.
- If your password has a `$` in it, put the whole address in single quotes.
- The server still makes its own backup every night. A restore puts it in that Postgres.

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
   mkdir -p ~/pesacast && cd ~/pesacast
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

Sign in, and look at your payments. Webhooks are paused until you start them, and API keys have to be made again. If you had installed it with `--docker`, your `compose.yaml` and `.env` are in `/opt/pesacast`, and you only follow [the next part](#change-the-database) there.

## Change the database

You can move from SQLite to Postgres, and back. This needs version 0.3 or newer, so [update first](/docs/server-care#update-it). In the folder with your `compose.yaml`:

1. Stop the server and make a backup. The last command shows its name. Phones keep their payments until you are done:

   ```bash
   docker compose stop server
   docker compose run --rm server backup
   ```

2. Stop the rest, get the newest `compose.yaml`, and change `.env`:

   ```bash tab="To Postgres"
   docker compose down
   curl -fsSLO https://pesacast.com/compose.yaml
   sed -i 's/^COMPOSE_PROFILES=.*/&,postgres/' .env
   echo "POSTGRES_PASSWORD=$(openssl rand -hex 24)" >> .env
   ```

   ```bash tab="To SQLite"
   docker compose down
   curl -fsSLO https://pesacast.com/compose.yaml
   sed -i 's/,postgres$//; /^POSTGRES_PASSWORD=/d' .env
   sed -i '/^PESACAST_DATABASE_URL=/d' .env
   ```

3. Put that backup in the new database, and start:

   ```bash
   docker compose run --rm server restore pesacast-DATE.db
   docker compose up -d --wait
   ```

The old database stays where it was. The server doesn't start on an empty one, in case you forget the restore. Webhooks are paused until you start them, and API keys have to be made again.

**To move to your own Postgres,** follow **To SQLite** in the second step, and add its address to `.env` before the third.
