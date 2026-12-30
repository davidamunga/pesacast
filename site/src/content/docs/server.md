---
title: Server
search: Self-hosted server for M-PESA payments
description: Set up your own PesaCast server with Docker in three steps. It gets M-PESA payments from all your phones and shows them in a browser.
intro: Your own server gets the payments from all your phones and shows them in a browser. Three steps set it up.
---

You need a **domain name**, and a **Linux server** that you rent or own, with [Docker](https://docs.docker.com/engine/install/) on it.

## 1. Point a name at your server

Where you manage your domain, add an `A` record, like `pay.example.co.ke`, with your server's IP address. At Cloudflare, set it to **DNS only**.

<a id="install-it"></a>

## 2. Install it

Paste this on your server, with your own address in place of `pay.example.co.ke`:

```bash
mkdir -p ~/pesacast && cd ~/pesacast
curl -fsSLO https://pesacast.com/compose.yaml
echo "PESACAST_DOMAIN=pay.example.co.ke" > .env
docker compose up -d --wait
docker compose logs server
```

This downloads one file, which tells Docker what to run: PesaCast, its database, and `https` with a certificate that renews itself.

The database is Postgres, and there is nothing to set up. To use your own Postgres, or SQLite, [choose your database](/docs/server-database) first.

## 3. Open the link

The last command shows a link. Open it and make your account. Then press **Add number**, and follow the page to [connect your phone](/docs/phone).

Send yourself a small payment. It shows on **Payments**. Payments to a till or paybill don't show yet.

**That's it.** Next, [copy the backups](/docs/server-care#back-it-up) to another computer.

## If it doesn't work

- **`permission denied`, or curl can't write its output:** run `sudo -i`, then start step 2 again.
- **You typed the wrong address:** paste step 2 again with the right one.
- **`docker: command not found`:** [install Docker](https://docs.docker.com/engine/install/). The quickest way is `curl -fsSL https://get.docker.com | sh`.
- **The page doesn't open:** run `docker compose logs caddy`. Most often the name doesn't point to the server yet, or the company you rent from blocks ports 80 and 443.
- **A port is already in use:** nginx or something else is on the server. See [beside another web server](/docs/server-other#beside-another-web-server).

There is [more help](/docs/troubleshooting#the-server).

## Something else?

- **It runs on a computer in the shop:** use [Cloudflare Tunnel](/docs/cloudflare-tunnel).
- <a id="other-ways-to-install"></a><a id="beside-another-web-server"></a>**You have nginx or another web server:** see [other setups](/docs/server-other#beside-another-web-server).
- **You want your own Postgres, or SQLite:** see [choose your database](/docs/server-database).
- <a id="move-from-docker-compose"></a>**You installed it before with `apt`, `dnf` or the script:** see [how to move](/docs/server-other#move-from-the-package).
