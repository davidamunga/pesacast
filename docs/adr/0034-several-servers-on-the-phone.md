# ADR-0034: Send payments from the phone to several servers

- **Status:** Accepted
- **Date:** 2026-12-30

## Context

[ADR-0017](0017-destinations-and-setup-screens.md) gave the phone two destinations: "Your computer" and "Your server". There is room for one server. A shop that wants its payments in a till system and in a PesaCast server has to send them to the server first and on from there with a webhook. Then the till gets nothing while that server is down, and a till that is only a second address needs a PesaCast server at all.

What the phone does for a server is already right for each of several: test before it is switched on, a queue on disk, retries, and a pause when the token is refused ([ADR-0013](0013-phone-webhook-delivery.md)).

## Decision

1. "Your server" becomes a list of up to **5 servers**. Each has its own name, address, token, signing secret and switch, its own test, and its own queue and sender. A server that is slow, down or refusing never delays another one.
2. The name is optional and is only shown in the app. Without one, the app shows the host name of the address.
3. The server that is there before the update **keeps its files and its id** (`Server`, the word that the payment history already uses). Nothing is converted, so nothing can be lost by the update. Later servers get a random id, which is never used again, so the history of a removed server is not taken for that of a new one.
4. Removing a server deletes its address, credentials and queue, and nothing of the others. What waited for it is marked as not sent.
5. The same address can be added twice only with different tokens. One PesaCast server gives each number its own token, so that is a real case; the same address and token would only send everything twice.
6. Settings sent from a computer ([ADR-0015](0015-setup-checklist-and-provisioning.md)) change the server that has the same address, or else **add** one. Before, they replaced the only server. The screen on which the user confirms says which of the two happens, and that the other servers go on getting payments.
7. A new server gets the payments that arrive after it was added. Older ones are not sent to it.

What is sent does not change: every server gets the same request that the only one got.

## Alternatives considered

- **Only the PesaCast server passes payments on.** Works today and needs no code on the phone, but one server has to be up for the other to get anything, and an owner who has only a till system has to run a server too.
- **One queue, with a list of servers for each payment.** Keeps one file, but one sender would then wait for the slowest server, or need the bookkeeping that separate queues give for free.
- **A new store for all servers, with the old one moved into it.** Tidier files. A mistake while moving would lose the token and the payments that wait, on a phone that nobody watches.
- **No limit.** Each server costs a connection for each payment and holds up to 500 payments. Five is more than the shops we know of need, and is easy to raise.
- **Let each server choose what it gets** (only money that came in, no balances). Useful for a till, and what a PesaCast server's webhooks do. It needs its own switches and changes what is sent, so it is left for its own decision.

## Consequences

- Payments with names and balances can now go to more places. Each is still added by the user, tested first, and shown with its own switch.
- All servers of a phone see the same `device_id`, so two of them could tell that they serve the same phone.
- The status on Payments covers all servers. It reports the worst one, and opens that one.
- Someone who used `setup-phone.sh` to move a phone to a new address now has to remove the old server on the phone.
- Going back to an older version of the app keeps the first server working; the others are not seen by it.
