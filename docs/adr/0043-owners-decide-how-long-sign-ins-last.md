# ADR-0043: Let owners decide how long sign-ins last

- **Status:** Accepted
- **Date:** 2026-12-31

## Context

A sign-in lasted 90 days ([ADR-0021](0021-server-sign-in.md)), or 12 hours on a shared device ([ADR-0041](0041-server-shared-devices.md)). Those fit many businesses, but a shop with 8-hour shifts wants the shared one to be shorter, and an office may want everyone to sign in each week.

## Decision

1. **An owner chooses both times**, for the whole server: 1 to 90 days, and 1 to 24 hours on a shared device. Without a choice they are 90 days and 12 hours, as before.
2. **It counts at once,** also for people who are signed in. It is counted from when they signed in.
3. **A longer time does not bring back a sign-in that ended.**
4. **The rest stays.** A sign-in still ends after 30 days unused, and whoever signs in says whether the device is shared.
5. **Changing it needs the owner's proof again,** because a longer time makes a stolen device more useful. It is in the activity log.

## Alternatives considered

- **A time for each role or person.** More to understand, and the shared device already covers the common case.
- **No upper limit.** A forgotten browser would show payments for good.
- **Only for new sign-ins.** An owner who shortens it after losing a device expects it to work now.

## Consequences

- An owner who chooses a time shorter than their own sign-in has lasted is signed out too. The page says so.
- The cookie stays in the browser for the longest time that can be chosen. The server decides whether it still works, as it did before.
