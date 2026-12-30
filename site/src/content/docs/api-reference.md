---
title: API reference
search: M-PESA payments API reference
description: Every path, parameter, field and error of the read-only /v1 API of a PesaCast server.
intro: Every path, parameter, field and error. New here? Start with the guide, Ask with the API.
---

## Basics

Send the key with every request, as `Authorization: Bearer pck_...`. Answers are JSON.

Things can be added to `/v1`, so ignore what you don't know. Nothing in it is renamed or removed, and nothing changes its meaning. Don't build on `/api`: it belongs to the server's own pages and can change at any time.

For machines, all of it is in an [OpenAPI file](https://github.com/davidamunga/pesacast/blob/main/docs/openapi/pesacast-server.yaml).

## Paths

| Path | Gives |
|---|---|
| `GET /v1/payments` | Payments, newest first |
| `GET /v1/payments/{id}` | One payment |
| `GET /v1/numbers` | The numbers that the key may see |

## Parameters of /v1/payments

| Name | What it does |
|---|---|
| `ref` | Only this M-PESA code, like the one a customer reads out. |
| `number` | Only this number, by its `id`. |
| `direction` | Only this kind, like `received`. |
| `from` | From this time on: a day in Kenya like `2026-12-29`, or a time like `2026-12-29T14:00:00+03:00`. |
| `to` | Before this time. A day given here is not included. |
| `limit` | How many at most, from 1 to 100. Without it, 25. |
| `before` | The next page. Give it `next` from the last answer, as long as `more` is `true`. |
| `after` | Only payments with a higher `seq`, oldest first. Start with `0`. Not together with `before`. |

A misspelled parameter is refused with `400`, so that a filter is never skipped without you knowing.

## A list of payments

```json title="Answer"
{
  "payments": [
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
  ],
  "next": 42,
  "more": false
}
```

| Field | What it is |
|---|---|
| `direction` | `received`, `sent`, `paid`, `withdrawn`, `airtime`, `fuliza`, `deposited`, `reversed`, `settlement_in` or `settlement_out`, or a new one. Only `received` is money for you. |
| `account` | `till` or `mpesa`, or a new one. Add `?account=till` to get only one. |
| `amount` | In shillings. |
| `from` | Who paid, or who you paid. |
| `ref` | The M-PESA code that the customer sees too. |
| `balance`, `transaction_cost` | Only when the message had them, and the key may see them. |
| `seq` | Goes up with every payment that the server gets. |

## Errors

```json title="Answer"
{ "code": "no_key", "message": "..." }
```

Use the `code`. The message can change.

| Status | Means |
|---|---|
| `400` | A parameter is wrong or misspelled. |
| `401` | The key is missing, wrong or removed. |
| `404` | There is no such payment, or the key may not see it. |
| `409` | `after_too_high`: the server was put back to an older backup. Start again from `0`. |
| `429` | Too many requests. `Retry-After` says how many seconds to wait. |
| `503` | The server can't answer now. Try again later. |

A key can make 2 requests a second, and up to 120 at once after a quiet time.
