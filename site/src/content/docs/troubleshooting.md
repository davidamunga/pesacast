---
title: When something is wrong
search: M-PESA payments not showing or late
description: M-PESA payments that arrive late or not at all, a phone that is refused, a server that does not open, and what to do.
intro: Find what you see, and what to do about it.
---

## A payment didn't arrive

1. **Was it sent to a paybill?** PesaCast can't read those messages yet. Tills work from version 0.13 of the app.
2. **Did the phone get the M-PESA message?** If not, see [the next part](#the-phone-gets-no-m-pesa-message).
3. **Does it show in PesaCast on the phone?** If not, open **Destinations**, then **Check this phone**. It says if the app is stopped, or can't read messages.
4. **Does the phone say it was sent?** If not, the destination on the phone says why.

## The phone gets no M-PESA message

PesaCast reads the message when it reaches the phone. It can't fetch one that never came. First check your M-PESA balance or statement, to see if the money is there. Then, on the phone:

1. Check that it has signal, and restart it.
2. Look in the spam and blocked messages of your messages app. Unblock `MPESA` if it is there.
3. Delete old messages if the phone's storage is full.
4. If other people also wait for theirs, Safaricom is late. The messages often come later, and PesaCast then passes them on.

Still nothing? Ask Safaricom. A payment whose message never comes doesn't show in PesaCast.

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
| The page doesn't open, on a rented server | Run `docker compose logs caddy`. Most often the domain doesn't point to this server yet, or the company you rent from blocks port 80 or 443. |
| The page doesn't open, through a tunnel | Run `docker compose logs cloudflared`. If it asks for a tunnel, `TUNNEL_TOKEN` is missing. |
| Error 1033 from Cloudflare | `cloudflared` is not running or not connected. |
| Error 502 | The server is off, or the **Service URL** is not `http://server:8080`. |
| The phone was refused, with 403 | Something in front of the server blocks it. Turn off Bot Fight Mode and login pages. The phone keeps its payments; press **Try again now** there. |
| `Permission denied`, or curl's `Failure writing output` | Run `sudo -i` first, then the command again. |
| `docker: command not found` | [Install Docker](https://docs.docker.com/engine/install/). |
| You typed the wrong address | Paste [step 2](/docs/server#2-install-it) again with the right one. |
| `no configuration file provided` | Go to the folder with your `compose.yaml` first: `cd ~/pesacast` |
| `port is already allocated` or `address already in use` | Another web server has ports 80 and 443. See [beside another web server](/docs/server-other#beside-another-web-server). |
| `database is empty, but` | You changed the database without moving your payments. [Do that first](/docs/server-database#change-the-database). |
| `password authentication failed` | The user or password of your own Postgres, in `.env`, is wrong. In a password, `@ : / # ? %` have to be [written differently](https://developer.mozilla.org/en-US/docs/Glossary/Percent-encoding). |
| The setup link has expired | `docker compose exec server pesacast-server setup-link` |
| You forgot your password | Ask an owner for a link: **Settings**, **Staff**, your name, **Make link** |
| You lost the phone with your codes | Use a recovery code. Or ask an owner: **Settings**, **Staff**, your name, **Reset** |
| **Passkeys** says "Not available here" | They need your server's own web address. Open PesaCast there, not at an IP address. |
| The only owner forgot the password, or lost the phone | `docker compose exec server pesacast-server reset-owner` |
| A phone shows as offline | It made no contact for 45 minutes. Charge it, turn it on and check its internet, then open PesaCast on it. If it keeps happening while the phone is on, finish the battery and auto-start steps under **Check this phone**. |
| A number doesn't say if its phone is working | Update PesaCast on that phone, then send a test from it. |
| Payments stopped | Open **Numbers** to see if each phone is working. Then open PesaCast on that phone. |

## Your webhook is paused

It got `401` or `403`, or your address didn't accept a payment for 24 hours. Fix the cause, then open the webhook's page and press **Send a test and start again**. The payments that waited are sent, in order.

## Ask

[Open an issue](https://github.com/davidamunga/pesacast/issues/new/choose) and say which phone and versions you use. Leave out real messages, names, numbers and tokens. For a security problem, don't post it in public: [report it](/security#report-a-problem).
