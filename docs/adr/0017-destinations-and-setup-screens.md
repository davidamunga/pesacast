# ADR-0017: Treat the desktop and the server as destinations, and open setup one step at a time

- **Status:** Accepted. Point 1 (one server) changed by [ADR-0034](0034-several-servers-on-the-phone.md)
- **Date:** 2026-12-29

## Context

The Connect tab showed transports (Bluetooth, WiFi, webhook) with their own words and switches. People think in terms of where a payment goes. Three facts limit what a friendlier screen can promise:

- The phone cannot tell computers apart. All WiFi computers share one pairing token and Bluetooth has no identity at all, so there is no name, date added or separate removal to show.
- The computer finds the phone, not the other way round. A QR code would have to be shown by the phone and scanned by a computer, or the desktop would need a new pairing flow.
- The setup checklist ([ADR-0015](0015-setup-checklist-and-provisioning.md)) listed every item at once with four kinds of status, and required a destination, although the phone now keeps its own history ([ADR-0016](0016-payment-history-on-the-phone.md)).

## Decision

1. The app shows two **destinations**: "Your computer", which covers every connected desktop over any link, and "Your server", the phone webhook. Each has one switch, one state, a test and a way to remove it.
2. Switching computers off stops the Bluetooth and WiFi links, instead of leaving them open and sending nothing. Removing computers also replaces the pairing token. Payments still waiting when computers are switched off, or when either destination is removed, are marked as not sent; a server that is only switched off keeps its queue.
3. Server settings are tested **before** they are saved, and a successful test switches the server on. This keeps the test-before-enable rule of [ADR-0013](0013-phone-webhook-delivery.md) and means a typing mistake cannot stop a server that works.
4. Setup keeps the steps and rules of ADR-0015 but opens one step at a time. Steps that only affect reliability can be put off; SMS access and choosing where payments go cannot. "Only on this phone" is a valid choice. Whether the service runs is shown on the "This phone" screen instead of as a step, because allowing SMS starts it.
5. Permissions are asked for where they are needed: SMS and notifications in setup, Bluetooth when a computer is added over Bluetooth.

## Alternatives considered

- **Scan a QR code to pair, and list each computer.** The design we want, but it needs a pairing flow and an identity for each computer on the desktop side, and the camera permission if the phone scans. Left for its own decision.
- **Show the WiFi network's name.** Helpful for "same WiFi", but Android requires the location permission to read it.
- **A sound for each payment, on by default.** The Messages app usually makes one already, so it is an option that starts off.

## Consequences

- Turning one computer off or removing it affects all of them. The screens say so.
- A computer that used Bluetooth can reconnect by itself if computers are switched on again after being removed. The removal dialog says so. A Bluetooth identity would fix it.
- A desktop that relied on a link staying open while mirroring was off now sees the phone as disconnected, which is what is true.
