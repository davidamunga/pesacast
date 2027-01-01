# PesaCast server

The self-hosted server: receives payments from phones, stores them and passes them on. Why it exists: [ADR-0018](../docs/adr/0018-self-hosted-server.md). What is planned: [docs/plans/server-build.md](../docs/plans/server-build.md).

**In progress.** It receives payments, stores each one once, shows them to the people the owner lets in, and gives them to other software. Passing them on to staff phones and computers comes next.

- **[Set it up](../docs/server/setup.md)** on a shop computer or a rented server, and update it.
- **[Connect your software](../docs/server/integrate.md)** with webhooks and the API.

**An SMS is not proof of payment.** See [docs/webhooks.md](../docs/webhooks.md#sms-is-not-proof-of-payment).

## Run it with Docker

Follow the [setup guide](https://pesacast.com/docs/server). It runs the server, and Caddy for HTTPS. To build the image from this repository instead:

```bash
cd server/deploy
echo "PESACAST_DOMAIN=pay.example.co.ke" > .env
docker compose -f compose.yaml -f compose.source.yaml up -d --build
```

A number can also be added on the server, which prints what its phone needs:

```bash
docker compose exec server pesacast-server number add --business "Mama Njeri Stores" --name "Till A" --phone 0712345678
```

## Check where it was built

GitHub builds the image from the public code, and signs a proof of that. To check it, with [`gh`](https://cli.github.com):

```bash
gh attestation verify -R davidamunga/pesacast \
  oci://ghcr.io/davidamunga/pesacast-server:VERSION
```

The same image is on Docker Hub, as `damunga/pesacast`. Check that one with `oci://docker.io/damunga/pesacast:VERSION`.

## Back up and restore

Every night at 3 AM the server copies its database into the `backups` folder of its data. Each copy is one SQLite file, also with Postgres, and can be restored into either. It keeps one for each of the last 7 days that has one. A computer that was off at 3 AM makes it when it is on again. **Settings** shows them, and downloads one after you give your password. On the server:

```bash
docker compose exec server pesacast-server backup      # make one now, and say where it is
docker compose cp server:/data/backups .               # copy them all out
docker compose cp server:/data/secret.key .            # the key: once, and keep it apart from the backups
```

- **Copy them to another computer.** Backups on the same disk do not help when that disk breaks.
- **A backup holds every payment**, with names and amounts, but not the key.
- **Without `secret.key` you keep your payments**, but every phone has to be connected again.

To restore, stop the server, put a backup in place, and start it again:

```bash
docker compose stop server
docker compose run --rm server restore pesacast-2026-12-29-0300.db   # one that the server keeps
docker compose start server
```

On a new computer, follow the [setup guide](../docs/server/setup.md) first. Then put the backup and `secret.key` in the folder with `compose.yaml`, and use this as the second command:

```bash
docker compose run --rm --user 0 -v "$PWD:/from:ro" server restore /from/pesacast-2026-12-29-0300.db --key /from/secret.key
```

If the key is lost, use `--new-key` in place of `--key /from/secret.key`. Webhooks then need a new signing secret too.

- The restored server needs the same domain, or every phone needs the new address.
- What was there before moves to a `before-restore-…` folder in the data, or with Postgres to a schema named `before_restore_…`. **Payments that came after the backup are only there.** The phones do not send them again.
- Webhooks are paused, so that old payments are not sent again without you knowing. Look at each one and start it.
- Email and SMS are paused too. Send a test of each to start it. Without the key, set them up again.
- Every alert is off. Turn on the ones you want.
- API keys are removed, because one that you removed after the backup would work again. Make new ones.
- With your own Postgres, the user in `PESACAST_DATABASE_URL` must be allowed to make schemas. If you restore with its own tools instead, none of the above happens by itself: pause the webhooks, and check the keys, sessions and phones. A script that has read further than the backup gets the error `after_too_high`, and starts again from 0.
- Everyone has to sign in again. A phone that was replaced after the backup is connected again, so replace it once more.

## Getting in

As long as there is no owner, the server prints a link for setting up PesaCast each time it starts (`docker compose logs server`). Whoever opens it becomes the owner. The pages need HTTPS, except on the server's own computer. These work while the server runs:

```bash
docker compose exec server pesacast-server setup-link    # a new setup link
docker compose exec server pesacast-server reset-owner   # a link that sets a new password for the owner
```

Each link works once, within 24 hours, and a new one replaces the last. See [ADR-0021](../docs/adr/0021-server-sign-in.md).

## Settings

| Variable | Default | |
|---|---|---|
| `PESACAST_LISTEN` | `127.0.0.1:8080`, or `:8080` in Docker | It speaks plain HTTP. Put a proxy that adds HTTPS in front |
| `PESACAST_PUBLIC_URL` | The one entered in **Settings** | Where phones reach it, like `https://pay.example.co.ke`. The Compose file sets it from `PESACAST_DOMAIN` |
| `PESACAST_DATA_DIR` | `data`, or `/data` in Docker | Database, key and lock. A local disk, not a network share |
| `PESACAST_DATABASE_URL` | SQLite in the data folder | `postgres://…` |
| `PESACAST_SECRET_KEY_FILE` | `secret.key` in the data folder | Made at first start |
| `PESACAST_TRUSTED_PROXIES` | | Addresses or ranges of proxies that are not on this computer, like `172.16.0.0/12`. Set in the Compose file |
| `PESACAST_HTTPS` | `false` | `true` also serves the public address on ports 443 and 80, with a certificate from Let's Encrypt that it renews. Not with a proxy in front, and not with the Compose file, which has Caddy |
| `PESACAST_ACME_DIRECTORY` | Let's Encrypt | Another place to get that certificate, for tests |
| `PESACAST_ALLOW_PRIVATE_WEBHOOKS` | `false` | `true` lets webhooks go to this computer and its network, like a till system in the shop |

Messages are kept as they came for 30 days, to look into problems. Payments are kept.

## Work on it

```bash
pnpm --filter pesacast-server dev             # run it on 127.0.0.1:8080, data in server/data/
pnpm --filter pesacast-server test            # SQLite only
pnpm --filter pesacast-server test:postgres   # SQLite and a temporary Postgres; needs initdb
pnpm --filter pesacast-server test:docker     # the setup guide in Docker, with SQLite, Postgres and Caddy
pnpm --filter pesacast-server lint
pnpm --filter pesacast-server build           # server/bin/pesacast-server, with the pages in it

pnpm --filter pesacast-server dev:ui          # the pages on localhost:5173, updated as you edit; run dev too
pnpm --filter pesacast-server build:ui        # what the Go build puts in the binary
pnpm --filter pesacast-server test:ui         # the pages in a real browser; run build:ui first
pnpm --filter pesacast-server lint:ui
pnpm --filter pesacast-server types           # after a change to the OpenAPI file
```

Needs Go 1.21 or newer, which downloads the exact version in `go.mod` by itself, and Node 24. The browser tests need `pnpm --filter pesacast-server exec playwright install chromium firefox webkit` once. `webkit` is the engine of Safari. For Chromium only, `playwright install --only-shell chromium` and `test:ui:quick` are enough. For one other browser, add `--project firefox`, `safari` or `iphone` to `test:ui`. Set `PICTURES` to a folder to keep a picture of every screen.

| Folder | What |
|---|---|
| `cmd/pesacast-server/` | Commands: `serve`, `number add`, `setup-link`, `reset-owner`, `backup`, `restore`, `health`, `version` |
| `internal/ingest/` | `/in/`, where payments arrive. See [ADR-0020](../docs/adr/0020-server-trust-boundary.md) |
| `internal/payment/` | Reads what the apps send |
| `internal/store/` | All SQL, for SQLite and Postgres. See [ADR-0019](../docs/adr/0019-server-storage.md) |
| `internal/deliver/` | Sends payments to webhooks. See [ADR-0023](../docs/adr/0023-server-webhooks-and-api.md) |
| `internal/alerts/` | Decides which payments fit an alert, and sends its messages. See [ADR-0050](../docs/adr/0050-payment-alerts.md) |
| `internal/message/` | Sends email and SMS through the owner's provider. See [ADR-0047](../docs/adr/0047-email-and-sms-adapters.md) |
| `internal/auth/` | Passwords, and slowing down guesses. See [ADR-0021](../docs/adr/0021-server-sign-in.md) |
| `internal/secret/` | Encrypts what must be read back |
| `internal/config/` | Settings from the environment |
| `internal/updates/` | Asks GitHub for a newer version. See [ADR-0033](../docs/adr/0033-server-checks-for-updates.md) |
| `internal/logs/` | The only way to write a log line |
| `internal/api/` | Where every request enters, the admin's `/api`, and `/v1` for other people's scripts. Described in [pesacast-server.yaml](../docs/openapi/pesacast-server.yaml) |
| `ui/` | The admin's pages: React, built into the binary by `ui.go`. Only `src/components/ui/` may use ui-sdk, which is beta |
| `deploy/` | Dockerfile, and the Compose files that people install with: `compose.yaml`, and `compose.tunnel.yaml` and `compose.proxy.yaml` to put on top |
