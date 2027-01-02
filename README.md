<p align="center">
  <img src="desktop/public/logo.png" width="96" alt="PesaCast" />
</p>

<h1 align="center">PesaCast</h1>

<p align="center">
  Real-time M-PESA payment notifications from your Android phone to your desktop or your own server.<br/>
  PesaCast reads incoming M-PESA SMS messages on Android, parses each into structured transaction data, and sends it live to a companion desktop app (over Bluetooth LE or your local WiFi), to a webhook you control, or both. Free and open source; no account, no cloud.
</p>

---

## Demo




https://github.com/user-attachments/assets/e52ceab4-d7dd-41d4-b63a-5364eeb25541



---

## Install

PesaCast is not on the Play Store, so you install the Android app from a file. Two ways:

- **One command over USB:** [`scripts/setup-phone.sh`](docs/phone-setup-script.md) downloads the release, checks its SHA-256, installs it with `adb`, grants the permissions a computer can grant, and can send your webhook settings. Use `--dry-run` first to see what it would do.
- **By hand:** follow [docs/phone-setup.md](docs/phone-setup.md).

The app opens on **Set up this phone** the first time (see [Setting up a phone](#setting-up-a-phone)). Get the desktop app from the [releases page](https://github.com/davidamunga/pesacast/releases).

---

## How It Works

```mermaid
sequenceDiagram
    participant MPESA as Safaricom / M-PESA
    participant Android as Android App
    participant Desktop as Desktop App (Tauri + React)
    participant Server as Your server (optional)

    MPESA->>Android: SMS — "You have received KES 500..."
    Android->>Android: SmsReceiver keeps only MPESA messages
    Android->>Android: MpesaParser → MpesaTransaction
    par Desktop, over Bluetooth LE or encrypted WiFi
        Android->>Desktop: transaction (JSON)
        Desktop->>Desktop: Ingest: dedupe, notify, store, show
    and Webhook, over HTTPS
        Android->>Server: signed POST, queued and retried on the phone
    end
```

---

## Project Structure

```
pesacast/
├── android/        # Android app — SMS interception, payment history, transports, phone webhook, setup
├── desktop/        # Desktop app — Tauri (Rust) + React frontend
├── docs/           # Architecture, wire format, webhook guide and schema, setup guides, ADRs
├── examples/       # Reference webhook receiver (Python)
├── scripts/        # Phone setup script, webhook test server, version sync
└── site/           # The public website and docs (Astro)
```

---

## Tech Stack

### Android (`android/`)

| Concern | Technology |
|---|---|
| Language | Kotlin |
| Min SDK | 26 (Android 8.0 Oreo) |
| Architecture | MVVM (ViewModel + ViewBinding) |
| Async | Kotlin Coroutines |
| Bluetooth | Android BLE APIs (GATT server) |
| SMS interception | `BroadcastReceiver` + `MpesaParser` |
| Background | Foreground service + `BootReceiver` (auto-start on boot and after an update) |
| Serialization | Gson |

### Desktop (`desktop/`)

| Concern | Technology |
|---|---|
| Framework | Tauri v2 (Rust backend + web frontend) |
| Frontend | React 19 + TypeScript |
| Build tool | Vite 7 |
| Styling | Tailwind CSS v4 |
| UI components | shadcn/ui + Radix UI |
| Icons | Lucide React |
| BLE (desktop) | `@mnlphlp/plugin-blec` + vendored `btleplug` |
| WebSocket server | `tokio-tungstenite` |
| Desktop notifications | `@tauri-apps/plugin-notification` |
| Package manager | pnpm |

---

## Prerequisites

### Android

- Android Studio (Hedgehog or later)
- Android device or emulator running API 26+
- A Safaricom SIM registered for M-PESA

### Desktop

- [Node.js](https://nodejs.org) 20+
- [pnpm](https://pnpm.io) — `npm install -g pnpm`
- [Rust](https://rustup.rs) (stable toolchain)
- Tauri prerequisites for your OS — see [Tauri v2 prerequisites](https://v2.tauri.app/start/prerequisites/)

---

## Getting Started

### 1. Clone the repo

```bash
git clone https://github.com/davidamunga/pesacast.git
cd pesacast
```

### 2. Run the Android app

Open the `android/` folder in Android Studio, connect your device, and run the `app` configuration.

> The app requires the following permissions (granted at runtime on first launch):
> - `RECEIVE_SMS` — to read M-PESA messages (granted at runtime; Android 13+ may also need "Allow restricted settings" for a sideloaded app)
> - `BLUETOOTH_CONNECT` / `BLUETOOTH_ADVERTISE` — for the BLE transport (optional; never required for the app to run)
> - `POST_NOTIFICATIONS` — for the foreground service notification (optional)
>
> It also declares, without a prompt: `INTERNET` and `ACCESS_NETWORK_STATE` (WiFi transport and webhook), `CHANGE_WIFI_MULTICAST_STATE` (mDNS discovery), `FOREGROUND_SERVICE` and `FOREGROUND_SERVICE_CONNECTED_DEVICE`, `RECEIVE_BOOT_COMPLETED` (restart after reboot) and `VIBRATE`. See [ADR-0014](docs/adr/0014-android-hardening.md).

### 3. Run the desktop app

```bash
cd desktop
pnpm install
pnpm tauri dev
```

To build a production binary:

```bash
pnpm tauri build
```

---

## Connecting Android to Desktop

PesaCast supports two transports, which can run at the same time. Transactions that arrive over both are de-duplicated on the desktop.

### Bluetooth LE

1. Turn on Bluetooth on both.
2. In the Android app, open **Destinations**, then **A computer**, and tap **Use Bluetooth**.
3. In the desktop app, open **Connect**, press **Find my phone** under Bluetooth, then **Connect** next to your phone.

### WiFi

1. Put both devices on the same network.
2. In the Android app, open **Destinations**, then **A computer**, and turn on **Let computers connect over Wi-Fi**. It shows the pairing token, and the phone's IP and port.
3. In the desktop app, open **Connect**, press **Find my phone** under Wi-Fi and choose yours (or enter the IP by hand), paste the token, and press **Connect**.

The connection is a token-authenticated WebSocket (default port `7877`) and is only accepted from private-network addresses. Traffic is end-to-end encrypted with a key exchange authenticated by the pairing token (see [ADR-0011](docs/adr/0011-encrypt-wifi-transport.md)); the token itself is never sent. Older versions of the app (before 0.8) used an unencrypted protocol that is no longer supported, so update the phone and desktop apps together. To revoke access, press **Get a new token** on the same screen of the Android app.

---

## Setting up a phone

On the phone that receives the M-PESA messages, work through **Set up this phone**. It opens by itself the first time; later, open **Destinations, Check this phone, Go through setup again**. It shows one step at a time, in the order to do them, each with a button that opens the right system screen:

- **SMS permission**, including the "Allow restricted settings" step Android 13+ asks for when an app was installed outside a store;
- **Battery**: exclude PesaCast from battery optimisation so payments are not delayed or lost;
- **Your phone maker's auto-start menu** (Tecno, Infinix, itel, Xiaomi, Oppo, realme, vivo, Samsung, Huawei): it cannot be read by the app, so you confirm it yourself;
- **Notifications** (Android 13+), so the phone shows that PesaCast is running;
- **Where payments go**: a computer, your own server, both, or only this phone;
- **A test** that sends a clearly labelled test to everything that is on and shows each result. A connected desktop shows a fake test payment; the webhook receives a `"test": true` request with no transaction.

Menu names differ between phones and software versions, so treat the hints as guidance. Design notes: [ADR-0015](docs/adr/0015-setup-checklist-and-provisioning.md).

## Webhook from the phone

The Android app can send each transaction to your own server, without a desktop running. Open **Destinations**, then **Your server**, fill in the address (HTTPS), an optional access token and an optional signing secret, and press **Save and send test**. If the test succeeds, the settings are saved and sending is on; if not, nothing changes. Transactions are queued on the phone and retried until your server accepts them, so use the `Idempotency-Key` header to avoid duplicates. You can add up to 5 servers, for example a till system and a PesaCast server: each gets every payment, and one that is down does not hold up the others. Details and receiver examples: [docs/webhooks.md](docs/webhooks.md); decisions: [ADR-0013](docs/adr/0013-phone-webhook-delivery.md), [ADR-0034](docs/adr/0034-several-servers-on-the-phone.md).

Transaction data (amounts, names, references, balances) leaves the phone when this is on, so only point it at a server you control. An SMS is not proof of payment: let a person check the M-PESA balance or statement before goods or credit are released (see [docs/webhooks.md](docs/webhooks.md#sms-is-not-proof-of-payment)). To try it quickly, use the test receiver in `scripts/webhook-test-server.mjs`.

---

## Parsed Transaction Fields

Each M-PESA SMS is parsed into the following structure. The same fields are sent to the desktop and in the webhook ([wire format](docs/protocol.md), [JSON Schema](docs/webhook-payload.schema.json)).

| Field | Description |
|---|---|
| `type` | Always `mpesa_txn` |
| `direction` | `received`, `sent`, `paid`, `withdrawn`, `airtime`, `fuliza`, `deposited`, `reversed`, `settlement_in` or `settlement_out`. Only `received` is money from someone else. New values may be added |
| `amount` | Transaction amount |
| `currency` | Currency (e.g. `KES`) |
| `from` | Sender name, or the merchant for payments you made |
| `ref` | M-PESA confirmation code |
| `time` | When the transaction happened (ISO 8601) |
| `balance` | M-PESA or till balance after the transaction |
| `transaction_cost` | Optional. The fee, when the message states one |
| `account` | `till` for a Buy Goods till. `mpesa`, or left out, for the person's own M-PESA |

Identity is `(ref, time)`, and for a till `(ref, time, direction)`; see [CONTEXT.md](CONTEXT.md).

---|---|
| `type` | Transaction type (e.g. `RECEIVED`, `SENT`, `PAYBILL`, `BUY_GOODS`, `WITHDRAW`) |
| `amount` | Transaction amount |
| `currency` | Currency (e.g. `KES`) |
| `sender` / `recipient` | Counterparty name or number |
| `reference` | M-PESA confirmation code |
| `timestamp` | Date and time of the transaction |
| `balance` | Remaining M-PESA balance after the transaction |

---

## Documentation

| Read | For |
|---|---|
| [docs/architecture.md](docs/architecture.md) | Components, data flow and trust boundaries |
| [docs/protocol.md](docs/protocol.md) | Wire format: BLE, the encrypted WiFi channel and the webhook |
| [docs/server/setup.md](docs/server/setup.md) | Setting up your own PesaCast server, on a shop computer or a rented one |
| [docs/server/integrate.md](docs/server/integrate.md) | Connecting your software to that server: webhooks and the API |
| [docs/webhooks.md](docs/webhooks.md) | Receiving payments straight from a phone, without a PesaCast server |
| [docs/phone-setup.md](docs/phone-setup.md) and [docs/phone-setup-script.md](docs/phone-setup-script.md) | Installing and provisioning a phone |
| [docs/adr](docs/adr/README.md) | Why the code is the way it is |
| [CONTRIBUTING.md](CONTRIBUTING.md) and [AGENTS.md](AGENTS.md) | Working on the project |

---

## Security

Please report vulnerabilities privately; see [SECURITY.md](SECURITY.md). The design of the encrypted WiFi channel and the reasoning behind other security choices are in [docs/adr](docs/adr/README.md).

---

## License

[MIT](./LICENSE) © 2026 David Amunga
