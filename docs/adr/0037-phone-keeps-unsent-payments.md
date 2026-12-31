# ADR-0037: Keep a payment on the phone until the server takes it

- **Status:** Accepted. Amends [ADR-0013](0013-phone-webhook-delivery.md): the size and age of the queue, and what redirects and some `4xx` answers do
- **Date:** 2026-12-31

## Context

[ADR-0013](0013-phone-webhook-delivery.md) made the phone give up on a payment in cases that say nothing about the payment:

- A redirect, `404`, `405`, `410` or `425`. A login page in front of the server, a tunnel that is off or a wrong rule in a proxy answers like this for every payment, so all of them were dropped, one after the other.
- After 7 days, or when 500 waited. The payment history ([ADR-0016](0016-payment-history-on-the-phone.md)) keeps 1,000 payments for 90 days, so the app still showed payments that it no longer tried to send.
- When the app was stopped between saving a payment and queueing it, or when the file of the queue could not be read. The history said "waiting", and nothing was.

A payment that was given up on could be sent again by hand, one at a time. The server's own webhooks already try again after the answers in the first point ([ADR-0023](0023-server-webhooks-and-api.md)).

## Decision

1. Redirects, `404`, `405`, `410` and `425` are **tried again**, like `408`, `429` and `5xx`. Redirects are still never followed. `401` and `403` still pause. Any other `4xx` is about the payment itself and still gives up on it, so that the next one can go.
2. The queue has **the limits of the history**: 1,000 payments and 90 days.
3. When the app starts, a payment that the history says is waiting for a server, and that is not in that server's queue, is **put back**.
4. A server's screen says how many payments were not sent, and has **one button that sends them all again**, oldest first. It is never done without the user, because a server may act on an old payment as if it were new.

## Alternatives considered

- **Keep the 7 days and put payments back when the server answers again.** Two mechanisms where one longer queue is enough.
- **Pause after a redirect or `404`.** Sends nothing until someone looks at the phone. These faults are mostly fixed on the server, and then the phone should go on by itself.
- **Try again after every `4xx`.** One payment that a server can never take would hold up all others.
- **No limits.** Both files are rewritten on every change, which stays cheap only while they are small.

## Consequences

- A server that uses `404` or `410` to refuse one payment now holds up the ones behind it. It has to answer `400` or `422` for that.
- A payment can now arrive up to 90 days late. Receivers must look at its `time`, and already have to expect repeats.
- Unsent payments stay on the phone for up to 90 days instead of 7. The history already held the same data for that long.
- More than 1,000 payments during one outage still pushes out the oldest.
- Older versions of the app still drop these payments, so the server's rules in [ADR-0020](0020-server-trust-boundary.md) and the warnings about login pages and redirects stay.
- Nothing changes for computers: what waits for one is in memory only.
