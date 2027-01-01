# Architecture

PesaCast has two apps. The phone sends each transaction to the desktop over a local link, and can also post it to a server you choose. That can be your own software, or the self-hosted PesaCast server in `server/`. The project runs no server or cloud itself.

```mermaid
flowchart LR
    SMS[M-PESA SMS] --> R[SmsReceiver]
    R --> P[MpesaParser]
    P --> TM[TransportManager]
    subgraph Android
      TM --> BLE[BleTransport<br/>GATT server]
      TM --> WIFI[WifiTransport<br/>WebSocket server]
      TM --> WH[WebhookDelivery<br/>one per server: queue, sign, retry]
      MS[MirrorService<br/>foreground] -.keeps alive.-> TM
    end
    BLE -- BLE notify --> UB[useBle]
    WIFI -- encrypted WebSocket --> UW[useWifi]
    WH -- HTTPS POST --> YS[Your servers]
    subgraph Desktop
      UB --> ING[ingest.rs]
      UW --> ING
      ING --> N[Notification]
      ING --> E[emit mpesa-transaction]
      ING --> B[Local broadcast<br/>127.0.0.1:7878]
      E --> UI[React feed + SQLite + webhook push]
    end
```

## Android (`android/`)

| Component | Role |
|---|---|
| `sms/SmsReceiver`, `MpesaParser` | Detect and parse M-PESA SMS into `MpesaTransaction` |
| `payments/` (`PaymentStore`, `HomeStatus`, `DestinationStatus`) | Payment history with a delivery result per destination, and the one status shown on Payments and in the notification. See [ADR-0016](adr/0016-payment-history-on-the-phone.md) |
| `transport/TransportManager` | Owns all transports, merges their state, fans out each transaction |
| `transport/BleTransport` | GATT peripheral: advertise, accept central, chunked notify |
| `transport/WifiTransport` | WebSocket server, encrypted handshake keyed by the pairing token, mDNS registration (found by the desktop's `discovery.rs`) |
| `webhook/` (`Servers`, `WebhookDelivery`, `WebhookQueue`, `WebhookSigner`) | Optional phone-to-server push to up to 5 servers, each with its own settings, queue and sender: HTTPS only, persisted queue, backoff, HMAC signature, secrets encrypted with the Keystore. See [ADR-0013](adr/0013-phone-webhook-delivery.md) and [ADR-0034](adr/0034-several-servers-on-the-phone.md) |
| `updates/` (`UpdateCheck`) | Asks GitHub for a newer version when the app is opened, and offers its file. See [ADR-0035](adr/0035-android-app-checks-for-updates.md) |
| `setup/` (`SetupChecklist`, `ProvisionActivity`) | Setup, one step at a time, ending with a test, and provisioning from a computer over `adb`. See [ADR-0015](adr/0015-setup-checklist-and-provisioning.md) and [ADR-0017](adr/0017-destinations-and-setup-screens.md) |
| `service/MirrorService` | Foreground service that keeps transports running; `BootReceiver` restarts it |
| `service/CheckInReceiver` | Wakes the phone every 15 minutes to check in with the servers that asked. See [ADR-0045](adr/0045-phone-check-ins.md) |
| `ui/` | Payments and Destinations tabs; screens for a payment, a destination, adding a computer or server, and this phone's health |

## Desktop (`desktop/`)

| Component | Role |
|---|---|
| `src/domains/connection/useBle`, `useWifi` | Frontend connection logic; hand raw JSON to Rust |
| `src-tauri/src/ingest.rs` | Single pipeline: parse, dedupe, notify, emit, broadcast |
| `src-tauri/src/ble.rs`, `wifi.rs` | Thin Tauri commands that call `ingest` |
| `src-tauri/src/ws_server.rs` | Optional local broadcast server (off by default) |
| `src-tauri/src/db.rs` | SQLite persistence, `PRIMARY KEY (ref, time, direction)` |
| `src/domains/transactions` | Feed, export, webhook auto-push |

## Server (`server/`)

| Component | Role |
|---|---|
| `internal/ingest` | `POST /in/{number}`: checks the sender, and answers so that the phone never deletes an unsaved payment. See [ADR-0020](adr/0020-server-trust-boundary.md) |
| `internal/payment` | Reads the webhook payload into payments, in whole cents |
| `internal/store` | All SQL, on SQLite or Postgres, through one writer, which also notes who made each change. See [ADR-0019](adr/0019-server-storage.md) and [ADR-0038](adr/0038-server-activity-log.md) |
| `internal/api` | Every request enters here. `/api` is for the web admin only, and `/v1` for people's scripts. An open page is told *that* something arrived, never what, and asks again |
| `internal/deliver` | Sends payments to people's webhooks, in order and with retries. Checks each address when it connects. See [ADR-0023](adr/0023-server-webhooks-and-api.md) |
| `internal/alerts` | Sends an email or SMS when a payment fits an owner's alert, in a queue of its own so that payments never wait. See [ADR-0050](adr/0050-payment-alerts.md) |
| `internal/auth` | Passwords, and slowing down guesses. See [ADR-0021](adr/0021-server-sign-in.md) |
| `ui` | The admin's pages (React), built into the binary and sent with a strict content security policy |
| `internal/secret` | Encrypts signing secrets with a key kept outside the database |
| `internal/logs` | The only way to write a log line |

## Trust boundaries

- **SMS → app:** only M-PESA formats are parsed; the SMS body is never sent as-is.
- **Phone ↔ desktop (BLE):** relies on OS-level BLE proximity; no application-level authentication.
- **Phone ↔ desktop (WiFi):** private-network peers only; encrypted channel (ECDH + AES-GCM) authenticated by the pairing token. There is no plaintext mode. See [ADR-0003](adr/0003-wifi-transport-token-websocket.md), [ADR-0011](adr/0011-encrypt-wifi-transport.md) and [ADR-0012](adr/0012-remove-wifi-v1-plaintext.md).
- **Phone → your webhooks (optional):** HTTPS only, no redirects, optional bearer token and HMAC signature, persisted retry queue on the phone. Off by default. Each server has its own credentials, and gets only its own. See [ADR-0013](adr/0013-phone-webhook-delivery.md). A server that asks for it also hears every 15 minutes that the phone works, and its battery level. See [ADR-0045](adr/0045-phone-check-ins.md).
- **Phone or desktop → self-hosted server (optional):** each has its own token and signing secret. A sender that has signed once must always sign. HTTPS comes from the proxy in front. See [ADR-0020](adr/0020-server-trust-boundary.md).
- **Browser → server's admin:** people sign in with email and password. What they can see and do depends on their role and on the businesses and numbers they were given. See [ADR-0039](adr/0039-server-roles.md). Only owners let someone in, with a link. See [ADR-0040](adr/0040-server-invites.md). A sign-in can end sooner on a shared device, and owners decide how long each lasts. See [ADR-0041](adr/0041-server-shared-devices.md) and [ADR-0043](adr/0043-owners-decide-how-long-sign-ins-last.md). They can add a code from an app, or a passkey, and an owner can require one from owners and managers. See [ADR-0042](adr/0042-server-more-than-a-password.md). An owner can have the link emailed through their own provider. See [ADR-0048](adr/0048-server-email-and-sms-settings.md). Whoever can run commands on the server can become the owner. See [ADR-0021](adr/0021-server-sign-in.md).
- **Server → people's webhooks (optional):** HTTPS, always signed, no redirects, and never to the server's own network unless a setting allows it. Money movements other than payments received, and balances, only if the owner chose them.
- **Server → email and SMS providers (optional):** the owner's own accounts. They see the names and amounts in the texts that an owner wrote, and only an owner with a password adds someone to send to. See [ADR-0047](adr/0047-email-and-sms-adapters.md) and [ADR-0050](adr/0050-payment-alerts.md).
- **People's scripts → server's `/v1`:** an API key that can only read, and only what the owner chose. Browsers are refused. See [ADR-0023](adr/0023-server-webhooks-and-api.md).
- **Phone → GitHub:** once a day when the app is opened, only to hear of a newer version. The same request for everyone; can be turned off. See [ADR-0035](adr/0035-android-app-checks-for-updates.md).
- **Desktop → local tools:** loopback only, browser origins refused. See [ADR-0006](adr/0006-local-broadcast-rejects-browser-origins.md).
- **Desktop → webhook:** user-configured URL and bearer token; sends transactions off-device by the user's choice.

Decisions: [docs/adr](adr/README.md).
