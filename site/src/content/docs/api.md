---
title: Ask with the API
search: Look up M-PESA payments with an API
description: Look up an M-PESA code, list payments, and catch up on anything your software missed, with a read-only key.
intro: Ask your PesaCast server for a payment, or for everything you missed. A key can only read.
---

## Make a key

On your PesaCast server, open **Integrations** and press **Add key**. Choose which numbers it may see. The key starts with `pck_` and is shown once.

```bash
export SERVER=https://pay.example.co.ke
export KEY=pck_...
curl -H "Authorization: Bearer $KEY" "$SERVER/v1/payments?limit=2"
```

**Keep the key on your server.** A web page can't use it, on purpose: everyone who opens the page could read it.

## Check a customer's code

```bash
curl -H "Authorization: Bearer $KEY" \
  "$SERVER/v1/payments?direction=received&ref=TLT9AB12CD"
```

An empty list means that no message has arrived yet, not that the customer didn't pay. If there is a payment, also check the amount, and that you haven't used this code before.

> **A message isn't proof of payment.** It can be faked. Let a person check before anything is released, or [take payments with Daraja](/docs/daraja) instead.

## Catch up on what you missed

A webhook tells you about a payment within seconds. Ask the API once a day as well, to be sure that nothing is missing.

Each payment has a `seq` that is higher than the last one. Remember the `next` you got, and ask for what came after it. Start with `0`:

```python title="catch_up.py"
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

- Use `after`, not `from`, to find what is new. A payment can arrive late, with an old `time` and a new `seq`, because a phone was off.
- There can be gaps in `seq`: payments that the key may not see.
- `409` with `after_too_high` means that the server was put back to an older backup. Start again from `0`. Your unique key skips what you already have.

## Never count one twice

The server sends a payment again when it isn't sure that you got it. Make `ref`, `time` and `direction` together a unique key in your database. Don't use `ref` alone: when one of your numbers pays another, both sides have the same `ref`.

**Save the payment and credit the order in one database transaction.** If your program stops in between, both are undone, and the payment comes again.

A second `received` payment with a `ref` that you already have, but another time or amount, is suspicious. M-PESA uses a code once. Let a person look at it.
