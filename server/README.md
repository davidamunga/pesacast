# PesaCast server

The self-hosted server: receives payments from phones, stores them and passes them on. Why it exists: [ADR-0018](../docs/adr/0018-self-hosted-server.md). What is planned: [docs/plans/server-build.md](../docs/plans/server-build.md).

**In progress.** It receives payments and stores each one once. There is nothing to look at them with yet: the admin pages come next.

**An SMS is not proof of payment.** See [docs/webhooks.md](../docs/webhooks.md#sms-is-not-proof-of-payment).

## Run it with Docker

You need a computer that is always on, and a domain name that points to it, with ports 80 and 443 open.

```bash
cd server/deploy
cp .env.example .env     # then set PESACAST_DOMAIN in it
docker compose up -d --build
```

For Postgres instead of SQLite, also set `POSTGRES_PASSWORD`, and add both files to every command: `docker compose -f compose.yaml -f compose.postgres.yaml up -d --build`.

Then add a number:

```bash
docker compose exec server pesacast-server number add --business "Mama Njeri Stores" --name "Till A" --phone 0712345678
```

It prints an address, an access token and a signing secret. On the phone that gets that number's M-PESA messages, open PesaCast, then **Destinations > Your server**, enter the three and press **Save and send test**.

- **Never put a redirect or a login page in front of `/in/`.** The phone deletes a payment that is redirected.
- **Back up `secret.key` apart from the database.** It is in the `data` volume. Without it, every phone has to be connected again.
- **Removing the `data` volume deletes every payment.**

## Settings

| Variable | Default | |
|---|---|---|
| `PESACAST_LISTEN` | `127.0.0.1:8080`, or `:8080` in Docker | It speaks plain HTTP. Put a proxy that adds HTTPS in front |
| `PESACAST_PUBLIC_URL` | | Where phones reach it, like `https://pay.example.co.ke` |
| `PESACAST_DATA_DIR` | `data`, or `/data` in Docker | Database, key and lock. A local disk, not a network share |
| `PESACAST_DATABASE_URL` | SQLite in the data folder | `postgres://…` |
| `PESACAST_SECRET_KEY_FILE` | `secret.key` in the data folder | Made at first start |

Messages are kept as they came for 30 days, to look into problems. Payments are kept.

## Work on it

```bash
pnpm --filter pesacast-server dev             # run it on 127.0.0.1:8080, data in server/data/
pnpm --filter pesacast-server test            # SQLite only
pnpm --filter pesacast-server test:postgres   # SQLite and a temporary Postgres; needs initdb
pnpm --filter pesacast-server lint
pnpm --filter pesacast-server build           # server/bin/pesacast-server
```

Needs Go 1.21 or newer, which downloads the exact version in `go.mod` by itself.

| Folder | What |
|---|---|
| `cmd/pesacast-server/` | Commands: `serve`, `number add`, `health`, `version` |
| `internal/ingest/` | `/in/`, where payments arrive. See [ADR-0020](../docs/adr/0020-server-trust-boundary.md) |
| `internal/payment/` | Reads what the apps send |
| `internal/store/` | All SQL, for SQLite and Postgres. See [ADR-0019](../docs/adr/0019-server-storage.md) |
| `internal/secret/` | Encrypts what must be read back |
| `internal/config/` | Settings from the environment |
| `internal/logs/` | The only way to write a log line |
| `internal/api/` | Where every request enters |
| `deploy/` | Dockerfile and Compose files |
