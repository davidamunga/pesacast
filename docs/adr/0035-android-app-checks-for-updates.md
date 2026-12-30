# ADR-0035: Let the Android app ask GitHub for a newer version

- **Status:** Accepted
- **Date:** 2026-12-30

## Context

The Android app is not in a store, so nothing tells its users that a newer version exists. The desktop app updates itself, and the server says when it is old ([ADR-0033](0033-server-checks-for-updates.md)). A phone stays on the version that it was set up with, also when that version loses payments.

## Decision

1. **The app asks GitHub for our releases when it is opened,** at most once a day, and an hour after a failure. It does not ask in the background.
2. **If a newer version has an Android file, the app offers it.** **Download** opens the file's address in the browser, which downloads it. **Not now** keeps quiet about that version for a week. **This phone** always shows what was found, and has a button to look now.
3. **The app itself downloads and installs nothing.** Android installs the file only if it is signed with the same key as the app that is there.
4. **Only a file in our own releases is offered.** An answer that points anywhere else is ignored.
5. **It is on by default** and can be turned off under **This phone**.
6. **The request is the same for everyone.** It does not say which version or phone asks. GitHub sees the IP address.

## Alternatives considered

- **Download and install from inside the app.** Fewer taps, but it needs the permission to install apps, which makes an app that reads SMS look like malware, to Play Protect and to people.
- **Look in the background and show a notification.** It would reach phones that nobody opens. It also wakes the phone and adds a second notification. The lasting notification could say it later.
- **Ask for `latest.json`, like the desktop app.** Smaller, but it says nothing about whether the Android file is there.
- **A store.** Google Play restricts SMS access to a few kinds of apps, and F-Droid would sign the app with another key. Neither rules this out later.

## Consequences

- A phone that nobody opens is not told.
- An app that somebody built themself is signed with another key, so Android refuses the download until that app is removed.
- If the repository moves, or releases or files get other names, phones stop hearing about new versions.
