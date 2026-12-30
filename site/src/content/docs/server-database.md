---
title: Your own Postgres
search: PesaCast server with your own Postgres
description: Keep the payments of a PesaCast server in your own Postgres in place of SQLite, and move from one to the other without losing any.
intro: You don't need this. PesaCast keeps payments in a file of its own, and backs it up. Use Postgres only if you already run one and want them there.
---

## Set it up with Postgres

Do this in place of [step 2](/docs/server#2-install-it), with your own address and your database's address in it:

```bash
mkdir -p ~/pesacast && cd ~/pesacast
curl -fsSLO https://pesacast.com/compose.yaml
cat > .env <<'END'
PESACAST_DOMAIN=pay.example.co.ke
PESACAST_DATABASE_URL='postgres://user:password@host:5432/pesacast'
END
docker compose up -d --wait
docker compose logs server
```

- Use an empty database, and a user that owns it. A password of only letters and numbers is easiest.
- **On the same server,** write `host.docker.internal` for `host`, and let Postgres accept connections from Docker, but not from the internet.
- **On another computer,** add `?sslmode=require` to the end.

For reports, use the [API](/docs/api) and not PesaCast's tables. Those can change with any version.

<a id="change-the-database"></a>

## Move the payments

To go from one to the other later, in `~/pesacast`:

1. Stop the server and make a backup. The last line shows its name:

   ```bash
   docker compose stop server
   docker compose run --rm server backup
   ```

2. Change `.env`:

   ```bash tab="To your own Postgres"
   cat >> .env <<'END'
   PESACAST_DATABASE_URL='postgres://user:password@host:5432/pesacast'
   END
   ```

   ```bash tab="To SQLite"
   sed -i '/^PESACAST_DATABASE_URL=/d' .env
   ```

3. Put that backup in the new database, and start:

   ```bash
   docker compose run --rm server restore pesacast-DATE.db &&
     docker compose up -d --wait
   ```

**Don't skip step 3,** or the payments don't come along. The old database stays as it was. Afterwards, start your webhooks again and make new API keys.
