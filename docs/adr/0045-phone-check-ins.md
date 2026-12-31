# ADR-0045: Let the phone tell a server that it still works, every 15 minutes

- **Status:** Accepted
- **Date:** 2026-12-31

## Context

A phone contacted its servers only when a payment arrived. So a quiet afternoon and a phone with an empty battery looked the same: no payments. People found out hours later, from a customer.

The [plan](../plans/server-build.md) was a connection that stays open. It costs battery all day, needs work in every proxy in front of a server, and still ends when Android puts the phone to sleep.

The phone's servers can also be other people's software ([ADR-0013](0013-phone-webhook-delivery.md)), which never asked to be called every 15 minutes.

## Decision

1. **A check-in is a test request with `phone` in it:** battery, charging, whether PesaCast may read messages, how many payments wait for that server, and the app's version. It goes to the same address with the same token and signature. A receiver that does not know check-ins already ignores tests, so nothing is recorded as a payment.
2. **Only a server that asks gets them.** It answers with the header `X-PesaCast-Check-In: yes` when it accepts something. The phone remembers it for that server, and stops when an accepted request comes back without it. An answer that refuses or fails changes nothing.
3. **An alarm wakes the phone** (`setAndAllowWhileIdle`), because timers do not run while it sleeps. It needs no permission. The phone also checks in when the network comes back, when the service starts, and when a server first asks. The last check-in is not kept or tried again: the next one says more.
4. **The server calls a phone offline after 45 minutes without any contact.** A payment is contact too. Android can put an alarm off, so one late check-in must not be an alert that people learn to ignore.
5. **Only a phone that has checked in can be offline.** For an older app the pages say when it last made contact, and ask to update it.
6. **The server keeps only the last check-in of each phone,** and logs nothing about it. Everyone who sees a number sees how its phone is.
7. **The phone shows what it tells,** on the screen of each server that asked.

Nobody is sent a message about it yet. That needs decisions of its own: who gets it, when, and through whom.

## Alternatives considered

- **A connection that stays open.** It would show a dead phone within a minute or two, at the cost above. Staff phones that need payments at once may still get one.
- **Check in with every server.** Simpler, but other people's software would get about 100 requests a day from each phone that it never asked for.
- **A new address on the server for it.** The phone knows only the address it was given, and it would need new settings.
- **Exact alarms.** Android asks the person for another permission, to be right to the minute about something that has 45 minutes.
- **WorkManager.** It waits for Android's maintenance windows, which can be hours apart on a phone that lies still.

## Consequences

- A phone that is off shows within an hour. The pages say that payments may be missing, and since when.
- A phone maker that stops apps in the background also stops check-ins. The phone then shows as offline although a message may still wake the app. That is worth knowing too.
- Someone who presses **Stop** in the phone's notification stops check-ins as well, so the phone shows as offline until PesaCast is opened again.
- A phone learns that a server wants check-ins from an accepted payment or test. After an update of the server, one that hears nothing stays without a state until then.
- Whoever runs a server sees the phone's battery level about every 15 minutes. It says nothing about where the phone is.
- The header and the fields in `phone` are a promise to other people's software: add to them, and never change a meaning.
- The 15 and 45 minutes are a choice, not yet measured on phones that lie still for hours. If phones in use show as offline while they work, change the server's limit first.
