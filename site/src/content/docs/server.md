---
title: Server
search: Self-hosted server for M-PESA payments
description: Set up your own PesaCast server with Docker in three steps. It gets M-PESA payments from all your phones and shows them in a browser.
intro: Your own server gets the payments from all your phones and shows them in a browser. Someone who knows Linux sets it up in three steps.
---

You need a **domain name**, and a **Linux server** that you rent or own, with [Docker](https://docs.docker.com/engine/install/) on it. Without a server, use the [desktop app](/docs/desktop).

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

This runs PesaCast, and gets the certificate for `https`.

## 3. Open the link

The last command shows a link. Open it and make your account. Then press **Add number**, and follow the page to [connect your phone](/docs/phone).

Send yourself a small payment. It shows on **Payments**. Payments to a till show too. Payments to a paybill don't yet.

**That's it.** Next, [copy the backups](/docs/server-care#back-it-up) to another computer.

**It didn't work?** [Find what you see](/docs/troubleshooting#the-server).

<a id="other-ways-to-install"></a><a id="beside-another-web-server"></a><a id="move-from-docker-compose"></a>

## If yours is different

- [nginx or Apache is on the server](/docs/server-other)
- [The computer is in the shop](/docs/cloudflare-tunnel), not rented
- [You want the payments in your own Postgres](/docs/server-database)
- [You have version 0.2](https://github.com/davidamunga/pesacast/blob/main/docs/server/from-0.2.md)
