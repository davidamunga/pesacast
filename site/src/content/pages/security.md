---
title: How it stays yours
search: What PesaCast can read, and where it goes
description: What PesaCast can see on the phone, where payments go, how they are protected, and what nobody else has checked yet.
intro: What the app can see, where your payments go, how they are protected, and what nobody else has checked yet.
---

## What it can see

Android's SMS permission is all or nothing, so the app receives every message that comes in. It keeps only messages from MPESA. The rest are not stored, not logged and not passed on. [Read the code that does it](https://github.com/davidamunga/pesacast/blob/main/android/app/src/main/kotlin/com/pesacast/android/sms/SmsReceiver.kt).

It can't send messages, and it can't see your contacts or files. It never writes message text, tokens or secrets to its log, and a test stops us from adding that by mistake.

## Where payments go

- **To the desktop app over Wi-Fi.** Encrypted, with new keys for every connection. Only a computer with your pairing token can join. The token itself is never sent.
- **To the desktop app over Bluetooth.** Short range, but PesaCast adds no encryption of its own. Use Wi-Fi if others are close.
- **To your server or software.** Only if you turn it on, only over `https`, and signed if you set a secret.
- **To us.** Never. There is no PesaCast account, and the apps and the server don't count or track anything. The apps and the server do ask GitHub if there is a newer version. GitHub then sees the IP address, and nothing about your payments. You can turn this off on the server in **Settings**, and in the Android app under **Check this phone**.

## What is kept on the phone

The payments, so that the app can show them. Payments that wait to be sent are kept for 90 days at most. Your tokens and secrets are encrypted with a key in Android's secure storage. Android's backups are turned off for the app, so none of this is copied off the phone.

## What is kept on a server

If you run one, it keeps every payment, and what the phones sent, as it came, for 30 days. Every 15 minutes, each phone also tells it that it still works: its battery level, whether it is charging, whether PesaCast can read messages, how many payments wait, and the app's version. Never where it is. Other servers get this only if they ask for it. It makes a backup every night on its own disk. Tokens and secrets are never stored as plain text.

A company that you rent the server from could technically read it. If you use Cloudflare Tunnel, Cloudflare passes the payments on, and could technically read them too.

## This website

Cloudflare hosts it, and counts visits for us: which pages people open, from which country, with what kind of browser and device, and how fast the pages load. This sets no cookies, and Cloudflare says that it uses no personal data and doesn't follow people from one website to another.

The script that counts is the only one here that isn't ours. If your browser blocks it, every page works the same.

## Installing it safely

Each release has a SHA-256 checksum. The setup script refuses a file that doesn't match. Play Protect may ask about the app. Choose to go on, and don't turn Play Protect off.

## What nobody else has checked

> **The Wi-Fi encryption hasn't had an independent review.** It is built from standard parts (ECDH, HKDF and AES-GCM), and both apps must pass the same tests, but the way they are put together is ours. The [design and our open questions](https://github.com/davidamunga/pesacast/blob/main/docs/security/wifi-handshake-review-request.md) are public. If you can review it, please do.

Whoever learns your pairing token can connect as you. Make a new one in the app to shut them out.

## Report a problem

Don't post a security problem in a public issue. Follow [SECURITY.md](https://github.com/davidamunga/pesacast/blob/main/SECURITY.md), and leave out real messages and tokens.
