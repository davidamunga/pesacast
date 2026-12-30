# ADR-0033: Let the server ask GitHub for a newer version

- **Status:** Accepted
- **Date:** 2026-12-30

## Context

The server holds money data and is open to the internet, so security fixes have to reach it. Until now it never said that a newer version exists, and never contacted anyone by itself.

## Decision

1. **The server asks GitHub for our releases every 6 hours,** and an hour after a failure. **Settings** shows what it found, and has a button to look now.
2. **It is on by default,** and an owner can turn it off in **Settings**.
3. **It only tells.** It downloads and installs nothing.
4. **The request is the same for everyone.** It does not say which version or server asks. GitHub sees the IP address.

## Alternatives considered

- **Ask pesacast.com.** We could count servers, but owners would send us their IP address, and we promise not to count anything.
- **Off by default.** The people who most need to hear about a fix would not know that they can turn it on.
- **Update by itself.** The container would need control over Docker, which is control over the whole computer.
- **Leave it to tools like Watchtower.** People can use them, but most would not.

## Consequences

- GitHub allows 60 requests an hour for each address without an account, which this stays far below.
- If the repository moves or releases get other names, servers stop hearing about new versions.
- A server without a way to the internet shows that GitHub did not answer. Nothing else changes.
