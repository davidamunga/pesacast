# Context

Shared vocabulary. Use these terms exactly in code, docs and commits.

| Term | Meaning |
|---|---|
| **Transaction** | A parsed M-PESA SMS (`MpesaTransaction`): type, direction, amount, currency, from, ref, time, balance, optional transaction cost. Identity is `(ref, time)`, and for a till `(ref, time, direction)`. |
| **Direction** | One of `received`, `sent`, `paid`, `withdrawn`, `airtime`, `fuliza`, `deposited`, `reversed`, `settlement_in`, `settlement_out`. Only `received` is money from someone else, and only it is counted. |
| **Account** | What a message is about: `mpesa`, the person's own M-PESA, or `till`, a Lipa na M-PESA Buy Goods till. One phone can get both. Their totals are never added. See ADR-0036. |
| **Settlement** | A till's money on its way to a head office. M-PESA sends two messages for it, and each is an entry of its own. |
| **Mirror / mirroring** | Relaying transactions from the phone to the desktop. Toggled by the user on Android (`mirroringEnabled`). |
| **Transport** | A way to carry transactions from phone to desktop. Currently **BLE** and **WiFi**. Transports are independent and may run at once. |
| **Mirror service** | The Android foreground service (`MirrorService`) that keeps transports alive in the background. |
| **Peripheral / central** | BLE roles. The phone is the GATT *peripheral* (server); the desktop is the *central* (client). |
| **WiFi transport** | The phone hosts a WebSocket server on the LAN; the desktop connects as a client. |
| **Pairing token** | Random secret generated on the phone that the desktop sends to authenticate a WiFi connection. |
| **Phone webhook** | Optional Android feature that POSTs each transaction from the phone to one or more user-configured HTTPS URLs, independent of any desktop. Not the same as the desktop's webhook push or the local broadcast. |
| **Device id** | A random UUID created once per install, sent in every webhook request (`device_id`, and the `X-PesaCast-Device-Id` header) so a receiver can tell phones apart. Not a secret; it changes if the app is reinstalled. |
| **Provisioning** | Configuring a phone from a computer: installing the app and sending webhook settings over `adb` (`scripts/setup-phone.sh`, `ProvisionActivity`). See ADR-0015. |
| **Receiver** | The server that accepts the phone's webhook requests. See `docs/webhooks.md` and `examples/webhook-receiver`. |
| **Check-in** | A request in which the phone tells a server that it still works, and how it is: battery, charging, whether it can read messages, payments waiting, app version. Every 15 minutes, only to a server that asked. See ADR-0045. |
| **Offline** | On the server: a phone that checks in, but made no contact for 45 minutes. |
| **Destination** | Somewhere the phone sends each transaction: the desktop app ("your computer", over any transport) or one of up to 5 servers (phone webhooks), each with its own switch and queue. Shown on the Destinations tab of the Android app. See ADR-0017 and ADR-0034. |
| **Setup checklist** | The Android screen "Set up this phone" that shows, one step at a time, what a phone still needs before it reliably forwards payments (SMS permission, battery settings, the phone maker's auto-start menu, a destination) and runs an end-to-end test. See ADR-0015. |
| **Local broadcast** | Optional desktop WebSocket server on `127.0.0.1:7878` that re-publishes every ingested transaction to local tools. Not related to the WiFi transport. |
| **Ingest** | The desktop pipeline every transaction passes through: parse, dedupe, notify, emit, broadcast. |
| **Server** | The self-hosted part of PesaCast, in `server/`. Called "PesaCast" or "your PesaCast server" in anything people read. Not the same as a receiver, which someone else wrote. See ADR-0018. |
| **Business** | On the server: the owner of numbers, payments, subscribers and people. Every record belongs to exactly one. |
| **Number** | On the server: one phone and what it gets messages about: an M-PESA number, a till, or both. |
| **Payment** | A transaction as stored on the server. Identity is `(business, ref, time, direction)`. |
| **Subscriber** | On the server: a phone, computer, webhook or API key that gets a business's payments, limited to the numbers, and if wanted the account, it was given. |
| **Webhook** | On the server: an address of someone else's software that is sent each payment. Unlike the *phone webhook*, which the phone sends by itself. |
| **API key** | On the server: lets a script read a business's payments under `/v1`, limited to what the owner chose. |
| **Delivery** | On the server: one payment going to one subscriber, with its attempts and result. |
| **Alert** | On the server: what an owner wants to hear about. When a payment fits it, its recipients get an email or SMS. Not called a rule. See ADR-0050. |
| **Recipient** | On the server: someone a business's alerts can send to, by email or SMS. |
| **Changeset** | A pending version bump in `.changeset/`. |
