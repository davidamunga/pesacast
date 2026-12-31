# ADR-0038: Record who did what in the server's own database

- **Status:** Accepted
- **Date:** 2026-12-31

## Context

The server is about to let more people in than its owner. An owner then needs to see who signed in, who made an API key, and who sent a webhook's payments to another address. The text log cannot answer this: it holds only ids, it is on the server's computer, and Docker throws old lines away.

The plan was to keep ids only. An id says nothing once a key or webhook is removed, and removals are what people look for.

## Decision

1. **One table, `activity`, written in the same transaction as the change.** If the entry cannot be saved, the change is undone. A page under Settings shows it to owners.
2. **It records** sign-ins, wrong passwords, every change that someone makes, exports of payments, and downloads of backups. An export or download that cannot be noted is refused.
3. **It keeps names as they were**: of the person, and of the number, key, webhook or business. It never holds an email, a customer, an amount, a network address, a secret, or the address of a webhook, because people put secrets in those.
4. **An entry says what is different.** A new key or webhook has what it can see, such as balances. A changed one has only what changed, and saving a form without a change makes no entry.
5. **The person comes from the session, in one place.** It travels with the request to the one writer of the database. A change without a person was made by a command on the server.
6. **Wrong passwords within an hour share one entry**, with a count and the first and last time. A try is noted even if the browser has left. An email that nobody has is noted too, without the email, in one entry a day. Otherwise the time to answer would tell which emails exist ([ADR-0021](0021-server-sign-in.md)).
7. **Nothing in PesaCast edits or deletes entries**, and they do not expire.

## Alternatives considered

- **Middleware that notes every request.** Little code, but it knows addresses and not what happened, and it can note a change that failed, or miss one that did not.
- **The text log.** Already there, but an owner cannot see it, and it must not hold names.
- **Ids only, with the names looked up.** Nothing is stored twice, but whatever was removed has no name.
- **A chain of hashes, so that editing shows.** Whoever can edit the database can also make a new chain. It helps only with a copy somewhere else.

## Consequences

- Whoever controls the server can still edit the database. The page says that entries cannot be changed *there*, and no more.
- With a full disk nobody can export or download. Signing in and saving payments fail then as well.
- A restore brings back the log of the backup, and adds an entry about itself. The later entries are in the database that was moved aside.
- A name stays in the log after its person or webhook is removed.
- A new route that changes something fails a test until it is in the log, or listed with the reason why not.
- Only owners see it. When managers exist, they need a view of their own businesses.
