# PesaCast server

The self-hosted server: receives payments from phones, stores them and passes them on. Why it exists: [ADR-0018](../docs/adr/0018-self-hosted-server.md). What is planned: [docs/plans/server-build.md](../docs/plans/server-build.md).

**In progress.** It receives payments, stores each one once and shows them to the owner. Passing them on to other phones, computers and systems comes next.

**An SMS is not proof of payment.** See [docs/webhooks.md](../docs/webhooks.md#sms-is-not-proof-of-payment).

## Run it with Docker

You need:

- A computer that is always on, with [Docker](https://docs.docker.com/get-started/get-docker/) and Git.
- A domain name that points to it. Ports 80 and 443 must be open to the internet, and no other web server may be using them.
- PesaCast 0.10.0 or newer on the phone that gets the M-PESA messages. [How to install it](../docs/phone-setup.md).

```bash
git clone https://github.com/davidamunga/pesacast.git
cd pesacast/server/deploy
cp .env.example .env     # then set PESACAST_DOMAIN in it
docker compose up -d --build
```

For Postgres instead of SQLite, also set `POSTGRES_PASSWORD`, and add both files to every command: `docker compose -f compose.yaml -f compose.postgres.yaml up -d --build`.

If the page does not open at `https://` and your domain, run `docker compose logs caddy`. It says why there is no certificate: most often the domain does not point to this computer yet, or a port is closed.

Then connect your first phone:

1. Run `docker compose logs server` and open the setup link in it. Make your account and name your business.
2. Press **Add number**, and enter a name and the M-PESA number or till. The page then shows an address, an access token and a signing secret. It is easiest to do this on the phone itself, so that you can copy them.
3. On the phone that gets that number's M-PESA messages, open PesaCast, then **Destinations > Your server**, enter the three and press **Save and send test**. If the phone is still showing its setup steps, press **Add your server** there instead.

The page says when the phone is connected. The next payment shows on **Payments**.

A number can also be added on the server, which prints the same three:

```bash
docker compose exec server pesacast-server number add --business "Mama Njeri Stores" --name "Till A" --phone 0712345678
```

- **Never put a redirect or a login page in front of `/in/`.** The phone deletes a payment that is redirected.
- **Back up `secret.key` apart from the database.** It is in the `data` volume. Without it, every phone has to be connected again.
- **Removing the `data` volume deletes every payment.**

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
| `PESACAST_PUBLIC_URL` | | Where phones reach it, like `https://pay.example.co.ke` |
| `PESACAST_DATA_DIR` | `data`, or `/data` in Docker | Database, key and lock. A local disk, not a network share |
| `PESACAST_DATABASE_URL` | SQLite in the data folder | `postgres://…` |
| `PESACAST_SECRET_KEY_FILE` | `secret.key` in the data folder | Made at first start |
| `PESACAST_TRUSTED_PROXIES` | | Addresses or ranges of proxies that are not on this computer, like `172.16.0.0/12`. Set in the Compose file |

Messages are kept as they came for 30 days, to look into problems. Payments are kept.

## Work on it

```bash
pnpm --filter pesacast-server dev             # run it on 127.0.0.1:8080, data in server/data/
pnpm --filter pesacast-server test            # SQLite only
pnpm --filter pesacast-server test:postgres   # SQLite and a temporary Postgres; needs initdb
pnpm --filter pesacast-server lint
pnpm --filter pesacast-server build           # server/bin/pesacast-server, with the pages in it

pnpm --filter pesacast-server dev:ui          # the pages on localhost:5173, updated as you edit; run dev too
pnpm --filter pesacast-server build:ui        # what the Go build puts in the binary
pnpm --filter pesacast-server test:ui         # the pages in a real browser; run build:ui first
pnpm --filter pesacast-server lint:ui
pnpm --filter pesacast-server types           # after a change to the OpenAPI file
```

Needs Go 1.21 or newer, which downloads the exact version in `go.mod` by itself, and Node 24. The browser tests need `pnpm --filter pesacast-server exec playwright install chromium` once. Set `PICTURES` to a folder to keep a picture of every screen.

| Folder | What |
|---|---|
| `cmd/pesacast-server/` | Commands: `serve`, `number add`, `setup-link`, `reset-owner`, `health`, `version` |
| `internal/ingest/` | `/in/`, where payments arrive. See [ADR-0020](../docs/adr/0020-server-trust-boundary.md) |
| `internal/payment/` | Reads what the apps send |
| `internal/store/` | All SQL, for SQLite and Postgres. See [ADR-0019](../docs/adr/0019-server-storage.md) |
| `internal/auth/` | Passwords, and slowing down guesses. See [ADR-0021](../docs/adr/0021-server-sign-in.md) |
| `internal/secret/` | Encrypts what must be read back |
| `internal/config/` | Settings from the environment |
| `internal/logs/` | The only way to write a log line |
| `internal/api/` | Where every request enters, and the admin's `/api`. Described in [pesacast-server.yaml](../docs/openapi/pesacast-server.yaml) |
| `ui/` | The admin's pages: React, built into the binary by `ui.go`. Only `src/components/ui/` may use ui-sdk, which is beta |
| `deploy/` | Dockerfile and Compose files |
