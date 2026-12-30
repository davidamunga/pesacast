---
title: Look after your server
search: Back up and update a PesaCast server
description: How to back up, restore, update, move and remove your own PesaCast server.
intro: Copy the backups, and update now and then. These are the commands for that.
---

Run the commands in the folder with your `compose.yaml`. If you followed the guide, that is `cd ~/pesacast`.

## Back it up

Every night at 3 AM the server backs up its database, and keeps the last 7. They are on the same disk, so they don't help when that disk breaks. Copy them often: a payment that came after your last copy is lost with the disk.

**The easy way:** open **Settings** and press **Download**. Then copy the key that belongs to the backups, once:

```bash
docker compose cp server:/data/secret.key .
```

**Keep the key on another computer, apart from the backups.** Without it you keep your payments, but every phone and webhook has to be connected again.

To make a backup now, and copy all of them out of Docker:

```bash
docker compose exec server pesacast-server backup &&
  docker compose cp server:/data/backups .
```

A backup is one file, the same with Postgres and with SQLite.

## Put a backup back

Stop the server, restore, and start it again. This uses a backup that the server still has:

```bash
docker compose stop server
docker compose run --rm server restore pesacast-2026-12-29-0300.db &&
  docker compose up -d --wait
```

**On a new server,** do the first three lines of [step 2](/docs/server#2-install-it). Put your backup and `secret.key` in the folder, and run:

```bash
docker compose run --rm --user 0 -v "$PWD:/from:ro" server \
  restore /from/pesacast-2026-12-29-0300.db --key /from/secret.key &&
  docker compose up -d --wait
```

What was there before is moved aside, not deleted. [What else changes](https://github.com/davidamunga/pesacast/blob/main/server/README.md#back-up-and-restore) when you restore.

## Update it

This gets the latest fixes, for PesaCast and what runs beside it:

```bash
docker compose pull
docker compose up -d --wait
```

Phones keep their payments during the few seconds that the server is off, and send them after it. If an update changes the database, the server makes a backup first.

**For a bigger version,** like from 0.3 to 0.4, first read [what changed](https://github.com/davidamunga/pesacast/blob/main/server/CHANGELOG.md). Then get the new file, and run the two commands above:

```bash tab="With the included Postgres"
curl -fsSLO https://pesacast.com/compose.yaml
```

```bash tab="With your own Postgres, or SQLite"
curl -fsSL https://pesacast.com/compose.small.yaml -o compose.yaml
```

**To go back,** add the exact version that worked to `.env`, like `PESACAST_VERSION=0.3.1`, and [restore](#put-a-backup-back) the backup from before the update. Take the line out again to get fixes. **Settings** shows which version runs, at the bottom.

## All commands

| Command | What it does |
|---|---|
| `docker compose ps` | Shows what runs |
| `docker compose logs -f server` | Shows what the server says |
| `docker compose restart server` | Starts it again |
| `docker compose exec server pesacast-server setup-link` | Prints a new link to make the first account |
| `docker compose exec server pesacast-server reset-owner` | Prints a link that sets a new password for the owner |

**To move to another address,** change `PESACAST_DOMAIN` in `.env` with `nano .env`, and run `docker compose up -d --wait`. Every phone needs the new address.

## Remove it

```bash
docker compose down
```

This keeps your payments. `docker compose up -d` brings them back.

**`docker compose down -v` deletes every payment, the backups and the key.** Copy them first.
