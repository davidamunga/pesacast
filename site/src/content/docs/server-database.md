---
title: Your own Postgres
search: PesaCast server with your own Postgres
description: Keep the payments of a PesaCast server in your own Postgres in place of SQLite, and move from one to the other without losing any.
intro: PesaCast keeps payments in SQLite, which suits most shops. Use your own Postgres if other tools have to get to the data.
---

## SQLite or Postgres?

| | SQLite | Your own Postgres |
|---|---|---|
| **To set up** | Nothing | You need a Postgres that runs already |
| **Good for** | Most shops, and small servers | Reports and other tools that read from Postgres |
| **Backups** | Every night | Every night, besides any of your own |

SQLite is not the slow choice. In our tests it took 20 payments a second.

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

- Give PesaCast an empty database of its own, and a user that owns it.
- **Postgres on another computer:** add `?sslmode=require` to the end of its address. The connection is then encrypted.
- **Postgres on the same server:** write `host.docker.internal` for `host`, because `localhost` is the container itself. Postgres has to accept connections from Docker's network. Don't open it to the internet for this.
- **A password with `@`, `:`, `/`, `#`, `?` or `%`** has to be [written differently](https://developer.mozilla.org/en-US/docs/Glossary/Percent-encoding) in an address. One with only letters and numbers is easier.
- **PgBouncer:** use session mode. Transaction mode doesn't work.

## Read the payments with other tools

PesaCast's own tables can change with any version, and hold more than payments. Until there is a part made for other tools, use the [API](/docs/api) or a [webhook](/docs/webhook), which stay the same.

<a id="change-the-database"></a>

## Move the payments

This works in both directions, and needs version 0.3 or newer. In the folder with your `compose.yaml`:

1. Stop the server and make a backup. The last command shows its name. Phones keep their payments until you are done:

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

**Don't skip the last step.** The server refuses to start on an empty database, but one that you used before would go on from where it was then. The old database stays where it was. Webhooks are paused until you start them, and API keys have to be made again.
