---
title: When something is wrong
description: Payments that arrive late or not at all, a phone that is refused, a server that does not open, and what to do.
intro: Find what you see, and what to do about it.
---

## A payment didn't arrive

1. **Was it sent to a till or paybill?** PesaCast can't read those messages yet.
2. **Did the phone get the M-PESA message?** If not, it has no signal, or Safaricom is late.
3. **Does it show in PesaCast on the phone?** If not, open **Destinations**, then **Check this phone**. It says if the app is stopped, or can't read messages.
4. **Does the phone say it was sent?** If not, the destination on the phone says why.

## Payments arrive late, or stop after a while

The phone puts PesaCast to sleep. Open **Destinations**, then **Check this phone**, and finish the battery and auto-start steps. See [Phones](/phones#phones-that-stop-background-apps).

## Android won't allow the SMS permission

On Android 13 and newer, open the app's info screen, tap the three dots, and choose **Allow restricted settings**. Then allow SMS.

## The desktop app doesn't find the phone

- Both must be on the same network. A guest network often keeps devices apart.
- Type the IP address that the phone shows.
- Use the same version on the phone and the computer.

## The server

| You see | Do this |
|---|---|
| The page doesn't open, on a rented server | Run `docker compose logs caddy`. Most often the domain doesn't point to this computer yet, or a port is closed. |
| The page doesn't open, through a tunnel | Run `docker compose logs cloudflared`. If it asks for a tunnel, `TUNNEL_TOKEN` is missing. |
| Error 1033 from Cloudflare | `cloudflared` is not running or not connected. |
| Error 502 | The server is off, or the **Service URL** is not `http://server:8080`. |
| The phone was refused, with 403 | Something in front of the server blocks it. Turn off Bot Fight Mode and login pages. The phone keeps its payments; press **Try again now** there. |
| The setup link has expired | `docker compose exec server pesacast-server setup-link` |
| You forgot the owner's password | `docker compose exec server pesacast-server reset-owner` |
| Payments stopped | Open **Numbers** to see when each phone was last heard from. Then open PesaCast on that phone. |

## Your webhook is paused

It got `401` or `403`, or your address didn't accept a payment for 24 hours. Fix the cause, then open the webhook's page and press **Send a test and start again**. The payments that waited are sent, in order.

## Ask

[Open an issue](https://github.com/davidamunga/pesacast/issues/new/choose) and say which phone and versions you use. Leave out real messages, names, numbers and tokens. For a security problem, don't post it in public: [report it](/security#report-a-problem).
