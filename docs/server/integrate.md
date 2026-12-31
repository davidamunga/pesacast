# Connect your software to PesaCast

For developers. Your PesaCast server can give M-PESA payments to a website, a till system or a script, in two ways:

| | Webhook | API |
|---|---|---|
| How | The server calls you for each payment, within seconds | You ask the server |
| Use it to | Act when money arrives | Look up a payment, fill in what you missed, make a report |
| You need | An address on the internet that takes `POST` | A key |

Most systems use both: a webhook for speed, and the API once a day to be sure that nothing is missing.

> **An SMS is not proof of payment.** A message can be faked, late or missing. Let a person check the M-PESA balance or statement before you hand over goods or credit an account. To do that automatically, take payments with Safaricom's Daraja API instead: PesaCast only reads messages. [More](../webhooks.md#sms-is-not-proof-of-payment).

> **Not every message is read yet.** Payments to a phone's own M-PESA number and to a Buy Goods till are. Payments to a paybill are not, so they do not arrive. A customer's payment that was reversed stays `received`. The phone app counts what it could not read.

1. [Try it without a phone](#try-it-without-a-phone)
2. [Get payments by webhook](#get-payments-by-webhook)
3. [Ask for payments with the API](#ask-for-payments-with-the-api)
4. [Never miss one, never count one twice](#never-miss-one-never-count-one-twice)
5. [Before you go live](#before-you-go-live)
6. [Without a server: a setup link of your own](#without-a-server-a-setup-link-of-your-own)

Everything is also described for machines: [the API](../openapi/pesacast-server.yaml) (paths under `/v1`), [the webhook you build](../openapi/pesacast-webhook.yaml) and [its body](../webhook-payload.schema.json).

## Try it without a phone

This runs a server on your own computer. You need Docker.

```bash
docker run -d --name pesacast-try -p 127.0.0.1:8080:8080 -e PESACAST_ALLOW_PRIVATE_WEBHOOKS=true ghcr.io/davidamunga/pesacast-server:latest
docker logs pesacast-try
```

Open the setup link from the log, make an account, and add a number named `Till A`. The page shows an address and an access token. Now play the part of the phone:

```bash
export ADDRESS="http://localhost:8080/in/..."   # the address of the number
export TOKEN="..."                              # its access token

NOW=$(date -u +%Y-%m-%dT%H:%M:%SZ)
curl -i "$ADDRESS" -H "Authorization: Bearer $TOKEN" -H "Content-Type: application/json" -d '{
  "schema_version": 1, "source": "android", "device_id": "try", "exported_at": "'$NOW'", "count": 1,
  "transactions": [{"type": "mpesa_txn", "direction": "received", "amount": 1500, "currency": "KES",
    "from": "JANE DOE", "ref": "TRY'$(date +%s)'", "time": "'$NOW'", "balance": 9000}]}'
```

It answers `200`, and the payment shows on **Payments**. Each time you run it, there is a new one.

A webhook to a program on your own computer has the address `http://host.docker.internal:3000/pesacast`. Plain `http` works only because of `PESACAST_ALLOW_PRIVATE_WEBHOOKS`, and only to private addresses.

## Get payments by webhook

An owner opens **Integrations > Add webhook**, enters your address, and chooses which numbers it gets, and whether it also gets other money movements (sent, paid, withdrawn, deposited, reversed and settled) and balances. By default it gets only money coming in, without balances. The page then shows a **signing secret**, once. Put it in your software, then press **Send a test and start**. Payments that arrive before that are kept for you.

The server sends one payment at a time:

```http
POST /pesacast HTTP/1.1
Content-Type: application/json
Idempotency-Key: TLT9AB12CD@2026-12-29T14:30:00+03:00@received
X-PesaCast-Timestamp: 1798543801
X-PesaCast-Signature: v1=5257a869e7ec...
```

```json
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
      "number": { "id": "num_...", "name": "Till A", "phone": "0712345678" },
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

- `direction` is `received`, `sent`, `paid`, `withdrawn`, `airtime`, `fuliza`, `deposited`, `reversed`, `settlement_in` or `settlement_out`. **Always check it.** Only `received` is money for you. The last four are your own money that moved.
- `account` is `till` or `mpesa`. Do not add the two up: money that you take out of your till arrives in your M-PESA as `received`. When you make a webhook or key, you can choose one of them.
- `amount` is in shillings. `balance` and `transaction_cost` are there only when known and allowed.
- `ref` is the M-PESA code that the customer sees too.
- New fields can be added at any time. Ignore the ones you do not know.

### What to do with it

1. Check the signature **on the raw body**, before you read it as JSON.
2. Refuse a timestamp that is more than 5 minutes off.
3. If `test` is `true`, answer `204` and store nothing.
4. Save each transaction, with a unique key on `ref`, `time` and `direction`. If it is new, mark the order as paid **in the same database transaction**. Then a crash halfway undoes both, and the server sends the payment again.
5. Answer `200` within 10 seconds. If anything failed, answer `500`.
6. Do slow work, like sending an email, after that. It cannot be undone, so save that it still has to be done, and let a separate job do it.

These examples do the first five. They store in a small file; use your own database.

<details>
<summary><strong>Node</strong> 22.13 or newer (no packages needed)</summary>

```js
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

</details>

<details>
<summary><strong>Python</strong> (Flask)</summary>

```python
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

</details>

<details>
<summary><strong>PHP</strong></summary>

```php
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

</details>

A fuller one, with tests: [examples/webhook-receiver](../../examples/webhook-receiver/README.md).

### What your answer does

| You answer | The server |
|---|---|
| `2xx` | Is done with this payment |
| `404`, `405`, `408`, `410`, `425`, `429`, `5xx`, a redirect, or nothing within 10 seconds | Tries again after 5 seconds, then longer each time, up to 15 minutes. Later payments wait, so the order stays the same. After 24 hours, and at least 20 tries, it pauses the webhook |
| `401`, `403` | Pauses the webhook and keeps the payments. Someone must press start |
| Other `4xx` | Marks this payment as refused and goes on with the next. An owner can send it again |

A payment that is waiting is dropped if an owner changes the webhook so that it no longer gets it. The API still has it.

So never answer `400` for a problem on your side. A pause is shown on **Payments** and on the webhook's page. Nobody is emailed.

## Ask for payments with the API

An owner opens **Integrations > Add key** and chooses what it may see. The key starts with `pck_` and is shown once. A key can only read.

```bash
export SERVER=https://pay.example.co.ke
export KEY=pck_...
curl -H "Authorization: Bearer $KEY" "$SERVER/v1/payments?limit=2"
```

```json
{ "payments": [ { "id": "pay_...", "seq": 42, "ref": "TLT9AB12CD", "...": "..." } ], "next": 41, "more": true }
```

Each payment has the same fields as in a webhook.

| Path | Gives |
|---|---|
| `GET /v1/payments` | Payments, newest first |
| `GET /v1/payments/{id}` | One payment |
| `GET /v1/numbers` | The numbers that the key may see |

| Parameter of `/v1/payments` | |
|---|---|
| `ref` | One M-PESA code, like the one a customer reads out |
| `number` | The `id` of a number |
| `direction` | `received`, `sent`, … |
| `from`, `to` | A day in Kenya like `2026-12-29`, or a time like `2026-12-29T14:00:00+03:00`. `to` itself is not included |
| `limit` | 1 to 100. Without it, 25 |
| `before` | The next page: give it `next` from the last answer, as long as `more` is `true` |
| `after` | Oldest first, from after this `seq`. See [below](#never-miss-one-never-count-one-twice) |

- **A misspelled parameter is refused with `400`**, so that a filter is never skipped without you knowing.
- **The same `ref` can come back twice**: once for each side, when one of the business's numbers pays another. Check `direction` and `number`.
- A key can make 2 requests a second, and up to 120 at once after a quiet time. `429` says in `Retry-After` how many seconds to wait.
- Errors look like `{"code": "no_key", "message": "..."}`. Use the `code`; the message can change.
- **Keep the key on your server.** A web page cannot use it, on purpose: everyone who opens the page could read it.

**Check a code that a customer gives you:**

```bash
curl -H "Authorization: Bearer $KEY" "$SERVER/v1/payments?direction=received&ref=TLT9AB12CD"
```

An empty list means that no message has arrived yet, not that the customer did not pay. Also check the amount, and that you have not used this code before.

## Never miss one, never count one twice

**Twice:** the server sends a payment again when it is not sure that you got it. Make `ref`, `time` and `direction` a unique key in your database, or use `Idempotency-Key`, which is the three together. Do not use `ref` alone.

**The save and the credit belong together.** Crediting an order after the payment was saved loses the credit if your program stops in between, because the payment is then no longer new. Crediting before can do it twice. One database transaction for both does neither.

**A second `received` payment with a `ref` you already have** is suspicious, for example with another time or amount: M-PESA uses a code once. Do not credit it by itself. Let a person look.

If a phone also sends payments straight to you, its `Idempotency-Key` has a direction in it only for a till. The three fields are the same from both, so use those.

**Missing:** each payment has a `seq` that is higher than the last one. Remember the `next` you got, and ask for what came after it. Start with `0`:

```python
import json, os, time, urllib.error, urllib.request

def after(seq):
    r = urllib.request.Request(
        f"{os.environ['SERVER']}/v1/payments?limit=100&after={seq}",
        headers={"Authorization": "Bearer " + os.environ["KEY"]})
    with urllib.request.urlopen(r, timeout=30) as answer:
        return json.load(answer)

seq = int(open("seq.txt").read()) if os.path.exists("seq.txt") else 0
while True:
    page = after(seq)
    for p in page["payments"]:
        # Save it here, with the same unique key.
        print(p["seq"], p["ref"], p["direction"], p["amount"])
    seq = page["next"]
    with open("seq.txt", "w") as f:  # only after they are saved
        f.write(str(seq))
    if not page["more"]:
        break
```

Run it every few minutes in place of a webhook, or once a day next to one. There can be gaps in `seq`: payments that the key may not see.

**`409` with `after_too_high`** means that the server was put back to an older backup. Start again from `0`: your unique key skips what you already have.

A payment can arrive late, with an old `time` and a new `seq`, because a phone was off. So use `after`, not `from`, to find what is new.

## Before you go live

- [ ] The webhook checks the signature, and answers `401` to a request without one
- [ ] The same request sent twice gives one payment
- [ ] If your program is stopped halfway, the order is credited once when the payment comes again
- [ ] `sent` and `paid` are not counted as money received
- [ ] The amount is checked, not only the code
- [ ] The secret and the key are not in your code, your logs or a web page
- [ ] You catch up with the API after your own server was off
- [ ] Someone looks at PesaCast's **Payments** page now and then, because it is where a pause shows

## Without a server: a setup link of your own

Your PesaCast server connects phones by QR code. If phones send payments [straight to your software](../webhooks.md) instead, you can make such links yourself, so that nobody types an address or a token. [The guide](https://pesacast.com/docs/setup-link) explains the link and the answer. This makes links and answers the phone:

<details>
<summary><strong>Node</strong></summary>

```js
import { randomBytes } from "node:crypto";
import { createServer } from "node:http";
import { DatabaseSync } from "node:sqlite";

const SITE = "https://shop.example.com"; // your own
const db = new DatabaseSync("phones.db");
db.exec(`CREATE TABLE IF NOT EXISTS phones
  (code UNIQUE, ends, claim, token UNIQUE, secret)`);
const add = db.prepare("INSERT INTO phones VALUES (?, ?, NULL, ?, ?)");
// The first claim gets the code. Only the same claim can ask again.
const use = db.prepare(`UPDATE phones SET claim = :claim
  WHERE code = :code AND ends > :now AND (claim IS NULL OR claim = :claim)
  RETURNING token, secret`);

// Call this for someone who has signed in. Show it as a QR code or a button.
export function setupLink() {
  const random = () => randomBytes(24).toString("base64url");
  const code = random();
  add.run(code, Date.now() + 10 * 60_000, random(), random());
  const link = new URLSearchParams({ to: `${SITE}/pesacast/connect`, code });
  return `https://pesacast.com/connect#${link}`;
}

createServer(async (req, res) => {
  try {
    if (req.method !== "POST" || req.url !== "/pesacast/connect")
      return res.writeHead(404).end();
    let body = "";
    for await (const part of req) {
      body += part;
      if (body.length > 4096) return res.writeHead(413).end();
    }
    const { code, claim } = JSON.parse(body);
    if (typeof code !== "string" || typeof claim !== "string" || !claim)
      return res.writeHead(400).end();
    const phone = use.get({ code, claim, now: Date.now() });
    if (!phone) return res.writeHead(410).end(); // used, or too old

    res.writeHead(200, {
      "Content-Type": "application/json",
      "Cache-Control": "no-store",
    });
    res.end(JSON.stringify({ address: `${SITE}/pesacast`, ...phone }));
  } catch (e) {
    console.error(e.message);
    res.writeHead(e instanceof SyntaxError ? 400 : 500).end();
  }
}).listen(3000);
```

</details>
