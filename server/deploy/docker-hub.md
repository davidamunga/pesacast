# PesaCast server

See the M-PESA payments that arrive on your phone, on a server of your own. The [PesaCast app](https://pesacast.com/docs/phone) for Android reads the messages and sends each payment here. You see them in the browser, and can pass them on to your own software.

> A message is not proof of payment. For large amounts, check your M-PESA or till balance.

## Try it

```bash
docker run -d --name pesacast-try -p 127.0.0.1:8080:8080 damunga/pesacast
docker logs pesacast-try
```

Open the setup link from the log.

## Use it for a shop

Phones need HTTPS, and your payments need a place that stays. [The guide](https://pesacast.com/docs/server) sets up both with one Compose file.

## Tags

- `latest`: the newest release
- `0.7`, for example: every fix of 0.7
- `0.7.0`, for example: always the same image

For amd64 and arm64. The same images are at `ghcr.io/davidamunga/pesacast-server`.

## Check where it was built

```bash
gh attestation verify -R davidamunga/pesacast oci://docker.io/damunga/pesacast:latest
```

[Code](https://github.com/davidamunga/pesacast) · [Docs](https://pesacast.com/docs) · [Security](https://pesacast.com/security) · MIT license
