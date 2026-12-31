---
title: Try it without a phone
search: Send test M-PESA payments without a phone
description: Run a PesaCast server on your own computer with Docker and send it an invented payment.
intro: Run a server on your own computer, and play the part of the phone. You need Docker.
---

## Start a server

```bash
docker run -d --name pesacast-try -p 127.0.0.1:8080:8080 \
  -e PESACAST_ALLOW_PRIVATE_WEBHOOKS=true \
  ghcr.io/davidamunga/pesacast-server:latest
docker logs pesacast-try
```

Open the setup link from the log, make an account, and add a number named `Shop phone`. The page shows an address and an access token.

Docker Hub has the same image, as [`damunga/pesacast`](https://hub.docker.com/r/damunga/pesacast).

## Send a payment

Fill in the two, and send a payment as the phone would:

```bash
export ADDRESS="http://localhost:8080/in/..."   # the address of the number
export TOKEN="..."                              # its access token

NOW=$(date -u +%Y-%m-%dT%H:%M:%SZ)
curl -i "$ADDRESS" -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" -d '{
  "schema_version": 1, "source": "android", "device_id": "try",
  "exported_at": "'$NOW'", "count": 1,
  "transactions": [{
    "type": "mpesa_txn", "direction": "received",
    "amount": 1500, "currency": "KES", "from": "JANE DOE",
    "ref": "TRY'$(date +%s)'", "time": "'$NOW'", "balance": 9000
  }]}'
```

It answers `200`, and the payment shows on **Payments**. Each time you run it, there is a new one.

## Send it on to your program

Add a [webhook](/docs/webhook) with the address `http://host.docker.internal:3000/pesacast`. That reaches port 3000 on your own computer.

Plain `http` works only because of `PESACAST_ALLOW_PRIVATE_WEBHOOKS`, and only to private addresses. A real server refuses both.
