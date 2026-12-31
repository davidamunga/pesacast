---
title: Look after your server
search: Back up and update a PesaCast server
description: How to back up, restore, update, share, move and remove your own PesaCast server.
intro: Copy the backups, update now and then, and let others in.
---

Run these in the folder with your `compose.yaml`: `cd ~/pesacast`.

## Back it up

The server makes a backup every night and keeps 7, on its own disk. If the disk breaks, they are gone too, so copy them often. Open **Settings** and press **Download**, or run:

```bash
docker compose exec server pesacast-server backup &&
  docker compose cp server:/data/backups .
```

Also copy the key, once, and keep it apart from the backups. Without it, every phone has to be connected again:

```bash
docker compose cp server:/data/secret.key .
```

## Put a backup back

With the name of a backup that the server still has:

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

What was there is moved aside, not deleted. [What else changes](https://github.com/davidamunga/pesacast/blob/main/server/README.md#back-up-and-restore)

## Update it

**Settings** says when a newer version is out. This gets it ([what changed](https://github.com/davidamunga/pesacast/blob/main/server/CHANGELOG.md)):

```bash
curl -fsSLO https://pesacast.com/compose.yaml
docker compose pull
docker compose up -d --wait
```

Phones keep their payments while the server is off. If an update changes the database, the server makes a backup first.

**To go back,** add the version that worked to `.env`, like `PESACAST_VERSION=0.3.1`, and [restore](#put-a-backup-back) the backup from before the update.

## Let other people in

Open **Settings**, then **Staff**, and press **Invite**. Choose a role, and which businesses and numbers they see. You get a link to send them, which works once and ends after 24 hours. They choose their own password.

| Role | What they can do |
|---|---|
| **Owner** | Everything, also staff and settings |
| **Manager** | Everything Finance sees, and change numbers and phones |
| **Finance** | See payments, totals, money out and balances, and export them |
| **Viewer** | See payments that came in over the last 7 days, without totals |

Changes count at once. If you **remove** someone who connected a phone, they still know its secret details. **Staff** lists those phones until you connect each one again.

On a computer or phone that several people use, tick **This is a shared device** when you sign in. It signs you out after 12 hours.

## See who did what

**Settings**, then **Activity log**, shows sign-ins, wrong passwords, changes to staff, numbers, keys, webhooks and settings, exports, and downloads of backups. It has no customer names or amounts. If you see a sign-in that was not you, change your password under your name: that signs out every other device.

Nobody can edit or delete entries in PesaCast. Someone who controls the server itself still can.

## Change the address

Change `PESACAST_DOMAIN` in `.env` with `nano .env`, and run `docker compose up -d --wait`. Every phone needs the new address.

## Remove it

```bash
docker compose down
```

This keeps your payments. `docker compose up -d` brings them back.

**`docker compose down -v` deletes every payment, the backups and the key.** Copy them first.
