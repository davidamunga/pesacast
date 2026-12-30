---
title: Get payments by webhook
search: M-PESA webhook for your own software
description: Get each M-PESA payment as a signed request from your PesaCast server. How to check it in Node, Python and PHP, and what your answer does.
intro: Your PesaCast server sends each payment to your software as it arrives. It is signed, so you know it came from your server.
---

> **A message isn't proof of payment.** It can be faked, late or missing. Let a person check your M-PESA balance or statement before you release goods or credit an account. To do that automatically, [take payments with Daraja](/docs/daraja) instead.
>
> **Not every message is read.** Payments to a phone number and to a till are. Payments to a paybill don't arrive. A customer's payment that was reversed still says `received`.

## What you need

- A running [PesaCast server](/docs/server). You can also [try it without a phone](/docs/try-it).
- An address on the internet that takes `POST`. Private addresses are refused.
- For the examples: Node 22.13 or newer, Python with Flask, or PHP.

No server? The phone can [send payments straight to your address](/docs/from-the-phone), in nearly the same format.

## Add the webhook

On your PesaCast server, open **Integrations** and press **Add webhook**. Enter your address and choose which numbers it gets, and if it is for your till, your M-PESA or both. By default it gets only money coming in, without balances.

The page shows a **signing secret** once. Put it in your software, then press **Send a test and start**. Payments that arrive before that are kept for you.

## What you get

One payment at a time, as a `POST` request:

```http title="Request"
POST /pesacast HTTP/1.1
Content-Type: application/json
Idempotency-Key: TLT9AB12CD@2026-12-29T14:30:00+03:00@received
X-PesaCast-Timestamp: 1798543801
X-PesaCast-Signature: v1=5257a869e7ec...

{
  "schema_version": 1,
  "source": "android",
  "device_id": "5b0f6c1e-6a9a-4f4f-9e0e-2c5d7c0a9d11",
  "exported_at": "2026-12-29T11:30:01.204Z",
  "count": 1,
  "business": { "id": "biz_...", "name": "Baraka Hardware" },
  "transactions": [
    {
      "id": "pay_...",
      "seq": 42,
      "number": {
        "id": "num_...", "name": "Shop phone", "phone": "0712345678"
      },
      "type": "mpesa_txn",
      "direction": "received",
      "account": "mpesa",
      "amount": 1500.00,
      "currency": "KES",
      "from": "JANE DOE",
      "ref": "TLT9AB12CD",
      "time": "2026-12-29T14:30:00+03:00"
    }
  ]
}
```

`direction` can be `received`, `sent`, `paid`, `withdrawn`, `airtime`, `fuliza`, `deposited`, `reversed`, `settlement_in` or `settlement_out`. Always check it: only `received` is money for you.

`account` is `till` or `mpesa`. Don't add the two up: money that you take out of your till arrives in your M-PESA as `received`.

New fields can be added at any time, so ignore the ones you don't know.

## Receive it

1. Check the signature on the raw body, before you read it as JSON.
2. Refuse a timestamp that is more than 5 minutes off.
3. If `test` is `true`, answer `204` and store nothing.
4. Save the payment and match it to its order in one database transaction. Use a unique key on `ref`, `time` and `direction`.
5. Answer `200` within 10 seconds. If anything failed, answer `500` and it is sent again.

These examples do all five. They store payments in a small file, so swap in your own database.

```js title="server.mjs" tab="Node"
import { createHmac, timingSafeEqual } from "node:crypto";
import { createServer } from "node:http";
import { DatabaseSync } from "node:sqlite";

const SECRET = process.env.PESACAST_SECRET;
const db = new DatabaseSync("payments.db");
db.exec(`CREATE TABLE IF NOT EXISTS payments
  (ref, time, direction, amount, payer, UNIQUE (ref, time, direction))`);
const add = db.prepare("INSERT OR IGNORE INTO payments VALUES (?, ?, ?, ?, ?)");

function real(headers, body) {
  const time = headers["x-pesacast-timestamp"] ?? "";
  const given = Buffer.from(headers["x-pesacast-signature"] ?? "");
  const hmac = createHmac("sha256", SECRET).update(`${time}.`).update(body);
  const right = Buffer.from("v1=" + hmac.digest("hex"));
  return given.length === right.length
    && timingSafeEqual(given, right)
    && Math.abs(Date.now() / 1000 - Number(time)) < 300;
}

function save(transactions) {
  db.exec("BEGIN IMMEDIATE");
  try {
    for (const t of transactions) {
      const isNew =
        add.run(t.ref, t.time, t.direction, t.amount, t.from).changes === 1;
      if (isNew && t.direction === "received") {
        // Mark the order as paid here, in this same database.
        console.log(`${t.from} paid ${t.amount} (${t.ref})`);
      }
    }
    db.exec("COMMIT");
  } catch (e) {
    db.exec("ROLLBACK");
    throw e;
  }
}

createServer(async (req, res) => {
  try {
    const parts = [];
    for await (const part of req) parts.push(part);
    const body = Buffer.concat(parts);
    if (!real(req.headers, body)) return res.writeHead(401).end();

    const event = JSON.parse(body);
    if (event.test) return res.writeHead(204).end();
    save(event.transactions);
    res.writeHead(200).end();
  } catch (e) {
    console.error(e);
    res.writeHead(500).end(); // it is sent again
  }
}).listen(3000);
```

```python title="app.py" tab="Python"
import hashlib, hmac, os, sqlite3, time
from flask import Flask, request

SECRET = os.environ["PESACAST_SECRET"].encode()
app = Flask(__name__)

def db():
    c = sqlite3.connect("payments.db")
    c.execute("""CREATE TABLE IF NOT EXISTS payments
        (ref, time, direction, amount, payer, UNIQUE (ref, time, direction))""")
    return c

def real(headers, body):
    stamp = headers.get("X-PesaCast-Timestamp", "")
    signed = stamp.encode() + b"." + body
    right = "v1=" + hmac.new(SECRET, signed, hashlib.sha256).hexdigest()
    given = headers.get("X-PesaCast-Signature", "")
    return (hmac.compare_digest(given.encode(), right.encode())
            and abs(time.time() - int(stamp)) < 300)

@app.post("/pesacast")
def pesacast():
    if not real(request.headers, request.get_data()):
        return "", 401
    event = request.get_json()
    if event.get("test"):
        return "", 204
    # One transaction: if anything fails, nothing is saved and it is sent again.
    with db() as c:
        for t in event["transactions"]:
            new = c.execute("INSERT OR IGNORE INTO payments VALUES (?,?,?,?,?)",
                            (t["ref"], t["time"], t["direction"],
                             t["amount"], t["from"])).rowcount
            if new and t["direction"] == "received":
                # Mark the order as paid here, with the same connection.
                print(f"{t['from']} paid {t['amount']} ({t['ref']})")
    return "", 200
```

```php title="pesacast.php" tab="PHP"
<?php
// The answer until everything is saved: PHP can answer 200 after an error.
http_response_code(500);
$secret = getenv('PESACAST_SECRET');
$body = file_get_contents('php://input');
$time = $_SERVER['HTTP_X_PESACAST_TIMESTAMP'] ?? '';
$right = 'v1=' . hash_hmac('sha256', $time . '.' . $body, $secret);

$given = $_SERVER['HTTP_X_PESACAST_SIGNATURE'] ?? '';
if (!hash_equals($right, $given) || abs(time() - (int) $time) > 300) {
    http_response_code(401);
    exit;
}

$event = json_decode($body, true);
if (!empty($event['test'])) {
    http_response_code(204);
    exit;
}

$db = new PDO('sqlite:' . __DIR__ . '/payments.db');
$db->exec('CREATE TABLE IF NOT EXISTS payments
    (ref, time, direction, amount, payer, UNIQUE (ref, time, direction))');
$add = $db->prepare('INSERT OR IGNORE INTO payments VALUES (?, ?, ?, ?, ?)');
// If anything fails, nothing is saved, the answer is 500, and it is sent again.
$db->beginTransaction();
foreach ($event['transactions'] as $t) {
    $add->execute([
        $t['ref'], $t['time'], $t['direction'], $t['amount'], $t['from'],
    ]);
    if ($add->rowCount() === 1 && $t['direction'] === 'received') {
        // Mark the order as paid here, with the same $db.
        error_log("{$t['from']} paid {$t['amount']} ({$t['ref']})");
    }
}
$db->commit();
http_response_code(200);
```

Do slow work, like sending an email, after that. Save that it still has to be done, and let a separate job do it.

## Response codes and retries

| You answer | The server |
|---|---|
| `2xx` | Is done with this payment. |
| `404` `405` `408` `410` `425` `429` `5xx`, a redirect, or nothing within 10 seconds | Tries again after 5 seconds, then up to every 15 minutes. Later payments wait, so the order stays the same. **After 24 hours and at least 20 tries, the webhook pauses.** |
| `401` `403` | Pauses the webhook at once. |
| Any other `4xx` | Marks this payment as refused and sends the next one. You can send it again yourself. |

A paused webhook keeps its payments until someone presses start. Nobody is emailed. The pause shows on **Payments** and on the webhook's page, so look there now and then.

A payment that is waiting is dropped if you change the webhook so that it no longer gets it. The [API](/docs/api) still has it.
