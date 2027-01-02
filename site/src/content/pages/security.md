---
title: How it stays yours
search: What PesaCast can read, and where it goes
description: What PesaCast can see on the phone, where payments go, how they are protected, and what nobody else has checked yet.
intro: What PesaCast can see, and where your payments go.
---

- It keeps only messages from MPESA, and ignores the rest.
- Payments go only to the places you choose. Never to us.
- It can't send money or messages.

## What it can see

Android's SMS permission is all or nothing, so the app receives every message. Those that aren't from MPESA are not stored, logged or passed on. [Read the code that does it](https://github.com/davidamunga/pesacast/blob/main/android/app/src/main/kotlin/com/pesacast/android/sms/SmsReceiver.kt).

It can't see your contacts or files. It never writes message text, tokens or secrets to its log.

## Where payments go

- **To the desktop app over Wi-Fi.** Encrypted, with new keys for every connection. Only a computer with your pairing token can join. The token itself is never sent.
- **To the desktop app over Bluetooth.** Short range, but PesaCast adds no encryption of its own. Use Wi-Fi if others are close.
- **To your server or software.** Only if you turn it on, only over `https`, and signed if you set a secret.
- **To us.** Never. There is no PesaCast account, and nothing is tracked. The apps and the server ask GitHub if there is a newer version. GitHub sees your IP address, and nothing about your payments. You can turn this off on the server in **Settings**, and in the Android app under **Check this phone**.

## What is kept on the phone

Your payments. Those that wait to be sent are kept for 90 days at most. Tokens and secrets are encrypted. Android's backups are off for the app, so none of this is copied off the phone.

## What is kept on a server

Every payment, and for 30 days also what the phones sent, as it came. Tokens and secrets are never stored as plain text. It makes a backup every night on its own disk.

**Check-ins.** Every 15 minutes, each phone tells your server its battery level, if it is charging, if it can read messages, how many payments wait, and the app's version. Never where it is. Other servers get this only if they ask for it.

If you rent a server or use Cloudflare Tunnel, that company could technically read your payments.

## This website

Cloudflare hosts it and counts visits: pages, country, kind of browser and device, and loading speed. It sets no cookies, and Cloudflare says that it uses no personal data and doesn't follow people between websites. You can block its script, and every page still works.

## Installing it safely

Each release has a SHA-256 checksum. The setup script refuses a file that doesn't match. If Play Protect asks about the app, choose to go on. Don't turn Play Protect off.

## What nobody else has checked

> **The Wi-Fi encryption hasn't had an independent review.** It is built from standard parts (ECDH, HKDF and AES-GCM), and both apps must pass the same tests, but the way they are put together is ours. The [design and our open questions](https://github.com/davidamunga/pesacast/blob/main/docs/security/wifi-handshake-review-request.md) are public. If you can review it, please do.

Anyone on your network who has your pairing token can see your payments. Get a new one in the app to shut them out.

## Report a problem

Don't post a security problem in a public issue. Follow [SECURITY.md](https://github.com/davidamunga/pesacast/blob/main/SECURITY.md), and leave out real messages and tokens.
