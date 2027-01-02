---
title: Look after your server
search: Back up and update a PesaCast server
description: How to back up, restore, update, move and remove your own PesaCast server.
intro: Copy the backups, and update now and then.
---

Run these in the folder with your `compose.yaml`: `cd ~/pesacast`.

## Back it up

The server makes a backup every night and keeps 7, on its own disk. Copy them often, in case the disk breaks. Open **Settings** and press **Download**, or run:

```bash
docker compose exec server pesacast-server backup &&
  docker compose cp server:/data/backups .
```

Copy the key once, and keep it apart from the backups. Without it, you must connect every phone again after a restore:

```bash
docker compose cp server:/data/secret.key .
```

<a id="put-a-backup-back"></a>

## Restore a backup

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

What was there is moved aside, not deleted. Email and SMS are paused until you send a test. [What else changes](https://github.com/davidamunga/pesacast/blob/main/server/README.md#back-up-and-restore)

## Update it

**Settings** says when a newer version is out. This gets it ([what changed](https://github.com/davidamunga/pesacast/blob/main/server/CHANGELOG.md)):

```bash
curl -fsSLO https://pesacast.com/compose.yaml
docker compose pull
docker compose up -d --wait
```

Phones keep their payments while the server is off. If an update changes the database, the server makes a backup first.

**To go back,** add the version that worked to `.env`, like `PESACAST_VERSION=0.3.1`, and [restore](#restore-a-backup) the backup from before the update.

## Change the address

Change `PESACAST_DOMAIN` in `.env` with `nano .env`, and run `docker compose up -d --wait`. Then:

- Connect every phone again, with the new address.
- Sign in with your password and add a new passkey. The old ones stop working.

## Remove it

```bash
docker compose down
```

This keeps your payments. `docker compose up -d` brings them back.

> **`docker compose down -v` deletes every payment, the backups and the key.** Copy them first.

<a id="let-other-people-in"></a><a id="ask-for-more-than-a-password"></a><a id="see-who-did-what"></a><a id="send-email-and-sms"></a><a id="get-alerts-about-payments"></a>

## More

- [Invite staff, and make sign-in safer](/docs/server-staff)
- [Send email, SMS and alerts](/docs/server-alerts)
