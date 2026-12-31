# Receiving PesaCast webhooks

How to accept transactions that the Android app (or the desktop app) pushes to your URL. The wire format is in [protocol.md](protocol.md#phone-webhook-android-optional).

**Do you run a PesaCast server?** Then read [server/integrate.md](server/integrate.md) instead: it sends the same request, and also has an API to look payments up.

## SMS is not proof of payment

PesaCast forwards the text of an M-PESA SMS. That is useful for notifications, dashboards and reconciliation, but it is not authoritative: the sender name on an SMS can be spoofed, and a message can be delayed, duplicated or missing if the phone was off or out of signal. Before you release goods or credit an account, let a person check the M-PESA balance or statement of the phone that was paid.

Safaricom's Daraja API can't confirm payments to a phone number. It covers [transactions on a business account](https://developer.safaricom.co.ke/apis/TransactionStatus) (a paybill or till), so it can confirm payments to your till only if you have set up Daraja for that till. If your system must release or credit automatically, take payments to a paybill or till with Daraja instead (C2B or STK push).

## Contract and a starting point

- **Format:** [webhook-payload.schema.json](webhook-payload.schema.json) is the JSON Schema of the request body, and [openapi/pesacast-webhook.yaml](openapi/pesacast-webhook.yaml) describes the endpoint you implement (headers, status codes and what the phone does for each). Both are checked against the app's output in tests.
- **Reference receiver:** [examples/webhook-receiver](../examples/webhook-receiver/README.md) is a small Python service (standard library plus SQLite) that verifies requests, answers test pings, de-duplicates in the database, and keeps the raw events. Its tests include the same signature vector the Android tests use.
- **Telling senders apart:** every request carries `device_id` (also as the `X-PesaCast-Device-Id` header) and `source` (`android` or `desktop`).

## Let people connect with a link

Instead of typing your URL, token and secret, people can tap a link or scan a QR code in your software. The link holds only a one-time code, which the phone changes for the credentials after the person agreed: [the guide](https://pesacast.com/docs/setup-link), with an example, and [ADR-0044](adr/0044-setup-links.md).

## What to do on every request

1. **Verify the signature** (if you set a signing secret in the app).
2. **Reject old timestamps** (a few minutes) to stop replays.
3. **Ignore test pings**: `"test": true` with an empty `transactions` array.
4. **De-duplicate** on `Idempotency-Key` (`<ref>@<time>`, for a till also `@<direction>`) or, better, on `ref`, `time` and `direction`: when one of your own numbers pays another, both sides have the same `ref` and `time`. The [server](server/integrate.md) puts the direction in its key too. Delivery is at-least-once, and if you enable the push on both the phone and the desktop you will see each transaction twice; both apps use the same key, so a unique constraint in your database keeps one. The desktop sends a key only for a single-transaction push and does not sign requests (it uses the bearer token), so accept either a valid signature or the token.
5. **Answer `2xx` quickly.** Anything else makes the phone retry (`5xx`, `429`, `408`) or pause (`401`, `403`).

## Node (Express)

```js
import crypto from "node:crypto";
import express from "express";

const SECRET = process.env.PESACAST_SECRET;
const seen = new Set(); // use a database table with a unique key, see below

const app = express();
// Keep the raw bytes: the signature covers the body exactly as sent.
app.use(express.raw({ type: "application/json" }));

app.post("/hook", (req, res) => {
  const timestamp = req.get("x-pesacast-timestamp") ?? "";
  const signature = req.get("x-pesacast-signature") ?? "";

  const expected =
    "v1=" + crypto.createHmac("sha256", SECRET).update(`${timestamp}.`).update(req.body).digest("hex");
  const ok =
    signature.length === expected.length &&
    crypto.timingSafeEqual(Buffer.from(signature), Buffer.from(expected));
  const fresh = Math.abs(Date.now() / 1000 - Number(timestamp)) < 300;
  if (!ok || !fresh) return res.sendStatus(401);

  const payload = JSON.parse(req.body.toString("utf8"));
  if (payload.test) return res.sendStatus(204);

  for (const txn of payload.transactions) {
    const key = `${txn.ref}@${txn.time}@${txn.direction}`;
    if (seen.has(key)) continue;
    // Other kinds are sent too, like sent, paid, withdrawn and settlement_in.
    if (txn.direction === "received") console.log("received", txn.ref, txn.amount);
    seen.add(key);
  }
  res.sendStatus(200);
});

app.listen(3000);
```

## Python (Flask)

```python
import hashlib, hmac, os, time
from flask import Flask, request, abort

SECRET = os.environ["PESACAST_SECRET"].encode()
seen = set()  # use a database table with a unique key, see below
app = Flask(__name__)

@app.post("/hook")
def hook():
    timestamp = request.headers.get("X-PesaCast-Timestamp", "")
    signature = request.headers.get("X-PesaCast-Signature", "")
    body = request.get_data()  # raw bytes

    mac = hmac.new(SECRET, timestamp.encode() + b"." + body, hashlib.sha256).hexdigest()
    if not hmac.compare_digest(signature, "v1=" + mac):
        abort(401)
    if abs(time.time() - float(timestamp or 0)) > 300:
        abort(401)

    payload = request.get_json()
    if payload.get("test"):
        return "", 204

    for txn in payload["transactions"]:
        key = (txn["ref"], txn["time"], txn["direction"])
        if key in seen:
            continue
        # Other kinds are sent too, like sent, paid, withdrawn and settlement_in.
        if txn["direction"] == "received":
            print("received", txn["ref"], txn["amount"])
        seen.add(key)
    return "", 200
```

## Notes

- **These two forget everything when they stop.** For real use, save the payment and mark the order as paid in one database transaction, and answer `500` if it fails. Then nothing is lost or counted twice. The [server's guide](server/integrate.md#what-to-do-with-it) has examples that do this, and they work for the phone's requests too.
- **Desktop apps up to 0.10 with auto-push on also send the phone's test**, as a payment of 500 with the `ref` `TEST001XYZ` from `Test Sender`. Ignore it. The PesaCast server does.
- Your URL **must be HTTPS** with a certificate the phone trusts. For a receiver on your own network, put a TLS-terminating reverse proxy or tunnel in front; Android cannot allow plain HTTP for just a LAN.
- The bearer token and the signature are independent; use either or both. The signature is the stronger option because the secret is never sent.
- Keep the signing secret out of logs and source control. Rotate it by changing it in the app and on your receiver, then sending a test.

## Trying it before you build a receiver

`scripts/webhook-test-server.mjs` is a dependency-free receiver for testing the phone. It checks the token and signature you give it, ignores test pings, flags duplicates, and lets you change its answer while it runs by typing a status code (`500`, `429`, `401`, `400`, `302`), `slow` or `ok`.

```bash
node scripts/webhook-test-server.mjs --port 3919 --token mytoken --secret mysecret
```

The phone needs an **HTTPS** URL, so expose it with a tunnel:

```bash
ngrok http 3919
# or
cloudflared tunnel --url http://localhost:3919
```

Put `https://<tunnel-host>/hook` as the address of a server in the app's **Destinations** tab, under **Add a destination**, enter the same token and secret, and press **Save and send test**. Sending is on once the test succeeds.

Troubleshooting:

- **HTTP 403 on the test.** The request reached something that is not the test server. Check the port (`curl -i` the tunnel URL; a healthy test server answers `401` when a token is set). A tunnel to a port used by another dev server returns that server's own error page, which the app shows after the status code.
- **HTTP 401.** The token or secret in the app differs from the server's `--token` or `--secret`.
- **"The URL must start with https://".** Use the tunnel's `https://` address, not `http://localhost`.
- A quick tunnel is reachable by anyone who has its address while it runs. Use test data and stop the tunnel afterwards.
