# ADR-0040: Let owners invite people with a link they pass on themselves

- **Status:** Accepted
- **Date:** 2026-12-31

## Context

[ADR-0039](0039-server-roles.md) says what each role sees. This is about how someone gets a role, and how they lose it. The server sends no email or SMS ([ADR-0021](0021-server-sign-in.md)), so it cannot reach the person who is invited.

## Decision

1. **An owner makes a link and passes it on.** It works once and ends after 24 hours. The role, businesses and numbers are fixed when it is made. The new person chooses their own name, email and password.
2. **Only owners invite, change or remove people, or make reset links.** Someone else who could make a reset link could take over an owner's account.
3. **Inviting someone, changing what they can do and making a reset link need the owner's password again.** Removing someone and signing them out do not, because they only take access away.
4. **There is always an owner.** The last one cannot be removed or given another role. This, and that whoever asks is still an owner, is checked in the same transaction as the change.
5. **When someone stops being an owner, the invites and reset links they made end.** Otherwise they could come back with one that they kept.
6. **A change counts at once.** Every request looks up the role again, and open pages are told, so they close or load again without waiting.
7. **The server remembers who connected each phone.** They saw its token and secret, and an owner has to know which phones to connect again after removing them. The server does not disconnect those phones itself, because that would stop payments.

## Alternatives considered

- **An owner makes the account and its password.** The owner would then know it, and people keep a first password.
- **Send the link by email or SMS.** Needs a provider. It can be added later, for the same links.
- **Let managers invite people to their own businesses.** Useful in a large organisation, but a manager could then give out more than they were given. It needs rules of its own.
- **Disable an account instead of removing it.** The activity log keeps the name, so nothing is lost by removing it.
- **Disconnect the phones of someone who is removed.** Safer, but payments would stop without a word.

## Consequences

- Whoever gets the link first can use it. The activity log shows who joined and when, and an owner can end a link that was not used yet.
- Someone with a link learns whether an email they try has an account. They were invited, so we accept that.
- API keys and webhooks that an owner made go on after they are removed. Other systems use them, so replacing them is up to the owners who stay.
- Phones connected before this version have no name beside them. Only owners could connect them.
- Putting a backup back ends every invite, as it does every session, but brings back people who were removed after it was made.
- The pages come next. Until then this can be used only through the private API.
