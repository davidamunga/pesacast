# ADR-0050: Let owners make alerts that send an email or SMS about a payment

- **Status:** Accepted. Replaces point 7 of [ADR-0048](0048-server-email-and-sms-settings.md)
- **Date:** 2027-01-01

## Context

Owners want to hear about some payments without opening PesaCast: a large one, one after closing time, or money that goes out. The server can already send email and SMS through the owner's own provider, but only when an owner presses a button ([ADR-0048](0048-server-email-and-sms-settings.md)).

Something that sends by itself is different. It can cost money all night, tell a stranger about every payment, or hold up the payments themselves. An SMS that comes hours late can make a shop hand over goods twice.

## Decision

1. **An alert belongs to one business: when, only if, then.** *When* is money that comes in, or money that goes out. *Only if* is any of: one number or account, a lowest and highest amount, a part of the other person's name, and hours of the day. All have to fit. *Then* is one to five recipients, each with a text of their own. An alert for both directions is two alerts, because one text does not fit both. Money that only moves, like a deposit, a settlement or a reversal, fits no alert.
2. **Only owners see and change alerts,** as with webhooks.
3. **A new recipient needs the owner's proof.** Recipients are kept for each business, and an alert can only choose from them. So a browser that was left open can change an alert, but not send payments to somebody new. Everyone new in an alert is added with one proof, because a code from an app works only once.
4. **Storing a payment only leaves a note.** A worker of its own reads the notes, decides which alerts fit, and sends. Payments and webhooks never wait for an alert or a provider.
5. **Each recipient gets at most one message for a payment from an alert.** It is marked before it goes out. One that may have been sent is never sent again, also after a crash. One that surely was not is tried again, for up to an hour.
6. **Nothing is sent more than an hour after the payment.** A phone that was offline delivers late, and old news looks like new money. The history says that nothing was sent, and why.
7. **Three limits for each day in Kenya:** the owner's limit of SMS for the whole server, a limit of SMS for each alert, and 200 emails for the whole server. What is over a limit is not sent later. An SMS is now counted in parts, as providers charge: 160 plain characters, or 70 with an emoji or unusual letter. Curly quotes become straight ones, which cost nothing extra.
8. **Texts are filled in once.** `[amount]`, `[name]`, `[code]`, `[time]`, `[your number]` and `[business]` are replaced, and anything else in brackets is refused when the alert is saved. A name with brackets in it stays as it is.
9. **Everything that was or was not sent is kept for 30 days,** with the reason but without the text.
10. **After a restore every alert is off** until an owner turns it on, and what waited is dropped, so that a copy beside the real server sends nothing.

A test begins with the word TEST and uses a made-up payment. It goes only to a recipient that is already there.

The activity log says that an alert or recipient was added, changed or removed, with the name of the alert but never of a recipient. The server's logs hold only ids.

## Alternatives considered

- **Match and send while storing the payment.** Less code, but a slow provider would make phones wait and send again.
- **Use the webhooks' queue.** That one promises every payment, in order, for a day. Messages promise the opposite: late ones are dropped, and doubles are worse than gaps.
- **Any email or number, typed in the alert.** One step less. But changing an alert would need the password every time, or a stranger could be added without it.
- **"Any of these" conditions, and groups of them.** Two alerts do the same, and can be read by anyone.
- **Word that nothing came in, and daily summaries.** They are about time and not about a payment, and need a different worker. They can come later.
- **Calling a webhook from an alert.** Webhooks exist, and people's systems can filter for themselves.

## Consequences

- The email and SMS providers see names and amounts of payments. The page that adds a recipient has to say so.
- Customers cannot be messaged: the phone never sends us their number ([ADR-0036](0036-till-messages.md)). Receipts for customers need a decision of their own.
- A crash at the wrong moment means a message is missing, and the history says that it may have been sent.
- "Sent" means that the provider took it. A message is no proof of payment, and the pages have to say that too.
- An SMS limit of 50 is now 50 parts, so long tests and messages use it up sooner.
- Removing a recipient takes them out of every alert. An alert without any is turned off.
