# ADR-0023: Give other software payments by signed webhook and by a read-only API

- **Status:** Accepted
- **Date:** 2026-12-29

## Context

The server stores payments and shows them to an owner. Shops also want them in their website, till system or accounts. The phone can already call one address by itself ([ADR-0013](0013-phone-webhook-delivery.md)), and receivers exist that understand that request. Payments hold customers' names, and a balance shows how much money a business has. An owner types the address that a webhook goes to, and the server may stand in a shop or in a cloud network, next to things that must not be reachable from outside.

## Decision

1. **Both ways, on the same payments.** A webhook tells quickly, and `/v1` lets a system look something up and fetch what it missed. Both write a payment in the same way.
2. **The webhook is the phone's request**, with the same envelope, headers and signature, so today's receivers work. It adds optional fields: `business`, and for each payment `id`, `seq` and `number`. `source` and `device_id` stay those of the app, because strict receivers accept only the values they know. **`balance` becomes optional** in the schema. The phone and desktop still always send it.
3. **Its idempotency key is `<ref>@<time>@<direction>`.** A payment between two of a business's own numbers has the same code and time on both sides, and a key without the direction would lose one of them.
4. **Least by default.** A webhook or key gets money coming in, without balances. The owner chooses numbers, money going out and balances. Creating or changing one asks for the owner's password, because it sends data away.
5. **Queued in the transaction that stores the payment**, so a payment is never stored without being queued. Sent in order, each webhook by itself: a slow system delays nobody else.
6. **Answers.** `401` and `403` pause the webhook and keep its queue. A `4xx` about the payment marks it as failed, and it can be sent again. Everything that may pass is tried again: 5 seconds, doubling to 15 minutes, until 24 hours **and** 20 tries have gone by, so that a server that was itself off for a day does not give up at once.
7. **A new address starts paused**, and starts after a test request succeeds.
8. **Addresses are checked when connecting**, not only when saved. The server's own network and other private or special ranges are refused, so a name that later points inside does not work. No redirects and no proxy are used. `PESACAST_ALLOW_PRIVATE_WEBHOOKS` allows private addresses, for a till system on the same network.
9. **The signing secret is encrypted** with the server's key, and shown once. API keys are stored as a hash.
10. **`/v1` is a promise.** Things are added to it, never renamed, removed or given another meaning. It can only read. It refuses parameters that it does not know, because a filter that is skipped could make a script take one payment for another. It sends no CORS headers, so a web page cannot use a key that every visitor could then read.
11. **Catching up is by `seq`**, a number that grows as payments are stored, not by time: a phone that was off delivers old payments late.
12. **A restored server pauses every webhook.** Its queue is from the past, and would send payments again that the receiver has long had. It also removes every API key, because one that was removed since the backup, perhaps after a leak, would work again. And `seq` goes on from the time of the restore in seconds, above every number used before: a script that had read further than the backup would otherwise miss new payments without a word. Where that cannot be done, as with a Postgres restore, asking for more than the highest `seq` is refused with `after_too_high`.
13. **An edit drops only what the owner took away.** Payments of a number that was removed from the business stay in the queue, because nobody can choose that number any more. Nothing is sent again that the webhook may no longer get.

## Alternatives considered

- **Webhooks only.** A receiver that lost its data could not get it back.
- **API only.** Systems would ask every few seconds, and a developer who already receives from a phone would start over.
- **A new, tidier webhook format.** Two formats to document, test and support for ever.
- **Trying again for every answer that is not `2xx`.** One payment that a receiver cannot read would hold up all that follow.
- **OAuth, or keys that can write.** Nothing needs to write, and one owner gives access to their own scripts.
- **A ready-made queue or sender**, like Redis or Svix. Another program to run for a shop with some hundred payments a day.

## Consequences

- Delivery is at least once. Receivers must refuse repeats, and the guide says on which fields.
- A pause is only seen by someone who opens PesaCast. The server cannot send email.
- Customers' names leave the server, by the owner's choice, and it cannot say what happens to them after that.
- A till system on the shop's network needs a setting on the server first.
- The phone's key still has no direction. A receiver that gets payments from phones and from a server must compare the three fields and not the key.
- The desktop's database still keeps one side of a payment between own numbers. That changes when it connects to the server.
- An older version of the server can open a newer database, but does not queue webhooks. Payments that arrive while it runs are not sent later; the API has them.
