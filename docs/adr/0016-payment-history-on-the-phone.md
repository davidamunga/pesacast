# ADR-0016: Keep a payment history on the phone, with the delivery result of each payment

- **Status:** Accepted
- **Date:** 2026-12-29

## Context

The phone kept the last transactions in memory only. Closing the app emptied the list, so nobody could check a payment on the phone itself. The app also could not say whether a payment had reached the desktop or the webhook, showed "disconnected" on a phone that only used a webhook, and dropped an M-PESA message it could not parse without telling anyone.

ADR-0014 keeps financial data on the phone to a minimum, so storing it needs a decision.

## Decision

The phone stores each parsed payment, and whether each destination received it, in one app-private JSON file (`files/payments.json`, `PaymentStore`).

- **Bounded:** the newest 1,000 payments, at most 90 days old.
- **Contents:** the parsed transaction (including the balance), the other person's phone number if the message had one, the time of receipt, and a delivery state per destination. Never the SMS text.
- **The phone number stays local.** It is not in `MpesaTransaction`, so the wire format and the webhook payload do not change.
- **Unreadable messages** that look like a payment are counted by arrival time only. The app sends the user to their Messages app to read them.
- **Always on:** payments are recorded even when mirroring and the webhook are both off, because the phone is useful on its own.
- **Not backed up or transferred**, as in ADR-0014. The file is not encrypted by the app; Android's file-based encryption and app sandbox protect it.
- The balance is hidden on screen until the user asks for it, because staff may use the phone.

"Sent" means that the bytes reached the desktop's connection (every BLE chunk acknowledged, or the WiFi record written) or that the webhook answered `2xx`. It does not mean that a person saw the payment.

## Alternatives considered

- **SQLite or Room:** worthwhile for larger data or real queries. For 1,000 items that are always loaded together, it adds a dependency, a code generator and migrations. `WebhookQueue` already uses a bounded JSON file.
- **Encrypt the file with a Keystore key:** protects only against someone who can already read the app's private files, and a lost key (which does happen) would erase the history. Credentials stay encrypted because they grant access; this file does not.
- **Read the SMS inbox when needed:** needs the `READ_SMS` permission that ADR-0014 removed, and gives no delivery results.
- **Keep the history on the desktop only:** does not help a shop that uses only the phone.

## Consequences

- Someone who can unlock the phone can see up to 90 days of payments. The same messages are already in its SMS inbox.
- Uninstalling the app, or clearing its storage, deletes the history. Messages received before installation are not added.
- Every change rewrites the whole file, which is fine at this size. Revisit SQLite if the limits must grow.
- The desktop queue is still in memory. A payment waiting for a desktop when the app's process ends is marked as not sent, and the user can send it again.
- A new destination needs a new `Destination` value and must report its results to `PaymentStore`.
