# ADR-0044: Connect a phone to a server with a link that holds a one-time code

- **Status:** Accepted
- **Date:** 2026-12-31

## Context

To send payments to a server, someone types an https address, an access token and a signing secret on the phone. People give up, or make mistakes. Developers who receive payments [straight from the phone](0013-phone-webhook-delivery.md) asked for a link that they can put in their own software.

[ADR-0015](0015-setup-checklist-and-provisioning.md) said that no link or web page may open the screen that adds a server, because whoever adds one sees every payment on the phone: names, amounts and balances. A link changes that boundary, so it needs its own rules. Links also stay in chats, browser histories and screenshots.

## Decision

1. **The link is `https://pesacast.com/connect#to=<https address>&code=<one-time code>`.** It never holds a token or a secret. Everything is after the `#`, which a browser does not send to us.
2. **The phone changes the code for the credentials itself.** After the person agrees, the app sends `POST <to>` with `{"code", "claim"}`, and gets `{"address", "token", "secret"}`. `claim` is a random text that the phone makes for this link. The same code with the same claim gets the same answer, in case the first one was lost. With another claim it is refused.
3. **Nothing happens before a tap.** The app shows the host that it will really connect to, in its ASCII form, asks whether the person asked for this link, and says what the server will see. Nothing from the link is shown as a name, because the sender chose it. Taps do not count while another app draws over the screen.
4. **`address` must have the same host and port as `to`,** which is what the person saw. Only https works, and redirects are not followed.
5. **A server is saved and switched on only after a test succeeds,** as before. Other servers stay as they are. An address that the phone already sends to gets its own screen, and keeps its credentials until the new ones pass the test. Another address on the same host does not: many customers can share a host, so the phone then asks as for a new server. Once the test is sent, it is too late to cancel, because the server may already have let go of the phone before this one.
6. **Only our app opens the link by itself.** `/.well-known/assetlinks.json` names the app's package and signing key, so Android verifies the link. The button on the page names the package too.
7. **The page is a fallback, and learns nothing.** It has no visit counter, asks nothing of any server, and shows the host as text. On a computer it shows a QR code for the phone's own camera app, so PesaCast needs no camera permission.
8. **A PesaCast server makes such links itself,** with codes of 130 random bits that work once and for 10 minutes. They end when that phone makes contact, or when a new code is made. The token waits in the database sealed with the key file, and is deleted within about an hour of the code's end.

`ProvisionActivity`, for `adb`, keeps every rule of ADR-0015: a link still cannot open it.

## Alternatives considered

- **The token and secret in the link.** Nothing to build for developers, but a link that someone finds later would let them send false payments for good.
- **Our own service that keeps the credentials for the link.** We would hold other people's secrets, and PesaCast works without a service of ours.
- **A `pesacast://` link.** Any app can claim it, and it does nothing on a phone without the app.
- **Remove the code from the address bar.** It would keep it out of the browser's history, but then "Open in Chrome" from a chat app and a reload after installing would lose it. The code ends soon and works once, so it stays.

## Consequences

- Developers who want links write one more small endpoint. The docs have one to copy. Typing the three values stays possible.
- A person can still be talked into tapping Connect. The screen makes that harder, and cannot rule it out.
- If someone else uses a code first, the real phone is refused, and the server shows a phone that nobody expected. Making a new code ends the other one, unless it made contact already.
- Android below 12 may ask which app opens the link if it could not verify it.
- `/connect` and the shape of its request are a promise to other people's software: add to it, and never change a meaning.
- When the app's signing key changes, `assetlinks.json` needs the new one first.
