# ADR-0021: Sign in to the server without email

- **Status:** Accepted. The 90 days of point 4 changed by [ADR-0043](0043-owners-decide-how-long-sign-ins-last.md)
- **Date:** 2026-12-29

## Context

The server's admin shows financial data and is open to the internet. The server sends no email or SMS, so it cannot use either to prove who someone is. It runs on small computers, often behind a proxy, and the same process has to keep receiving payments while somebody guesses at passwords.

This covers the first owner, passwords and sessions. Passkeys, two-step sign-in and other people come later and get their own ADR.

## Decision

1. **Whoever controls the server controls PesaCast.** The first owner needs a link that the server prints, and `setup-link` and `reset-owner` print new ones without a password.
2. **Those links are printed to standard output, not logged.** In Docker, standard output is still kept by `docker logs`. We accept that: the link works once, ends after 24 hours, and dies when there is an owner. The code is after the `#`, so it is never in a proxy's log.
3. **Passwords have at least 12 characters** and are stored with Argon2id (64 MB, 3 passes, one core). A short list of the most obvious ones is refused. No rules about symbols or changing them.
4. **Sessions are random tokens in a cookie, kept as hashes in the database.** They end after 30 days unused or 90 days in all. A new password ends all the others. Changing the password or the email needs the current password, so that a browser left open is not enough to take an account over. The cookie works only over HTTPS and only for this exact address.
5. **Guessing is slowed, and an account is never locked.** Tries are counted for the network they come from (20, then one every 30 seconds) and for the account (10, then one a minute). A browser that signed in to that account before has its own tries, so a stranger cannot shut the owner out of it. The counts are in memory, so a restart clears them.
6. **A wrong email and a wrong password look the same**, in the answer, in the time it takes, and in how they are slowed.
7. **Passwords are checked one at a time**, with at most 20 waiting. A flood makes signing in slow or impossible for a while, but leaves memory and all but one core to the payments.
8. **Other websites are refused** with Go's `http.CrossOriginProtection`, and anything that changes data must be JSON.
9. **Only proxies we are told of may say where a visitor is.** This computer always may. If we cannot tell visitors apart, `/in/` is not limited: one stranger must not be able to hold up every phone. If we can, a network that keeps being refused at `/in/` gets `429`, which the phone treats as "keep it and try again".

## Alternatives considered

- **Lock an account after some wrong tries.** Common, and lets anyone lock the owner out.
- **Tokens that hold the session themselves (JWT).** Nothing to look up, but they cannot be ended early without looking something up.
- **Print the first password instead of a link.** People would keep it.
- **Let the first visitor become the owner.** No link to find, but a stranger may be first.
- **Trust `X-Forwarded-For` always.** Works with every proxy, and lets anyone claim a new address for every guess.

## Consequences

- The admin needs HTTPS. On `http://localhost` the cookie works in Chrome and Firefox, but not in Safari.
- A proxy on another computer, or in another container, must be named in `PESACAST_TRUSTED_PROXIES`. Without it all visitors share one count for wrong passwords. The server warns about this once.
- A strong flood from many networks can keep a new browser from signing in while it lasts. A reset link still works, since it is not slowed per account.
- `reset` signs the person in. When two-step sign-in arrives, it must ask for the code there too, or a leaked link would be enough.
