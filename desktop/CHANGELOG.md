# pesacast

## 0.16.2

### Patch Changes

- eb9d5dc: Shorter, plainer wording in the desktop app, the Android app and the server's pages. The steps for connecting a phone by Bluetooth or Wi-Fi now match the screens. Desktop notifications no longer show your balance, so that customers can't read it.

## 0.16.1

### Patch Changes

- a260ac3: Android: waiting for a computer over Bluetooth uses less battery.
- 4e659e4: Desktop: the app opens with less to load, because the Excel export loads when you use it.
- 0074b40: Android: less work in the background for each payment when a server is set up.
- fd874f5: Android: opening the app again and again while no computer is connected no longer leaves old Bluetooth connections open.
- 5141af7: Desktop: a new payment no longer redraws the whole list, and a payment that arrives again after a restart is shown once.

## 0.16.0

### Minor Changes

- a7a9d2b: Android: tell your PesaCast server every 15 minutes that the phone still works, with its battery level and whether it can read messages. The server's screen in the app shows everything it tells. Other servers get this only if they ask for it.

## 0.15.0

### Minor Changes

- 3ae5108: Android: connect the phone to a server by tapping a pesacast.com link or scanning a QR code. The app shows the address and asks first, and saves the server only after it accepts a test. Nobody has to type an address, a token or a secret.

## 0.14.0

### Minor Changes

- 99584de: The phone no longer gives up on a payment because of a redirect, a login page or a wrong address in front of your server. It keeps trying, and holds up to 1,000 unsent payments for 90 days instead of 500 for 7 days. A payment that was saved but not queued when the app stopped is now sent after a restart. A server's screen shows how many payments were not sent, with one button to send them all again.

### Patch Changes

- b18db07: The Android app starts again by itself after an update. Before, it stayed off until you opened it or a payment arrived, so desktops got nothing and unsent payments waited.

## 0.13.0

### Minor Changes

- 2bdbd21: Payments to a till (Lipa na M-PESA Buy Goods) now show, beside those to your own M-PESA and with their own total. Settlements to a head office, money taken out of the till, cash deposits and withdrawals, airtime, and reversals of your own payments show too, but are not counted as money received. In the phone app's search you can choose the till or M-PESA, and money that only moved. Payments to a paybill are still not read.

### Patch Changes

- 2cad651: The Android app no longer closes during setup on a phone that has not been online yet.

## 0.12.0

### Minor Changes

- 1d8bfdb: The Android app can send payments to several servers, for example your till system and your PesaCast server. Each has its own name, switch and test, and one that is down doesn't hold up the others. The server you already use stays connected. Settings sent from a computer now add a server, unless the phone already has that address.
- 1d8bfdb: The Android app tells you when a newer version is out, and opens the download. It asks GitHub once a day when you open the app. You can turn this off, or check yourself, under **This phone**.

## 0.11.0

### Minor Changes

- 022b6e2: The Android app has a dark mode. Choose it under **This phone**, or let it follow the phone. Its lasting notification now shows how many payments came today, and says clearly when something needs you.

### Patch Changes

- 022b6e2: A payment sent over Wi-Fi no longer waits up to half a minute on rare occasions.

## 0.10.1

### Patch Changes

- 2d46b1c: The desktop app no longer sends the phone's test payment to your own server or API. It was stored there as a real payment of KES 500.

## 0.10.0

### Minor Changes

- 631a324: The Android app's Connect tab is now Destinations: your computer and your server each have one switch, a plain state, a test and a way to remove them. A new server address is used only after a test succeeds, so a typing mistake no longer switches off a server that works. Setup opens by itself on a new phone and takes you through one step at a time, and a new screen checks this phone and offers a fix for each problem. Switching computers off now disconnects them. There is also an optional sound for money received (off by default).
- c5c37f4: The Android app now opens on a Payments screen that keeps your history (up to 1,000 payments, 90 days), shows whether each payment reached your computer or server, and lets you search and send a payment again. One status line says plainly whether payments are being caught and sent, including on phones that only use a webhook, and warns about M-PESA messages it could not read. The app is now light, for use in daylight. Opening the app no longer disconnects a desktop on WiFi, and Bluetooth sending works again after the service restarts.

## 0.9.0

### Minor Changes

- 20d4c30: Add an optional webhook on the Android app: send each M-PESA transaction from the phone straight to your HTTPS endpoint, without a desktop. Deliveries are queued on the phone and retried, carry an idempotency key, and can be signed with an HMAC secret. Cleartext network traffic is now disallowed in the app.
- 5e50952: Add a provisioning screen so the webhook can be configured from a computer with `adb` instead of typing on the phone. It shows the destination host and needs one tap to confirm, accepts only https addresses, and switches the webhook on only after a successful test. Releases now also publish a SHA-256 checksum next to the Android APK.
- 49b8f57: Remove the unencrypted WiFi protocol. Phone and desktop must both be updated: older versions can no longer connect over WiFi (Bluetooth is unaffected). The "Allow unencrypted connections" setting and the desktop's "Connect without encryption" fallback are gone.
- 6bdbcfc: Add a setup checklist to the Android app (Connect tab, then Setup checklist). It shows what a phone still needs before it reliably forwards payments (SMS permission and Android's restricted-settings step, battery optimisation, the phone maker's auto-start menu, a destination), opens the right system screen for each, and runs an end-to-end test through every enabled destination.

### Patch Changes

- a9334f6: Android fixes: phones without Bluetooth can now run the app (webhook and WiFi), copying the WiFi token hides it from the clipboard preview, the boot receiver is no longer exported, and the app now tells you when Android reset its secure storage and a saved token or webhook secret has to be entered again. The WiFi token shown in the app now updates the first time WiFi is enabled.
- c6f9a25: Harden the Android app: disable cloud backup and device transfer, stop writing SMS text to the log, store the WiFi pairing token encrypted (existing tokens are migrated), remove unused permissions, and make the SMS and webhook features keep working when Bluetooth permission is denied. After a denial the app now explains what is needed and links to Settings.
- 6f18561: Webhook payload additions for integrators: every push now carries `schema_version`, `source` and a per-install `device_id` (also as an `X-PesaCast-Device-Id` header), and the desktop push uses the same envelope and idempotency key as the phone so a receiver can de-duplicate across both. The format is published as a JSON Schema and an OpenAPI description, with a reference receiver that stores events in a database.

## 0.8.0

### Minor Changes

- 8d1f142: Encrypt the WiFi transport. The desktop and phone now agree on session keys with an ephemeral key exchange authenticated by the pairing token, and every transaction is sent as an encrypted record. The token is no longer sent over the network. The phone refuses older, unencrypted desktop versions by default: update the desktop app, or turn on "Allow unencrypted connections" in the Android app as a stopgap. The desktop shows when a connection is not encrypted and asks before falling back.

## 0.7.1

### Patch Changes

- b9cba89: Fix BLE transactions being corrupted when a name contains accented characters or emoji that fall on a chunk boundary, and when a chunk happens to start with digits followed by a colon (for example inside a timestamp).
- 2f794d1: Fix Paybill payments to a numeric account number (for example KPLC prepaid) being shown as "sent" instead of "paid".
- ce67fd8: Cap the Android BLE pending-transaction queue and make it thread-safe, and stop `MirrorService` from stacking duplicate notification collectors.

## 0.7.0

### Minor Changes

- 4aed464: Add "Find my phone" to the WiFi card: the desktop discovers the phone over mDNS and fills in its IP and port. The pairing token is still entered manually.

## 0.6.0

### Minor Changes

- e13e3a3: Add WiFi transport: the Android app can serve transactions over a token-authenticated WebSocket on the local network, and the desktop app can connect to it as an alternative to Bluetooth LE. Includes a reworked Android UI with Transactions and Connect tabs.

## 0.5.1

### Patch Changes

- fix: ble transport reliability

## 0.5.0

### Minor Changes

- feat: add websocket broadcast option

## 0.4.0

### Minor Changes

- 79d018d: feat: add auto export to api option
- 79d018d: add fuliza attribution
- 79d018d: feat: add transaction cost column and exports
- 79d018d: feat: add db(sqlite) persistence option

### Patch Changes

- 79d018d: fix: webhook push tauri permissions

## 0.3.0

### Minor Changes

- 146064e: feat: add export transactions
- 146064e: feat: add webhook push

## 0.2.6

### Patch Changes

- 2a8340a: fix: release updater json

## 0.2.5

### Patch Changes

- 4688dbb: fix: generate updater json

## 0.2.4

### Patch Changes

- 742bd39: fix: update banner

## 0.2.3

### Patch Changes

- 1c8afbc: fix: release workflow

## 0.2.2

### Patch Changes

- fix: app versioning

## 0.2.1

### Patch Changes

- defb3ad: fix: update banner state

## 0.2.0

### Minor Changes

- 2115b9f: feat: add multi device connect broadcast

## 0.1.2

### Patch Changes

- 1c61518: feat: initial release

## 0.1.1

### Patch Changes

- 5d5fc51: feat: initial release
