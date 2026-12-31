# ADR-0042: Ask for more than a password: codes from an app, and passkeys

- **Status:** Accepted
- **Date:** 2026-12-31

## Context

An owner's password opens every payment, and the forms that make API keys, change the address and invite people ([ADR-0021](0021-server-sign-in.md), [ADR-0040](0040-server-invites.md)). A password can be guessed, reused or typed at a copy of the page. The server sends no email or SMS, so it cannot send a code or a warning.

## Decision

1. **Two-step sign-in uses codes from an authenticator app** (RFC 6238: 6 digits, 30 seconds). Turning it on needs a first code, and gives 10 recovery codes that work once each. A code from the app also works only once.
2. **A passkey signs in by itself**, without a password or a code. It is accepted only after a fingerprint, a face or a screen lock, so it proves both the device and the person. A copy of the page at another address gets nothing.
3. **The password stays.** It is the way back for someone who lost a passkey, and it is what works at an address where passkeys do not.
4. **Passkeys belong to the domain of the server's public address.** Browsers require that, and do not allow a bare IP address. Changing the domain ends them, and the page says how many people that affects.
5. **The forms that ask for your password again also ask for the code.** A passkey can take the place of both, and then counts for 10 minutes in that sign-in.
6. **An owner can require one of the two from owners and managers.** Whoever turns that on must have one. Someone who has neither can still sign in with a password, but then sees only the pages that set one up, and the server refuses everything else. Finance and viewers can choose.
7. **An owner can reset how someone signs in.** It removes their app, recovery codes and passkeys and signs them out everywhere, and needs the owner's own proof. Nobody can do it for themselves.
8. **A link for a new password that an owner made does not get around the second step.** It asks for the code, or sends the person to sign in with their passkey if the rule asks for one. A link from `reset-owner` on the server does remove the second step, because whoever controls the server controls PesaCast.
9. **Codes are tried at most 10 times, then once every 5 minutes,** for each person. A browser that they signed in with before has its own tries, so a stranger who knows the password cannot use up theirs.
10. **The app's secret and the recovery codes are sealed with the key file.** The secret must be readable to check a code. Recovery codes are short, so a hash of one could be guessed from a stolen backup.
11. **What a sign-in needs between two requests goes to the browser, sealed.** The server keeps nothing for someone who only begins, so strangers cannot fill its memory. The answer of a passkey is accepted once.

12. **A sign-in remembers whether it used a second step.** When someone adds one, their sign-ins that used only the password end, except the one that added it. When the rule is on, such a sign-in ends too if the person has a second step. Otherwise someone with a stolen password who signed in first would stay.

We use `go-webauthn/webauthn` for passkeys, because their format is too large to write ourselves. The codes are a few lines of the standard library, tested with the examples of the RFC. `uqr` draws the picture to scan in the browser, so the secret goes to no other website.

## Alternatives considered

- **Codes by SMS or email.** Needs a provider and costs money for each sign-in, and a SIM can be taken over.
- **Only passkeys.** Safer, but they do not work on an IP address, or before the server knows its domain.
- **Require it from everyone.** Viewers often share a device, and see the least.
- **Lock out people who have neither when the rule starts.** Safer for a password that was already stolen, but an owner would then have to help each of them.
- **Ask for a code after a passkey too.** It adds a step, and nothing that the passkey did not prove.
- **Remember a browser, and ask for no code there.** Fewer codes, but a copied cookie would be enough. A passkey gives the same comfort.

## Consequences

- When the rule is turned on, someone who already has the password of a person without a second step can set one up in their place. The Staff page names who has not done it yet, the activity log shows it when it happens, and an owner can reset it.
- Without the key file, two-step sign-in cannot work. Restoring with `--new-key` therefore turns it off for everyone. Passkeys hold no secret, and stay.
- Putting a backup back also puts back the ways to sign in from that time. Someone who moved to another phone since then needs a recovery code from before, or a reset.
- The only owner who loses everything needs `reset-owner` on the server. The page for people who cannot sign in says so.
- A passkey can be shared with a family or team by the app that keeps it. The server cannot tell.
- An owner who has a passkey, but signed in and confirmed with a password, is signed out when they turn the rule on, and signs in with the passkey.
- Three tables and a column are added, so the server makes a backup before this update.
