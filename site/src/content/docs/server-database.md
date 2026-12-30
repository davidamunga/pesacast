---
title: Choose your database
search: PesaCast server with your own Postgres
description: Run the PesaCast server with the Postgres that comes with it, with your own Postgres or with SQLite, and move from one to another.
intro: Postgres comes with PesaCast, so most people can skip this page. Here is how to use another database.
---

| You want | Do this |
|---|---|
| The Postgres that comes with it | [Step 2](/docs/server#2-install-it) of the guide. Nothing else |
| A Postgres that you have or rent | [Your own Postgres](#your-own-postgres) |
| No database server at all | [SQLite](#sqlite) |
| Another one than you have now | [Change the database](#change-the-database) |

Whichever you choose, PesaCast makes its own [backup](/docs/server-care#back-it-up) every night.

## Your own Postgres

Paste this in place of the commands in step 2, with your own address and your database's address in it:

```bash
mkdir -p ~/pesacast && cd ~/pesacast
curl -fsSL https://pesacast.com/compose.small.yaml -o compose.yaml
cat > .env <<'END'
PESACAST_DOMAIN=pay.example.co.ke
PESACAST_DATABASE_URL='postgres://user:password@host:5432/pesacast'
END
docker compose up -d --wait
docker compose logs server
```

- Give PesaCast an empty database of its own, and a user that owns it.
- If Postgres is on another computer, add `?sslmode=require` to the end of its address. The connection is then encrypted.
- A password with `@`, `:`, `/`, `#`, `?` or `%` in it has to be [written differently](https://developer.mozilla.org/en-US/docs/Glossary/Percent-encoding) in an address. One with only letters and numbers is easier.
- For a Postgres on the same server, `localhost` doesn't work, because PesaCast runs in a container. Use the server's own IP address, and let Postgres accept connections from Docker.
- Through PgBouncer, use session mode. Transaction mode doesn't work.

## SQLite

The database is then one file, which PesaCast makes itself. It needs less memory, and suits a small server or a single shop. Paste this in place of the commands in step 2:

```bash
mkdir -p ~/pesacast && cd ~/pesacast
curl -fsSL https://pesacast.com/compose.small.yaml -o compose.yaml
echo "PESACAST_DOMAIN=pay.example.co.ke" > .env
docker compose up -d --wait
docker compose logs server
```

The file is in Docker's storage, not in your folder. Do you have one from another PesaCast server? Don't copy it in. [Restore a backup](/docs/server-care#put-a-backup-back) of it, which works with any database.

## Change the database

You can move between all three. This needs version 0.3 or newer. In the folder with your `compose.yaml`:

1. Stop the server and make a backup. The last command shows its name. Phones keep their payments until you are done:

   ```bash
   docker compose stop server
   docker compose run --rm server backup
   ```

2. Change to the new database:

   ```bash tab="To the included Postgres"
   docker compose down
   curl -fsSLO https://pesacast.com/compose.yaml
   sed -i '/^PESACAST_DATABASE_URL=/d' .env
   ```

   ```bash tab="To your own Postgres"
   docker compose down
   curl -fsSL https://pesacast.com/compose.small.yaml -o compose.yaml
   cat >> .env <<'END'
   PESACAST_DATABASE_URL='postgres://user:password@host:5432/pesacast'
   END
   ```

   ```bash tab="To SQLite"
   docker compose down
   curl -fsSL https://pesacast.com/compose.small.yaml -o compose.yaml
   sed -i '/^PESACAST_DATABASE_URL=/d' .env
   ```

3. Put that backup in it, and start:

   ```bash
   docker compose run --rm server restore pesacast-DATE.db &&
     docker compose up -d --wait
   ```

**Don't skip the last step.** The server refuses to start on an empty database, but one that you used before would go on from where it was then. The old database stays where it was. Webhooks are paused until you start them, and API keys have to be made again.
