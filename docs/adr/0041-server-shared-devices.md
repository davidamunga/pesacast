# ADR-0041: End sign-ins on shared devices, and remind owners about phones

- **Status:** Accepted. The 12 hours of point 1 changed by [ADR-0043](0043-owners-decide-how-long-sign-ins-last.md)
- **Date:** 2026-12-31

## Context

Staff often share one computer or phone. A sign-in lasts up to 90 days ([ADR-0021](0021-server-sign-in.md)), so the next person would see payments under someone else's name, and the activity log would name the wrong person.

Someone who connected a phone saw its token and secret. The server remembers who did ([ADR-0040](0040-server-invites.md)), but an owner who is told only once, when they remove that person, can forget it.

## Decision

1. **Whoever signs in can say that the device is shared.** That sign-in then ends 12 hours later, however much it is used. It is off unless they tick it.
2. **The server ends it, not only the browser.** The end is stored with the session, so a cookie that was copied stops working too.
3. **The Staff page lists each phone that was connected by someone who was removed since.** A number leaves the list when a phone is connected to it again, or when it is removed. Nobody can dismiss it.
4. **The list is worked out, not stored.** It is every phone that still sends and whose `added_by` is nobody's any more.
5. **Pages do not offer what a role cannot do.** The server decides, as before. `GET /api/businesses` says in `manage` whether someone can change a business, so that the pages do not have to repeat that rule.

## Alternatives considered

- **A shorter sign-in for every viewer.** Many viewers have a phone of their own, and would have to sign in every day.
- **End it after some minutes unused.** A page of payments that stays open on a counter is in use, but nobody touches it.
- **End it when the browser closes.** Browsers that open their last tabs again keep such cookies.
- **Let an owner dismiss a phone from the list.** The secret would still be known, and nothing would say so any more.

## Consequences

- Someone who does not tick it stays signed in. An owner can sign them out on the Staff page.
- A link for a new password, or an invite, signs in for the usual time. Whoever opens one on a shared device should sign out.
- Phones connected before 0.5 have no name beside them, so they are never on the list.
- `sessions` gets a column, so the server makes a backup before this update.
