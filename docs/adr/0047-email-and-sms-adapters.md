# ADR-0047: Send email and SMS through adapters, with generic ones first

- **Status:** Accepted
- **Date:** 2026-12-31

## Context

The server sends no email or SMS ([ADR-0021](0021-server-sign-in.md)), so an owner passes on an invite by hand ([ADR-0040](0040-server-invites.md)). Which provider is good and cheap depends on the country, and shops already have their own. We cannot write and look after code for each one.

This is about how a message leaves the server. Where an owner enters the settings, and what is sent, is in [ADR-0048](0048-server-email-and-sms-settings.md).

## Decision

1. **`internal/message` has one small interface for email and one for SMS.** Each kind of provider is an adapter behind it. An adapter checks its settings and tries once. The caller decides what is sent, and when to try again.
2. **Email goes over SMTP,** which nearly every provider and hosting company offers. It must be encrypted, from the start or with STARTTLS. If the server stops offering STARTTLS, nothing is sent. Only an email server on a private address may do without, and then never with a password.
3. **SMS goes out as one POST request that the settings describe:** address, headers, and a JSON or form body with `{to}` and `{text}` in it. The message is put in after the JSON is read, so it cannot change the request.
4. **The settings can say which part of the answer means yes,** because many SMS providers answer 200 when they refuse.
5. **A message that may have been sent is not sent again.** An SMS costs money. The result says "try again" only if it surely did not go out.
6. **Both connect through `internal/deliver`,** with its rules for addresses that someone typed ([ADR-0023](0023-server-webhooks-and-api.md)). A result has a code and one of our own words, never what the provider wrote, which can repeat the message, the number or the key.

A provider gets an adapter of its own only if the generic ones cannot reach it. For the others, a form with the address and body filled in is enough.

## Alternatives considered

- **One adapter for each provider, starting with those in Kenya.** Easier for their customers, and nothing for everyone else.
- **Send through a service of ours.** No settings for the owner, but names and numbers of a self-hosted server would go through us, and we would pay.
- **A library or program that knows many providers.** Much more code to trust with keys, and few of them know the providers here.
- **SMS providers that take a GET request.** The number, the message and often the key would be in the address, where logs keep them.
- **SMPP, the protocol of the phone networks.** Shops do not get access to it.

## Consequences

- An owner needs an account with a provider, and for SMS has to copy a request from its guide. Ready-made forms can come later.
- Email providers that take only OAuth do not work. An app password or a sending service does.
- We learn that a provider took a message, not that it arrived.
- Passwords and keys have to be kept like the secrets of webhooks.
