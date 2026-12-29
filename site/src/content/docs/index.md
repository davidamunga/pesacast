---
title: What PesaCast is
search: How PesaCast reads M-PESA messages
description: PesaCast reads M-PESA payment messages on an Android phone and passes each payment on to a computer, a browser or your own software.
intro: An Android app that reads the M-PESA messages on a phone, and passes each payment on to where you need it.
---

## What it does

Safaricom sends a message to your phone for every payment. PesaCast runs on that phone. It picks up messages from MPESA, ignores all others, and takes out the amount, the name, the M-PESA code and the time. Then it sends the payment to one or more of these:

- **The desktop app**, on a Mac or Windows computer at the counter.
- **A PesaCast server**, which you run yourself. You see the payments of all your phones in a browser.
- **Your own software**, which gets each payment as a web request.

Not sure which you need? [Choose your setup](/docs/choose).

> **A message isn't proof of payment.** It can be faked, late or missing. For large amounts, check your M-PESA balance before you hand over the goods. Software shouldn't release anything by itself. [PesaCast or Daraja?](/docs/daraja)

## What it can't do

- **Tills and paybills.** It can't read those messages yet, with a "Utility balance". It works with payments sent to a phone number.
- **Reversals.** It doesn't read those messages yet. A payment that was reversed still shows as received.
- **Other wallets and banks.** It only understands M-PESA in Kenya.
- **iPhones.** They don't let apps read messages.
- **Move money.** It can't send money or messages, and it never asks for your PIN.

## Why it isn't on Google Play

Google Play lets only a few kinds of apps read messages, and passing payments on is not clearly one of them. So you install PesaCast from a file. Android may warn you about that. Each release has a checksum, so that you can [check the file](/docs/phone#install-it-from-a-computer) first.

## What it costs

Nothing. It is free software, and [the code is public](https://github.com/davidamunga/pesacast). If you run a server, you pay for its domain name, and for a rented server if you use one.
