---
title: Straight from the phone
search: Post M-PESA payments from an Android phone
description: Let the PesaCast phone app post each M-PESA payment to your own https address, signed, without a PesaCast server.
intro: The phone app can post each payment to an address of yours, with no PesaCast server in between.
---

> **A message isn't proof of payment.** It can be faked, late or missing. Let a person check your M-PESA balance or statement before you release goods or credit an account. To do that automatically, [take payments with Daraja](/docs/daraja) instead.
>
> **Not every message is read.** Payments to a phone number and to a till are. Payments to a paybill don't arrive. A customer's payment that was reversed still says `received`.

## Or use a server

This is the shortest way for one phone. A [PesaCast server](/docs/server) also keeps the payments, takes several phones, and has an [API](/docs/api) to find what you missed. The request is nearly the same, so you can change later.

## Turn it on

1. On the phone, open **Destinations**. Under **Add a destination**, tap **Your server**, or **Another server** if you have one already.
2. Enter your address. It must start with `https://`.
3. Enter a **signing secret**, a long random text that your software knows too. You can also set an **access token**, which is sent as `Authorization: Bearer ...`.
4. Press **Save and send test**. Sending is on once your address accepts the test.

You can add up to 5 addresses, for example your till system and a PesaCast server. Each gets every payment, and one that is down doesn't hold up the others.

With a [setup link](/docs/setup-link), nobody types any of this: they tap a link in your software. For one phone, you can also send these [from a computer](https://github.com/davidamunga/pesacast/blob/main/docs/phone-setup.md).

## What you get

```http title="Request"
POST /pesacast HTTP/1.1
Content-Type: application/json
Idempotency-Key: TLT9AB12CD@2026-12-29T14:30:00+03:00
X-PesaCast-Device-Id: 5b0f6c1e-6a9a-4f4f-9e0e-2c5d7c0a9d11
X-PesaCast-Timestamp: 1798543801
X-PesaCast-Signature: v1=5257a869e7ec...

{
  "schema_version": 1,
  "source": "android",
  "device_id": "5b0f6c1e-6a9a-4f4f-9e0e-2c5d7c0a9d11",
  "exported_at": "2026-12-29T11:30:01.204Z",
  "count": 1,
  "transactions": [
    {
      "type": "mpesa_txn",
      "direction": "received",
      "amount": 1500.00,
      "currency": "KES",
      "from": "JANE DOE",
      "ref": "TLT9AB12CD",
      "time": "2026-12-29T14:30:00+03:00",
      "balance": 9000.00
    }
  ]
}
```

It differs from a [server's request](/docs/webhook#what-you-get) in three ways:

- **Everything is sent**, also money going out, and the balance. Count only `"direction": "received"`.
- There is no `business`, `number`, `id` or `seq`. `device_id` says which phone it was.
- `Idempotency-Key` has a direction in it only for a till. Use `ref`, `time` and `direction` from the payment as your unique key.

The [code examples](/docs/webhook#receive-it) for the server's webhook work here too.

## What your answer does

| You answer | The phone |
|---|---|
| `2xx` | Is done with this payment. |
| `404` `405` `408` `410` `425` `429` `5xx`, a redirect, or nothing within 10 seconds | Tries again after 5 seconds, then longer each time, up to 15 minutes. Later payments wait. |
| `401` `403` | Stops, and keeps the payments until someone fixes the settings. |
| Any other `4xx` | **Gives up on this payment** and shows the error. You can send it again on the phone. |

So never answer `400` for a problem on your side. Answer `500`. The phone keeps up to 1,000 payments for 90 days, so look at the `time` of a payment: it can arrive late.

Older versions of the app also give up after a redirect or a `404`, and keep 500 payments for 7 days. Update the app on your phones.

## Try it

A small test server checks the token and the signature, and prints what the phone sends. It needs [the code](https://github.com/davidamunga/pesacast) and Node:

```bash
node scripts/webhook-test-server.mjs --port 3919 \
  --token mytoken --secret mysecret
```

The phone needs an `https` address, so open a tunnel in a second terminal:

```bash
cloudflared tunnel --url http://localhost:3919
```

On the phone, enter the tunnel's address with `/hook` at the end, and the same token and secret. While it runs, anyone who has the address can reach it, so use test data and stop it afterwards.
