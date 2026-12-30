---
title: Server
search: Self-hosted server for M-PESA payments
description: Set up your own PesaCast server with Docker in three steps. It gets M-PESA payments from all your phones and shows them in a browser.
intro: Your own server gets the payments from all your phones and shows them in a browser. Three steps set it up.
---

You need a **Linux server** that you rent or own, and a **domain name**.

## 1. Point a name at your server

Where you manage your domain, add an `A` record, like `pay.example.co.ke`, with your server's IP address. At Cloudflare, set it to **DNS only**.

<a id="install-it"></a>

## 2. Install it

PesaCast runs in Docker. If your server doesn't have it, this installs it. [Docker's own steps](https://docs.docker.com/engine/install/) are longer, and the more careful choice.

```bash
curl -fsSL https://get.docker.com | sh
```

**Choose a database.** Both are backed up every night, and you can [change later](/docs/server-other#change-the-database).

- **Postgres** suits most servers.
- **SQLite** is one file and needs less memory. It suits a small server or a single shop.

Paste the one you chose, with your own address in place of `pay.example.co.ke`:

```bash tab="Postgres"
mkdir -p ~/pesacast && cd ~/pesacast
curl -fsSLO https://pesacast.com/compose.yaml
[ -f .env ] || cat > .env <<END
PESACAST_DOMAIN=pay.example.co.ke
PESACAST_VERSION=0.2
COMPOSE_PROFILES=domain,postgres
POSTGRES_PASSWORD=$(openssl rand -hex 24)
END
```

```bash tab="SQLite"
mkdir -p ~/pesacast && cd ~/pesacast
curl -fsSLO https://pesacast.com/compose.yaml
[ -f .env ] || cat > .env <<END
PESACAST_DOMAIN=pay.example.co.ke
PESACAST_VERSION=0.2
COMPOSE_PROFILES=domain
END
```

Then start it:

```bash
docker compose up -d --wait
docker compose logs server
```

That also gets you `https`, with a certificate that renews itself. Do you have a Postgres already? [Use that one](/docs/server-other#your-own-postgres).

## 3. Open the link

The last command shows a link. Open it and make your account. Then press **Add number**, and follow the page to [connect your phone](/docs/phone).

Send yourself a small payment. It shows on **Payments**. Payments to a till or paybill don't show yet.

**That's it.** Next, [copy the backups](/docs/server-care#back-it-up) to another computer.

## If it doesn't work

- **`permission denied`, or curl can't write its output:** run `sudo -i`, then start step 2 again.
- **You typed the wrong address:** change it in the file `.env`, with `nano .env`. Then start it again. Pasting step 2 twice changes nothing in that file.
- **The page doesn't open:** run `docker compose logs caddy`. Most often the name doesn't point to the server yet, or the company you rent from blocks ports 80 and 443.
- **A port is already in use:** nginx or something else is on the server. See [beside another web server](/docs/server-other#beside-another-web-server).

There is [more help](/docs/troubleshooting#the-server).

## Something else?

- **It runs on a computer in the shop:** use [Cloudflare Tunnel](/docs/cloudflare-tunnel).
- <a id="other-ways-to-install"></a><a id="beside-another-web-server"></a>**You have nginx, or a Postgres of your own:** see [other setups](/docs/server-other).
- <a id="move-from-docker-compose"></a>**You installed it before with `apt`, `dnf` or the script:** see [how to move](/docs/server-other#move-from-the-package).
