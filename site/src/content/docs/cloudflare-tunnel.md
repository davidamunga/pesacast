---
title: Cloudflare Tunnel
search: Cloudflare Tunnel for a PesaCast server
description: Reach a PesaCast server on a computer in the shop from anywhere, through a free Cloudflare Tunnel.
intro: Makes a server on a computer in the shop reachable from anywhere, without opening your network.
---

## What you need

- A computer in the shop that is always on, with [Docker](https://docs.docker.com/get-started/get-docker/).
- A domain name that is [on Cloudflare](https://developers.cloudflare.com/fundamentals/manage-domains/add-site/). The tunnel works on the free plan.

If the shop's internet goes down, phones on mobile data can't reach the server. Each phone keeps up to 500 payments for 7 days, and sends them when it is back.

## Make the tunnel

1. In the [Cloudflare dashboard](https://dash.cloudflare.com/), open **Networking**, then **Tunnels**, and select **Create Tunnel**. Name it `pesacast`.
2. Choose **Docker**. From the command it shows, copy only the long text that starts with `eyJ`. Don't run the command.
3. Do [step 2](/docs/server#2-install-it) of the guide, but don't start it yet. Then open `.env` in a text editor. In `COMPOSE_PROFILES`, write `tunnel` in place of `domain`, and leave the rest of that line. Add your token below it:

   ```bash title=".env"
   TUNNEL_TOKEN=eyJ...
   ```

4. Start it. The tunnel's page at Cloudflare soon says that it is healthy.

   ```bash
   docker compose up -d --wait
   ```

> **Keep the tunnel token secret.** Whoever has it can receive your payments in place of your server.

## Point your name at it

1. On the tunnel's page, under **Routes**, select **Add route**, then **Published application**.
2. Enter the same name as in `.env`, and `http://server:8080` as the **Service URL**.

## Let the phones through

- Turn **Bot Fight Mode** off for this domain, under **Security**, then **Settings**. It can take phones and your software for bots, and [no rule can make an exception](https://developers.cloudflare.com/bots/get-started/bot-fight-mode/#limitations).
- Never put Cloudflare Access, another login page or a redirect in front of this name. The phone deletes a payment that is redirected. The server has its own sign-in.

A quick tunnel (`trycloudflare.com`) is only for trying things. Its address changes each time.

Next, [open the setup link](/docs/server#3-open-the-link). `docker compose logs server` shows it.
