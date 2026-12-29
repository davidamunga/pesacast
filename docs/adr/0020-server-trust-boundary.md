# ADR-0020: Decide what the server trusts, and answer so that no payment is lost

- **Status:** Accepted
- **Date:** 2026-12-29

## Context

`POST /in/{number}` is open to the internet and takes financial data. The senders are the phone and desktop apps as already released, which cannot be changed for this:

- The phone sends a token, a signature, or both. It keeps a payment and tries again after `408`, `429` or `5xx`, keeps it and stops after `401` or `403`, and **deletes it** after any other `4xx` or a redirect.
- The desktop sends only a token. It does not sign, and does not try again.

## Decision

1. **Each phone or desktop has its own token and signing secret**, tied to one number. Removing one does not affect the others.
2. **A valid signature is enough. A token is enough only for a sender that has never signed.** After its first signature, a sender must always sign, so a leaked phone token is useless. A signature that is present but wrong is always refused.
3. **A signature is good for 5 minutes** either side of our clock. Within that time a repeat changes nothing, because a payment is stored once.
4. **The answer is chosen for what the phone does with it.** `400` and `413` are only for what can never be stored. Anything wrong with who is asking, or the address, is `401`. Anything wrong with us is `503`. Nothing under `/in` is ever a redirect or `404`, so it is handled before Go's router.
5. **What we cannot read in full is kept, not refused.** The message is stored as it came with a note of the problem, and the readable payments in it are stored as usual. Messages are deleted after 30 days.
6. **The test button writes to the database**, so a test that passes means that payments can be saved.
7. **Whoever can run commands on the server controls it.** `number add` needs no password. It works beside a running server, where it may add rows but may not store payments or change tables.
8. **HTTPS is the proxy's job.** The server listens only on its own computer unless told otherwise.

## Alternatives considered

- **Always demand a signature.** Safest, but the desktop app cannot sign.
- **Accept a token at any time.** A token is sent with every request, so it is the likelier of the two to leak.
- **Refuse messages with a missing or odd field.** Tidier, but the phone would delete the payment.
- **Say whether the number or the token is wrong.** Helps an owner a little and a stranger as much. Both get the same answer. The one exception is a right token with a wrong secret, since the token already proves who is asking.
- **`number add` through the running server.** Needs a private channel between the two, for something that both databases already do safely.

## Consequences

- **An SMS can be spoofed, and so can what a phone reports.** The server knows which phone sent a payment, not that the payment is real.
- A phone whose signing secret is removed by hand stops until it is added again. The answer says so, on the phone.
- A phone whose clock is wrong stops too, and says why.
- Before its first signature, a phone's token alone is enough. The app's test normally signs, so that window ends at setup.
- There is no limit on wrong tries yet. Tokens are too long to guess, but the number of requests is not limited either. That comes with sign-in, which needs it more.
