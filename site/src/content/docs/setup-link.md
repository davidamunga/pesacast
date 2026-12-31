---
title: Setup link
search: Connect a phone to your software with one tap
description: Give people a pesacast.com link or QR code that connects their phone to your software. Nobody types an address, a token or a secret.
intro: One tap connects a phone to your software. Nobody types an address or a token.
---

You show a link or a QR code in your software. On the phone that gets the M-PESA messages, it opens PesaCast, which shows your address and asks. After **Connect**, every new payment on that phone is posted to you, as in [Straight from the phone](/docs/from-the-phone).

A [PesaCast server](/docs/server) does all this for you: press **Add number** and scan the code. Build it yourself only if phones send payments straight to your software.

The phone needs a version of PesaCast that knows these links. An older one shows the page at pesacast.com instead, so [update the app](/docs/phone#update-it) first.

## 1. Make a link

Make one for each phone, and only for someone who has signed in to your software:

```http title="Setup link, on one line"
https://pesacast.com/connect
  #to=https://shop.example.com/pesacast/connect
  &code=K7QF2M9DX4TRB8WN3HPC
```

- `to` is your own address, which the phone will ask. It must start with `https://`, and can be up to 500 characters long.
- `code` is random: 20 to 200 letters, digits, `-` and `_`. Let it work once, and only for about 10 minutes.

Encode both like a form, as in the example below. Everything comes after the `#`, so a browser never sends it to pesacast.com.

## 2. Answer the phone

After the person presses **Connect**, the phone sends you the code:

```http title="Request"
POST /pesacast/connect HTTP/1.1
Content-Type: application/json

{
  "code": "K7QF2M9DX4TRB8WN3HPC",
  "claim": "9f2c4a7e1b6d4c0f8a3e5d7b2c1f6a90"
}
```

Check the code, then answer with what this phone should use:

```http title="Answer"
HTTP/1.1 200 OK
Content-Type: application/json

{
  "address": "https://shop.example.com/pesacast",
  "token": "a new token, only for this phone",
  "secret": "a new secret, only for this phone"
}
```

- `address` is where payments go. It must have the **same host and port** as `to`, because that is what the person agreed to.
- `token` comes with every payment as `Authorization: Bearer ...`, and `secret` signs it. Each can be up to 512 characters long. Use both.
- `claim` is a random text that the phone made for this link. If the same `code` comes again with the same `claim`, give the same answer: the phone lost the first one. Refuse any other `claim`.

The phone then sends a [signed test](/docs/webhook#receive-it) to `address`. It saves your address and switches it on only if you accept that test.

| You answer | The phone |
|---|---|
| `200` with the three values | Sends the test. |
| `410`, or another `4xx` | Says that the link no longer works, and to ask you for a new one. |
| `408` `425` `429` `5xx`, or nothing within 10 seconds | Lets the person try again, with the same `code` and `claim`. |
| A redirect | Doesn't follow it. |

## Example

This makes links and answers the phone. It keeps phones in a small file, so swap in your own database.

```js title="connect.mjs"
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

When a payment arrives, find the phone by its token, then check the signature with the secret of that phone.

## Keep it safe

- **Never put a token or a secret in the link.** Links stay in chats, screenshots and browser histories. A code that was used is worth nothing.
- **Give each phone its own token and secret,** and accept each code once.
- **Show which phones are connected,** and let people remove one. If someone else used the link first, that is where it shows.
- **Say in your software which address the phone will show,** so that people know what to expect. Don't send links to people who didn't ask for one: the app tells them to cancel.

## Try it

The test server can make a link too. It needs [the code](https://github.com/davidamunga/pesacast) and Node. Open a tunnel first, because the phone needs an `https` address:

```bash
cloudflared tunnel --url http://localhost:3919
```

Then give the tunnel's address to the test server, in a second terminal:

```bash
node scripts/webhook-test-server.mjs --port 3919 \
  --site https://your-tunnel.trycloudflare.com
```

It prints a link. Open it on the phone, or on a computer to get a QR code. While it runs, anyone who has the link can use it, so use a test phone, and stop it afterwards.
