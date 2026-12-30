# ADR-0036: Read till messages, and keep the till apart from M-PESA

- **Status:** Accepted
- **Date:** 2026-12-30

## Context

Many businesses are paid on a till (Lipa na M-PESA Buy Goods). Its messages come from the same sender, `MPESA`, but in other words, and the app could not read them. On a phone with years of real M-PESA messages, more than a quarter were not read: every till payment and settlement, and also every cash withdrawal, deposit and airtime purchase, because their wording had changed.

A till can be settled to a head office. That sends two messages with the same code, time and amount: one for the money that came in as a settlement, one for the money that went on. In almost every settlement the amount was what the till held after its last payment, so it is money that customers had already paid. Money that is withdrawn from a till to one's own M-PESA also sends two messages with one code: one for the till, one for M-PESA.

## Decision

1. **Till messages are recognised by their words,** with no setting: they give a "New Account balance" or a "New Merchant Account balance", where a person's own messages give a "New M-PESA balance".
2. **Each payment says which account it is about,** in a new field `account`: `mpesa` or `till`. Without the field it is `mpesa`.
3. **Each message is an entry of its own.** Nothing is merged or matched.
4. **A payment to a till is `received`,** so that code which handles `received` works. New directions: `settlement_in`, `settlement_out`, `deposited` (cash, at an agent) and `reversed` (one's own payment came back). Money taken out of a till is `withdrawn` with `account: till`.
5. **Only `received` counts as money received.** The totals of the two accounts are shown apart and never added, because money can go from the till to M-PESA.
6. **The identity of a till entry is `<ref>@<time>@<direction>`.** For M-PESA entries the phone and the desktop keep `<ref>@<time>`, so nothing is sent twice after an update.
7. **The customer's phone number stays on the phone,** as before, also where a bank writes it into the name.
8. **Formats without a real sample are not guessed:** payments to a paybill, and a customer's payment that is reversed. They show as a message to check.

## Alternatives considered

- **A switch for till support.** One more thing to find, and the messages are clear without it.
- **One entry for both settlement messages.** Shorter, but the user wants to see every message, and a pair can arrive in either order or lose one half.
- **One total, without money from one's own till.** Closer to what customers paid, but it has to match two messages, and is wrong until both are there.
- **A new direction for till payments.** Existing webhooks and scripts would miss them.

## Consequences

- Webhooks get till payments as soon as the phone is updated. They can be limited to one account.
- An older server adds till payments to its one total, and an older desktop app shows the new directions by their raw names and may drop one of two entries with the same code. Update the server first.
- Money that someone takes from their till to their own M-PESA counts in the M-PESA total. The server's pages say so next to the two totals.
- Till messages do not name the till. Several tills on one phone look like one.
