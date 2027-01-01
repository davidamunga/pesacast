# ADR-0048: Let owners connect their own email and SMS provider, and email invites

- **Status:** Accepted. Point 7 was replaced by [ADR-0050](0050-payment-alerts.md)
- **Date:** 2026-12-31

## Context

The server has adapters for email and SMS ([ADR-0047](0047-email-and-sms-adapters.md)), but nowhere to enter a provider. Owners also pass on every invite by hand ([ADR-0040](0040-server-invites.md)). Later, owners will make rules that tell people about payments, which need the same settings.

A provider's password or key can send messages in the name of the business and spend its money. A wrong setting shows only when a message is needed.

## Decision

1. **There is one email provider and one SMS provider for the whole server.** Each is set up apart, by owners only. A business can have its own sender name for SMS.
2. **Settings are saved only after a test message was accepted.** Until then, the old ones stay in use. Saving needs the owner's proof again.
3. **Passwords and keys are sealed with the server's key and never shown again.** A saved one is used only for the address that it was entered for. For another mail server or website it has to be entered again, so that nobody can have it sent to an address of their own.
4. **SMS has a daily limit,** 50 unless the owner chooses another. Tests count too. A message is counted before it goes out, and taken off only if it surely did not. The day is the one in Kenya. The app warns when the limit is near.
5. **After a restore, both are paused until a test works,** so that a copy beside the real server sends nothing. With a new key they are deleted, because nobody can read them.
6. **An invite can be emailed.** The owner always gets the link too, because an email can get lost or fail. It needs the server's own address, which goes into the link.
7. **Nothing else sends.** Email is used for invites that an owner makes, and SMS for tests. Neither happens by itself.

The activity log says that settings changed, never which provider, address or number. The server's logs say nothing about who a message was for.

## Alternatives considered

- **Settings in `.env`.** An owner would need the command line, and could not test them there.
- **Save first, test later.** The mistake would show when an invite or a payment message does not arrive.
- **A provider for each business.** More to set up, and most owners have one account. The sender name is what customers see.
- **No limit, or a limit in money.** A mistake could use up all the credit, and we do not know what a message costs.
- **Send the invite and hide the link.** Safer if the owner's screen is seen, but then a lost email means a new invite.

## Consequences

- The email provider, and whoever reads that inbox, sees the link of an invite. It works once and ends after 24 hours, as before.
- An SMS test costs the owner money, and the form says so.
- An accepted test does not prove that the message arrived. The pages ask the owner to check.
- Email has no limit of ours, because only an owner's own press sends one. Rules that send by themselves need a queue of their own, so that they never delay payments, and a decision about limits for email.
