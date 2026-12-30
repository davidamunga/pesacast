---
title: Choose your setup
search: Desktop app, server or webhook for M-PESA
description: Get M-PESA payments off the phone with a desktop app, your own server or your own software. What each one is for and what it needs.
intro: Every setup starts with the app on the phone. What differs is where the payments go.
---

## Compare them

| | Desktop app | PesaCast server | Your own software |
|---|---|---|---|
| Choose it for | One phone and one computer | Several phones, or payments from anywhere | A website or till system, with nothing in between |
| Payments show | In a list, with a notification | On a web page you sign in to | Where you build it |
| You need | A Mac or Windows computer | A domain name, and a rented server or a computer that stays on | An `https://` address and a developer |
| Without internet | Keeps working | The phone keeps payments, then sends them | The phone keeps payments, then sends them |
| Set it up | [Desktop app](/docs/desktop) | [Server](/docs/server) | [Straight from the phone](/docs/from-the-phone) |

You can use more than one at the same time. The phone sends each payment to every destination that is on, and each of up to 5 servers works by itself.

## Which one to pick

- **You have one counter.** Use the desktop app. There is nothing to rent and nothing to look after.
- **You have several phones or shops.** Use a server. It keeps all payments in one place, and people can look from any browser.
- **You want orders marked as paid.** Use a server and its [webhook](/docs/webhook). It keeps every payment, tries again when your site is down, and has an [API](/docs/api) to look payments up.

Can you get Safaricom's own API? [Compare it with PesaCast](/docs/daraja) first.

## How long payments wait

When a server can't be reached, the phone keeps up to 500 payments for 7 days, and sends them when the server is back. A payment that waits longer is dropped from the queue. It is still in your M-PESA messages.
