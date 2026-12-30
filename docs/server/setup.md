# Set up your PesaCast server

The server gets payments from your phones, keeps them, shows them in a browser, and passes them on to your own software. You run it, so nobody else has your payments. If you only want payments on one computer in the shop, you do not need it: use the [desktop app](https://github.com/davidamunga/pesacast/releases).

**An SMS is not proof of payment.** See [why](../webhooks.md#sms-is-not-proof-of-payment).

1. [What you need](#what-you-need)
2. [Install it](#install-it), also [beside another web server](#beside-another-web-server)
3. [Connect your first phone](#connect-your-first-phone)
4. [Look after it](#look-after-it): [back up](#back-it-up), [update](#update-it), [reset or remove](#reset-or-remove-it)
5. [With Docker by hand](#with-docker-by-hand), and [through Cloudflare Tunnel](#through-cloudflare-tunnel)
6. [When something is wrong](#when-something-is-wrong)

## What you need

- **A Linux server** that you rent or own, with a public IPv4 address. Ubuntu, Debian, AlmaLinux and most others with systemd work, on Intel, AMD or 64-bit ARM. A small one is enough.
- **A domain name.** Pick the address with care, like `pay.example.co.ke`. Every phone and system uses it, so changing it later means going to each one.
- **PesaCast 0.10.0 or newer** on the phone that gets the M-PESA messages.

Everything runs on that server: the web pages, the database, the backups and the certificate for `https`. There is nothing else to rent. A computer in the shop works too, through [Through Cloudflare](#through-cloudflare-tunnel).

It doesn't work on Cloudflare Workers, Cloudflare Containers, or other places that start with an empty disk each time.

## Install it

1. Where you manage your domain, add an `A` record from the name to the server's IP address. At Cloudflare, set it to **DNS only**.
2. If the company you rent from has a firewall in its dashboard, let in ports 80 and 443.
3. Sign in to the server, and run this with your own address in the last line:

   ```bash
   VERSION=0.1.1
   SOURCE=https://github.com/davidamunga/pesacast/releases/download
   curl -fLO $SOURCE/pesacast-server@$VERSION/install.sh
   sudo sh install.sh pay.example.co.ke
   ```

4. It says what it will do, and asks before it changes anything. At the end it prints a link. Open it, make your account, and [connect your first phone](#connect-your-first-phone).

The link makes its first visitor the owner, so don't share it. If something goes wrong, correct what it says and run the last line again. It repairs what is there and keeps your data.

## What the installer does

It looks at what already uses ports 80 and 443, and fits in:

| On your server | What happens |
|---|---|
| Nothing uses the ports | PesaCast serves `https` itself, and renews its own certificate |
| nginx | It adds one site to nginx, and Certbot gets the certificate |
| Caddy | It adds one site to Caddy, which gets the certificate |
| Something else | It stops and changes nothing. See [below](#beside-another-web-server) |

Your other sites stay as they are. If nginx or Caddy doesn't accept the new site, it is taken out again.

PesaCast runs as a Linux service under a user of its own, which can write only its own data. It starts again after a crash or a restart. Certificates come from Let's Encrypt, so installing means accepting [its terms](https://letsencrypt.org/repository/).

**Do you prefer Docker?** Add `--docker`. The commands below stay the same. For all options, run `sh install.sh --help`.

## Beside another web server

For Apache, HAProxy, a tunnel or anything else, let PesaCast listen on the server only:

```bash
sudo sh install.sh pay.example.co.ke --proxy none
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

## Connect your first phone

1. Open the setup link that the installer printed. For a new one, run `sudo pesacast setup-link`. Make your account and name your business.
2. Press **Add number**, and enter a name and the M-PESA number or till. The page then shows an address, an access token and a signing secret. It is easiest to do this on the phone itself, so that you can copy them.
3. On the phone that gets that number's M-PESA messages, open PesaCast, then **Destinations > Your server**, enter the three and press **Save and send test**. If the phone is still showing its setup steps, press **Add your server** there instead.

The page says when the phone is connected. The next payment shows on **Payments**.

> **Not every M-PESA message is read yet.** The messages of business tills and paybills, with a "Utility balance", and reversals are missing. The phone app counts what it could not read. Send yourself a payment and see that it shows up before you rely on it.

To send payments on to a website, a till system or a script, open **Integrations** and give your developer the [integration guide](integrate.md).

## Look after it

| Command | What it does |
|---|---|
| `sudo pesacast status` | Shows what runs, and what needs attention |
| `sudo pesacast logs` | Shows what the server says |
| `sudo pesacast update` | Makes a backup and updates. Goes back by itself if the new version doesn't start |
| `sudo pesacast backup` | Makes a backup now |
| `sudo pesacast restore <file>` | Puts a backup back |
| `sudo pesacast setup-link` | Prints a new link to make the first account |
| `sudo pesacast reset-owner` | Prints a link that sets a new password for the owner |
| `sudo pesacast address <name>` | Moves to another address |
| `sudo pesacast reset` | Starts again with no data |
| `sudo pesacast uninstall` | Removes PesaCast |

## Back it up

Every night at 3 AM the server backs up its database. **Settings** shows the backups. They are on the same disk, so they don't help when that disk breaks. Copy them often: a payment that came after your last copy is lost with the disk.

Run these on **your own computer**. The first makes a backup and copies it, and the second copies the key that belongs to it:

```bash
SERVER=root@pay.example.co.ke
ssh $SERVER pesacast backup - > pesacast.db
ssh $SERVER pesacast key > secret.key
```

If you sign in under another name than `root`, use that name and put `sudo` before `pesacast`.

**Copy the key once, and keep it apart from the backups.** Without it you keep your payments, but every phone and webhook has to be connected again.

To put a backup back, copy the two files to the server and run:

```bash
sudo pesacast restore ./pesacast.db --key ./secret.key
```

What was there before is moved aside, not deleted. [What else changes](../../server/README.md#back-up-and-restore) when you restore.

## Update it

The server never updates by itself. [What changed](https://github.com/davidamunga/pesacast/blob/main/server/CHANGELOG.md) says if a version needs anything special.

```bash
sudo pesacast update
```

Phones keep their payments during the few seconds that it is off, and send them after it.

## Reset or remove it

- **Start again:** `sudo pesacast reset` gives you an empty PesaCast. The old data goes to a folder that it names, and you delete that yourself.
- **Remove it, and keep the payments:** `sudo pesacast uninstall`. Install it again later, and they are back.
- **Remove everything:** `sudo pesacast uninstall --delete-data` also deletes every payment, backup and key on the server. It asks you to type the address first.

Removing it also takes its site and certificate out of nginx or Caddy, and closes the ports that it opened in the firewall. Certbot stays if it was installed.

## With Docker by hand

Use this for [Cloudflare Tunnel](#through-cloudflare-tunnel), for a proxy in a container, or when you want to see every step. It needs [Docker](https://docs.docker.com/get-started/get-docker/) with Compose 2.23.1 or newer.

### Get the files

```bash
mkdir pesacast && cd pesacast
SOURCE=https://raw.githubusercontent.com/davidamunga/pesacast/main/server/deploy
curl -fL -o compose.yaml $SOURCE/compose.yaml
curl -fL -o .env $SOURCE/.env.example
```

For a tunnel, go on with [Cloudflare Tunnel](#through-cloudflare-tunnel). Otherwise open `.env` in a text editor, set `PESACAST_DOMAIN` to your address, and start it. Ports 80 and 443 must be free:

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

## Through Cloudflare Tunnel

This suits a computer in the shop that is always on. Technically, Cloudflare could then read your payments, because it passes them on. If the shop's internet goes down, phones on mobile data cannot reach the server: each keeps up to 500 payments for 7 days, and sends them when it is back.

First [get the files](#get-the-files).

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

2. [Install it](#install-it) with the same address.
3. Put the newest backup back, with its key:

   ```bash
   ls backups
   sudo pesacast restore ./backups/pesacast-DATE.db --key ./secret.key
   ```

The old data stays in Docker, in the volume `pesacast_data`. Delete it when you have seen your payments in the new one. To stay with Docker, install with `--docker` in step 2 and skip step 3: it goes on with that volume.

## Postgres

You don't need it. SQLite is the default, and only with SQLite does the server make its own backups. To use Postgres anyway, set `PESACAST_DATABASE_URL` before you make your account: in `/etc/pesacast/pesacast.env`, or in `.env` with Docker. Then restart. Payments don't move from one to the other.

## When something is wrong

| You see | Do this |
|---|---|
| The page does not open | Run `sudo pesacast status`. Most often the domain does not point to this server yet, or the company you rent from blocks port 80 or 443. With Docker by hand: `docker compose logs caddy` |
| The page does not open, through a tunnel | Run `docker compose logs cloudflared`. If it asks for a tunnel, `TUNNEL_TOKEN` is missing |
| Error 1033 from Cloudflare | cloudflared is not running or not connected |
| Error 502 | The server is off, or the **Service URL** is not `http://server:8080` |
| The phone says it was refused, with 403 | Something in front of the server blocks it. Turn off Bot Fight Mode and login pages. The phone keeps its payments; press send again there |
| The setup link has expired | `sudo pesacast setup-link`. With Docker by hand: `docker compose exec server pesacast-server setup-link` |
| You forgot the owner's password | `sudo pesacast reset-owner`. With Docker by hand: `docker compose exec server pesacast-server reset-owner` |
| Payments stopped | Open **Numbers** to see when each phone was last heard from. Then open PesaCast on that phone |
