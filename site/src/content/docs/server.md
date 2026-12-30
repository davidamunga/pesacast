---
title: Server
search: Self-hosted server for M-PESA payments
description: Set up your own PesaCast server with one command. It gets M-PESA payments from all your phones, keeps them and shows them in a browser.
intro: Your server gets payments from all your phones, keeps them, shows them in a browser and passes them on to your software.
---

> **You run it, so nobody else has your payments.** It also means that you look after it: updates, and copies of the backups.

## What you need

- **A Linux server** that you rent or own, with a public IPv4 address. Ubuntu, Debian, AlmaLinux and most others with systemd work, on Intel, AMD or 64-bit ARM. A small one is enough.
- **A domain name.** Pick the address with care, like `pay.example.co.ke`. Every phone and system uses it, so changing it later means going to each one.
- **PesaCast 0.10.0 or newer** on the phone that gets the M-PESA messages.

Everything runs on that server: the web pages, the database, the backups and the certificate for `https`. There is nothing else to rent. A computer in the shop works too, through [Cloudflare Tunnel](/docs/cloudflare-tunnel).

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

1. Open the setup link that the installer printed. Make your account and name your business. For a new link, run `sudo pesacast setup-link`.

2. Press **Add number**, and enter a name and the M-PESA number. The page shows an address, an access token and a signing secret. It is easiest to do this on the phone itself, so that you can copy them.
3. On the phone that gets that number's messages, open PesaCast, then **Destinations** and **Your server**. Enter the three and press **Save and send test**. If the phone still shows its setup steps, press **Add your server** there.

The page says when the phone is connected. Send yourself a small payment, and see that it shows on **Payments**.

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

What was there before is moved aside, not deleted. [What else changes](https://github.com/davidamunga/pesacast/blob/main/server/README.md#back-up-and-restore) when you restore.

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

2. [Install it](#install-it) with the same address.
3. Put the newest backup back, with its key:

   ```bash
   ls backups
   sudo pesacast restore ./backups/pesacast-DATE.db --key ./secret.key
   ```

The old data stays in Docker, in the volume `pesacast_data`. Delete it when you have seen your payments in the new one. To stay with Docker, install with `--docker` in step 2 and skip step 3: it goes on with that volume.

## Postgres

You don't need it. SQLite is the default, and only with SQLite does the server make its own backups. To use Postgres anyway, set `PESACAST_DATABASE_URL` before you make your account: in `/etc/pesacast/pesacast.env`, or in `.env` with Docker. Then restart. Payments don't move from one to the other.
