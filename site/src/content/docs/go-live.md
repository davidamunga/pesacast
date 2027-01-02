---
title: Before you go live
search: M-PESA integration checklist
description: What to check before real orders depend on M-PESA payments from PesaCast, from signatures to payments that arrive twice.
intro: Go through this list before real orders depend on it.
---

## Your software

- A request without a correct signature gets `401`.
- The same request sent twice gives one payment.
- If your program is stopped halfway, the order is credited once when the payment comes again.
- `sent` and `paid` are not counted as money received.
- The amount is checked, not only the code.
- A person checks your M-PESA balance before anything is released. If it has to be automatic, [use Daraja](/docs/daraja).
- The secret and the key are not in your code, your logs or a web page.
- You [catch up with the API](/docs/api#catch-up-on-what-you-missed) after your own server was off.

## The phone

- It is plugged in, and nobody uses it for other things.
- You sent yourself a small payment, and it arrived with the screen off.
- You did the same an hour later. That shows whether the phone puts PesaCast to sleep.

## The server

- You copied a backup and `secret.key` to another computer, and keep the two apart.
- Someone looks at **Payments** now and then. A paused webhook shows there.
- Someone knows how to [update it](/docs/server-care#update-it).
