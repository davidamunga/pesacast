# Protocol

The Android and desktop apps are released and updated independently. Treat everything here as a compatibility contract and prefer additive changes.

## Transaction JSON

One transaction per message. Field names are fixed.

| Field | Type | Notes |
|---|---|---|
| `type` | string | Always `"mpesa_txn"` from Android today |
| `direction` | string | `received` \| `sent` \| `paid` \| `withdrawn` \| `airtime` \| `fuliza` \| `deposited` \| `reversed` \| `settlement_in` \| `settlement_out`; new values may be added |
| `amount` | number | |
| `currency` | string | `"KES"` |
| `from` | string | Sender name or merchant |
| `ref` | string | M-PESA reference code |
| `time` | string | ISO-8601 instant |
| `balance` | number | Balance after the transaction |
| `transaction_cost` | number, optional | Omitted when absent |
| `account` | string, optional | `till`, or `mpesa`, which is also what it means when absent ([ADR-0036](adr/0036-till-messages.md)). The apps leave it out for `mpesa`; the server always sends it |

Identity of a transaction is `(ref, time)`. If `account` is `till` it is `(ref, time, direction)`, because the two messages of a settlement share the first two. Unknown extra fields are ignored by the Rust side; keep it that way so newer phones work with older desktops.

Defined in: `android/.../model/MpesaTransaction.kt`, `desktop/src-tauri/src/model.rs`, `desktop/src/domains/transactions/types.ts`.

## BLE

- Phone is the GATT peripheral, desktop the central.
- Service UUID `E7A12345-B09E-4B3C-83A6-00112233AABB`; transaction characteristic `E7A12346-B09E-4B3C-83A6-00112233AABB` (notify). Defined in `model/` on Android and `desktop/src/domains/connection/constants.ts`.
- **Framing:** payload is `"<length>:<json>"` in UTF-8, split into chunks of at most `negotiated MTU − 3` bytes (20 bytes before MTU negotiation). Android implements this in `BleFraming`; the desktop reassembles in `ble-framing.ts` (`FrameReassembler`). Both have unit tests.
- **`<length>` counts UTF-16 code units** (Kotlin `String.length` = JavaScript `string.length`), not bytes. An accented character counts 1, an emoji counts 2. Keep it that way: changing it breaks older desktop/Android pairs.
- **Chunks never split a character.** The desktop decodes every notification on its own, so Android cuts chunks only at character boundaries (a chunk can be a few bytes shorter than the limit).
- **While a frame is in progress every chunk is data**, even if it looks like a header (`12:12:00+03:00` inside a timestamp). A partial frame idle for more than 5 s is abandoned. The desktop also accepts an unframed single JSON chunk.

## WiFi

Transport: WebSocket on `<phone-ip>:<port>`, default port `7877`, with the encrypted channel below ([ADR-0011](adr/0011-encrypt-wifi-transport.md)).

Common rules:

- Transactions generated while no client is authenticated are queued (max 50, in memory) and delivered on the next authenticated connection.
- Peers outside loopback, private IPv4 (10/8, 172.16/12, 192.168/16), IPv6 link-local and IPv6 ULA are refused. 5 failed attempts in 60 s blocks the source IP.
- An unauthenticated socket is closed (`1008`) after 5 s.
- Discovery: the phone registers mDNS service `_pesacast._tcp.` (service name `PesaCast`, port = the WebSocket port). The desktop browses for it with the `discover_wifi_devices` command and fills in IP and port. The advertisement carries no secret; the pairing token is always entered by the user.

### Secure channel (v2)

Preferred. The pairing token is the pre-shared key; it is never sent.

**Primitives:** ECDH on P-256, HKDF-SHA256, AES-256-GCM. Binary values in JSON are standard base64 with padding.

1. **Client hello** (text): `{"v":2,"hello":{"pub":"<b64>","nonce":"<b64>"}}`
   - `pub`: client ephemeral public key, 65-byte uncompressed point (`0x04 || X || Y`).
   - `nonce`: 16 random bytes.
2. **Server hello** (text): same shape with the server's ephemeral key and nonce. The server must validate that `pub` is a point on the curve.
3. **Key derivation** (both sides):
   - `shared` = ECDH(own private, peer public), the 32-byte X coordinate.
   - `okm` = HKDF-SHA256(`ikm` = `shared`, `salt` = UTF-8 bytes of the token string, `info` = `"pesacast-v2"` (ASCII) `|| clientPub || serverPub || clientNonce || serverNonce`, length 64).
   - `key_c2s` = `okm[0..32]`, `key_s2c` = `okm[32..64]`.
4. **Record** (binary frame): `counter (8 bytes, big-endian) || ciphertext || tag (16 bytes)`.
   - Nonce (12 bytes): `0x00000000 || counter`.
   - AAD (9 bytes): direction byte (`0x01` client-to-server, `0x02` server-to-client) `|| counter`.
   - Each direction has its own counter starting at 0 and increasing by 1 per record. A receiver rejects a record whose counter is not exactly the expected next value, or that fails authentication, and closes the connection.
   - Plaintext is UTF-8 JSON.
5. **Authentication:** the client sends its first record, `{"ready":true}`. If the server cannot decrypt it, the token is wrong: the server records a failed attempt for the IP and closes (`1008`). Otherwise the server replies with the record `{"status":"ok"}`.
6. After that the server sends one record per transaction (the transaction JSON above). Client records after `ready` are ignored.

Test vectors: [wifi-crypto-vectors.json](wifi-crypto-vectors.json).

### Older clients

Earlier releases used an unencrypted protocol (first message `{"auth":"<token>"}`). It is no longer supported ([ADR-0012](adr/0012-remove-wifi-v1-plaintext.md)): the server closes such a connection with `1008 Bad request`, and the desktop reports that the phone must be updated.

## Phone webhook (Android, optional)

[ADR-0013](adr/0013-phone-webhook-delivery.md). When enabled, the phone `POST`s each parsed transaction to a user-configured **HTTPS** URL, independent of any desktop. Redirects are not followed. Plain `http://` is refused.

**Request**

```
POST <url>
Content-Type: application/json
User-Agent: PesaCast-Android
Idempotency-Key: <ref>@<time>
X-PesaCast-Device-Id: <device_id>
X-PesaCast-Timestamp: <unix seconds>
X-PesaCast-Signature: v1=<hex>        (only if a signing secret is set)
Authorization: Bearer <token>         (only if a token is set)
```

Body: the envelope below. The desktop app's push uses the same envelope with `"source": "desktop"`. The formal definition is [webhook-payload.schema.json](webhook-payload.schema.json) (JSON Schema) and [openapi/pesacast-webhook.yaml](openapi/pesacast-webhook.yaml) (the endpoint you implement); both are checked against the code in tests.

```json
{
  "schema_version": 1,
  "source": "android",
  "device_id": "5b0f6c1e-6a9a-4f4f-9e0e-2c5d7c0a9d11",
  "exported_at": "2026-10-24T10:00:01.234Z",
  "transactions": [ { "type": "mpesa_txn", "ref": "ABC123", "time": "...", "amount": 500.0, "...": "..." } ],
  "count": 1
}
```

- `schema_version` is incremented only for incompatible changes; adding optional fields does not change it. Receivers must ignore unknown fields.
- `device_id` is a random identifier created once per install (a UUID; not a secret, and not derived from the device or the user). Use it to tell phones or desktops apart. It changes if the app is reinstalled or its storage is cleared.
- `Idempotency-Key` is `<ref>@<time>`, or `<ref>@<time>@<direction>` if `account` is `till`, and is the same whether the phone or the desktop sent the transaction, so a receiver that de-duplicates on it (or on `ref` plus `time`) stores a transaction once even if both apps push to it. The desktop sends the key only for a single-transaction push.

The "Save & send test" button sends the same envelope with `"test": true`, an empty `transactions` array and `"count": 0`. Receivers must not record it as a transaction. Receivers must ignore unknown fields.

**Check-ins.** A server that wants to know whether the phone still works answers accepted requests (`2xx`) with the header `X-PesaCast-Check-In: yes`. The phone then sends it a test every 15 minutes, with `phone` in the envelope, and stops when an accepted request comes back without the header. Others never get one. Android can put a check-in off by some minutes. See [ADR-0045](adr/0045-phone-check-ins.md).

```json
"phone": { "battery": 64, "charging": true, "reads_messages": true, "waiting": 0, "app_version": "0.16.0" }
```

`battery` is in percent and left out if the phone does not know it. `waiting` counts the payments that wait for this server. A failed check-in is not tried again, and changes nothing for the payments.

**Signature.** `v1=` plus the lowercase hex HMAC-SHA256 of the ASCII string `<timestamp>.` followed by the raw request body bytes, keyed with the signing secret (UTF-8). Verify with a constant-time comparison and reject timestamps older than a few minutes. See [webhooks.md](webhooks.md) for examples.

**Delivery** is at-least-once and in order. The queue is persisted on the phone (max 1,000 items, 90 days, oldest dropped first; [ADR-0037](adr/0037-phone-keeps-unsent-payments.md)).

| Response | Behaviour |
|---|---|
| `2xx` | Delivered; item removed |
| `404`, `405`, `408`, `410`, `425`, `429`, `3xx`, `5xx`, network error | Retried with backoff (5 s, doubling, max 15 min); the same `Idempotency-Key`. Later items wait |
| `401`, `403` | Delivery pauses and the queue is kept until settings change or the user retries |
| Other `4xx` | That item is dropped and the error shown in the app. The user can send it again |

App versions before ADR-0037 also drop an item after `3xx`, `404`, `405`, `410` and `425`, and keep 500 items for 7 days.

## Server webhook (optional)

[ADR-0023](adr/0023-server-webhooks-and-api.md). A [PesaCast server](../server/README.md) `POST`s each payment to the addresses its owner added, with the same envelope, headers and signature as the phone. `source` and `device_id` are those of the app that read the message. What differs:

- `Idempotency-Key` is `<ref>@<time>@<direction>`. When one of a business's numbers pays another, both sides share the first two.
- The envelope also has `business`, and each transaction `id`, `seq` and `number`.
- `balance` is left out unless the owner allowed it.
- It is always signed, and never has an `Authorization` header.
- One transaction in each request.

| Response | Behaviour |
|---|---|
| `2xx` | Delivered |
| `404`, `405`, `408`, `410`, `425`, `429`, `3xx`, `5xx`, network error | Tried again: 5 s, doubling to 15 min. Paused after 24 hours and at least 20 tries |
| `401`, `403` | Paused; the queue is kept |
| Other `4xx` | That payment is marked failed, and the next one is sent. It can be sent again by hand |

## Local broadcast (desktop, optional)

`ws://127.0.0.1:7878` (configurable, off by default). Server-to-client only: every ingested transaction as the JSON above. Handshakes with an `Origin` header are rejected with `403`.
