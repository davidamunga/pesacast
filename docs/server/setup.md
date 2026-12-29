# Set up your PesaCast server

The server gets payments from your phones, keeps them, shows them in a browser, and passes them on to your own software. You run it, so nobody else has your payments. If you only want payments on one computer in the shop, you do not need it: use the [desktop app](https://github.com/davidamunga/pesacast/releases).

**An SMS is not proof of payment.** See [why](../webhooks.md#sms-is-not-proof-of-payment).

1. [Choose where it runs](#choose-where-it-runs)
2. [Install it](#install-it)
3. [Connect your first phone](#connect-your-first-phone)
4. [Keep it safe](#keep-it-safe)
5. [Update](#update)
6. [When something is wrong](#when-something-is-wrong)

## Choose where it runs

| | A computer in the shop, through Cloudflare | A rented server |
|---|---|---|
| Choose it if | You have a computer that is always on | You want it to work when the shop has no power or internet |
| You need | A domain name that is on Cloudflare | A domain name, and a server with ports 80 and 443 open |
| Cost | The domain name. [Cloudflare Tunnel](https://developers.cloudflare.com/tunnel/) works on the free plan | The domain name and the server's rent |
| Who could read your payments | You, and technically Cloudflare, which passes them on | You, and technically the company you rent from |
| In this guide | `tunnel` | `domain` |

If the shop's internet goes down, phones on mobile data cannot reach a computer in the shop. **Nothing is lost at once:** each phone keeps up to 500 payments for 7 days and sends them when the server is back.

Both need [Docker](https://docs.docker.com/get-started/get-docker/), and PesaCast 0.10.0 or newer on the phone that gets the M-PESA messages ([how to install it](../phone-setup.md)).

**Choose the address with care.** Every phone and system uses it, so changing it later means going to each one.

**What does not work:** Cloudflare Workers, Cloudflare Containers, and other places that start with an empty disk each time. The server keeps your payments in a file on its disk. Run one copy only, never two on the same data.

## Install it

> **The first version is not published yet.** Until it is, [build it from the repository](../../server/README.md#run-it-with-docker), with the same `.env` as below.

Make a folder and put two files in it:

```bash
mkdir pesacast && cd pesacast
curl -fL -o compose.yaml https://raw.githubusercontent.com/davidamunga/pesacast/main/server/deploy/compose.yaml
curl -fL -o .env https://raw.githubusercontent.com/davidamunga/pesacast/main/server/deploy/.env.example
```

Open `.env` in a text editor. Then follow one of these.

### Through Cloudflare (`tunnel`)

Your domain must [be on Cloudflare](https://developers.cloudflare.com/fundamentals/manage-domains/add-site/) first.

1. In the [Cloudflare dashboard](https://dash.cloudflare.com/), go to **Networking > Tunnels** and select **Create Tunnel**. Name it `pesacast`.
2. Choose **Docker**. From the command it shows, copy only the long text that starts with `eyJ`. Do not run the command.
3. Fill in `.env`:

   ```bash
   PESACAST_DOMAIN=pay.example.co.ke
   COMPOSE_PROFILES=tunnel
   TUNNEL_TOKEN=eyJ...
   ```

4. Run `docker compose up -d`. The tunnel's page at Cloudflare soon says that it is healthy.
5. On that page, under **Routes**, select **Add route > Published application**. Enter the same name as in `.env`, and `http://server:8080` as the **Service URL**.
6. Turn **Bot Fight Mode** off for this domain, under **Security > Settings**. It can challenge phones and your software as if they were bots, and [no rule can make an exception](https://developers.cloudflare.com/bots/get-started/bot-fight-mode/#limitations).

- **Never put Cloudflare Access, another login page or a redirect in front of this name.** The phone deletes a payment that is redirected. The server has its own sign-in.
- **Keep the tunnel token secret.** Whoever has it can receive your payments in place of your server.
- A quick tunnel (`trycloudflare.com`) is only for trying things. Its address changes each time, and Payments does not update by itself through it.

### On a rented server (`domain`)

1. Where you manage your domain, add an `A` record from the name to the server's IP address.
2. Open ports 80 and 443. No other web server may be using them.
3. Set `PESACAST_DOMAIN=pay.example.co.ke` in `.env`.
4. Run `docker compose up -d`. [Caddy](https://caddyserver.com/) gets the certificate for HTTPS by itself.

### Postgres in place of SQLite

You do not need it. SQLite is the default, and only with SQLite does the server make its own backups. To use Postgres anyway, follow the last lines of `.env` before the first start. Payments do not move from one to the other.

## Connect your first phone

1. Run `docker compose logs server` and open the setup link in it. Make your account and name your business.
2. Press **Add number**, and enter a name and the M-PESA number or till. The page then shows an address, an access token and a signing secret. It is easiest to do this on the phone itself, so that you can copy them.
3. On the phone that gets that number's M-PESA messages, open PesaCast, then **Destinations > Your server**, enter the three and press **Save and send test**. If the phone is still showing its setup steps, press **Add your server** there instead.

The page says when the phone is connected. The next payment shows on **Payments**.

> **Not every M-PESA message is read yet.** The messages of business tills and paybills, with a "Utility balance", and reversals are missing. The phone app counts what it could not read. Send yourself a payment and see that it shows up before you rely on it.

To send payments on to a website, a till system or a script, open **Integrations** and give your developer the [integration guide](integrate.md).

## Keep it safe

Every night at 3 AM the server backs up its database. **Settings** shows the backups. They are on the same disk, so they do not help when that disk breaks. Copy them to another computer:

```bash
docker compose cp server:/data/backups .
docker compose cp server:/data/secret.key .
```

- **Copy the key once, and keep it apart from the backups.** Without it you keep your payments, but every phone and webhook has to be connected again.
- **Never run `docker compose down -v`.** It deletes every payment, and the backups with them.
- With Postgres the server makes no backups. Use `pg_dump`, or your provider's backups.

How to restore, also on a new computer: [Back up and restore](../../server/README.md#back-up-and-restore).

## Update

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

4. Check it:

   ```bash
   docker compose exec server pesacast-server version
   ```

Phones keep their payments during the few seconds that it is off, and send them after it.

**To go back,** set the old version in `.env` and run `docker compose up -d`. Your payments stay, also those that came in since. Restore a backup only if the data itself is damaged, because payments that came after the backup are then not in it.

`docker compose pull` also updates Caddy or cloudflared, so run it now and then even without a new PesaCast version.

## When something is wrong

| You see | Do this |
|---|---|
| The page does not open (`domain`) | Run `docker compose logs caddy`. Most often the domain does not point to this computer yet, or a port is closed |
| The page does not open (`tunnel`) | Run `docker compose logs cloudflared`. If it asks for a tunnel, `TUNNEL_TOKEN` is missing |
| Error 1033 from Cloudflare | cloudflared is not running or not connected |
| Error 502 | The server is off, or the **Service URL** is not `http://server:8080` |
| The phone says it was refused, with 403 | Something in front of the server blocks it. Turn off Bot Fight Mode and login pages. The phone keeps its payments; press send again there |
| The setup link has expired | `docker compose exec server pesacast-server setup-link` |
| You forgot the owner's password | `docker compose exec server pesacast-server reset-owner` |
| Payments stopped | Open **Numbers** to see when each phone was last heard from. Then open PesaCast on that phone |
