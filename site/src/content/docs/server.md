---
title: Server
search: Self-hosted server for M-PESA payments
description: Set up your own PesaCast server with Docker. It gets M-PESA payments from all your phones, keeps them and shows them in a browser.
intro: Your server gets payments from all your phones, keeps them, shows them in a browser and passes them on to your software.
---

> **You run it, so nobody else has your payments.** It also means that you look after it: updates, and copies of the backups.

## Choose where it runs

| | A computer in the shop | A rented server |
|---|---|---|
| Choose it if | You have a computer that is always on | It must work when the shop has no power or internet |
| You need | A domain name that is on Cloudflare | A domain name, and ports 80 and 443 open |
| You pay for | The domain name | The domain name and the rent |
| Who could read your payments | You, and technically Cloudflare, which passes them on | You, and technically the company you rent from |

Both need [Docker](https://docs.docker.com/get-started/get-docker/), and PesaCast 0.10.0 or newer on the phone.

**Choose the address with care.** Every phone and system uses it. To change it later, you have to go to each one.

It doesn't work on Cloudflare Workers, Cloudflare Containers, or other places that start with an empty disk each time. Run one copy only, never two on the same data.

## Get the files

```bash
mkdir pesacast && cd pesacast
SOURCE=https://raw.githubusercontent.com/davidamunga/pesacast/main/server/deploy
curl -fL -o compose.yaml $SOURCE/compose.yaml
curl -fL -o .env $SOURCE/.env.example
```

For a computer in the shop, go on with [Cloudflare Tunnel](/docs/cloudflare-tunnel), and then come back to [connect your first phone](#connect-your-first-phone).

## Start it on a rented server

1. Where you manage your domain, add an `A` record from the name to the server's IP address.
2. Open ports 80 and 443. No other web server may be using them.
3. Open `.env` in a text editor, and set the name:

   ```bash title=".env"
   PESACAST_DOMAIN=pay.example.co.ke
   ```

4. Start it:

   ```bash
   docker compose up -d
   ```

It gets a certificate for `https` by itself.

## Connect your first phone

1. Show the setup link, and open it. Make your account and name your business.

   ```bash
   docker compose logs server
   ```

2. Press **Add number**, and enter a name and the M-PESA number. The page shows an address, an access token and a signing secret. It is easiest to do this on the phone itself, so that you can copy them.
3. On the phone that gets that number's messages, open PesaCast, then **Destinations** and **Your server**. Enter the three and press **Save and send test**. If the phone still shows its setup steps, press **Add your server** there.

The page says when the phone is connected. Send yourself a small payment, and see that it shows on **Payments**.

## Back it up

Every night at 3 AM the server backs up its database. **Settings** shows the backups. They are on the same disk, so they don't help when that disk breaks. Copy them to another computer:

```bash
docker compose cp server:/data/backups .
docker compose cp server:/data/secret.key .
```

- **Copy the key once, and keep it apart from the backups.** Without it you keep your payments, but every phone and webhook has to be connected again.
- **Never run** `docker compose down -v`. It deletes every payment, and the backups with them.

To put a backup back, follow [Back up and restore](https://github.com/davidamunga/pesacast/blob/main/server/README.md#back-up-and-restore).

## Update it

The server never updates by itself. [What changed](https://github.com/davidamunga/pesacast/blob/main/server/CHANGELOG.md) says if a version needs anything special.

1. Make a backup:

   ```bash
   docker compose exec server pesacast-server backup
   ```

2. Set the new version in `.env`, like `PESACAST_VERSION=0.2.0`.
3. Get it and start it:

   ```bash
   docker compose pull
   docker compose up -d
   ```

Phones keep their payments during the few seconds that it is off. To go back, set the old version and run `docker compose up -d`. Your payments stay.

## Postgres

You don't need it. SQLite is the default, and only with SQLite does the server make its own backups. To use Postgres anyway, follow the last lines of `.env` before the first start. Payments don't move from one to the other.
