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

Open **Settings**, then **Staff**, and press **Invite**. Choose a role, and which businesses and numbers they see. You get a link to send them, which works once and ends after 24 hours. They choose their own password. If you [set up email](#send-email-and-sms), PesaCast can email the link.

| Role | What they can do |
|---|---|
| **Owner** | Everything, also staff and settings |
| **Manager** | Everything Finance sees, and change numbers and phones |
| **Finance** | See payments, totals, money out and balances, and export them |
| **Viewer** | See payments that came in over the last 7 days, without totals |

Changes count at once. If you **remove** someone who connected a phone, they still know its secret details. **Staff** lists those phones until you connect each one again.

On a computer or phone that several people use, tick **This is a shared device** when you sign in. It signs you out after 12 hours. An owner can choose another time, and how long everyone else stays signed in, in **Settings**, **Staff**, **How long sign-ins last**.

## Send email and SMS

You use your own provider, and it bills you. Open **Settings**, then **Set up** beside **Email** or **SMS**. PesaCast sends a test, and saves the details only if your provider accepts it.

**Email** sends staff invites and [alerts](#get-alerts-about-payments). Search your provider's help pages for "SMTP". They give a mail server, a port, a username and a password. Some providers want an app password in place of your usual one.

**SMS** sends [alerts](#get-alerts-about-payments). It works with providers that take messages over the web:

1. Find "send SMS" in your provider's guide for developers.
2. Copy its address, your key, and the example of what to send.
3. In the example, put `{to}`, `{text}` and `{sender}` where the number, message and sender name go.

```json
{
  "phone": "{to}",
  "message": "{text}",
  "sender": "{sender}"
}
```

If your provider signs you in another way, takes a form, or writes numbers differently, open **More options**. If the test fails, compare **See what your server sent** with the guide.

At most 50 SMS go out in a day, so that a mistake can't use up your credit. A long message counts as 2 or more. Change that under **Daily limit**.

After you put a backup back, both wait until you send a test.

## Get alerts about payments

An alert sends an SMS or email when a payment fits what you choose. Only owners can see and change alerts. First [set up email or SMS](#send-email-and-sms).

1. Open **Alerts** and choose how to start, such as **Large payment** or **Payment after closing time**.
2. Under **When**, choose whether money comes in or goes out. Press **Add a condition** to look only at one of your numbers, an amount, a name or a time of day. A payment has to fit all of them.
3. Under **Then send**, choose who gets a message. You can send up to 5.
4. Look at **What it would have done**, which tries the alert on your payments of the last 30 days.
5. Press **Save and turn on**. For someone new, PesaCast asks for your password, because they will see names and amounts.
6. Press **Send a test**, and ask them if it arrived.

Open an alert to see which payments fit in the last 30 days, and which messages were sent. "Sent" means that your provider took the message, not that it arrived.

- **Limits:** an alert sends at most 20 SMS a day, unless you change that. All alerts together can send 200 emails a day, and as many SMS as your **Daily limit** allows.
- **Late payments:** if a payment reaches your server more than an hour late, such as after the phone was offline, nothing is sent.
- **Stopping:** turn an alert off to stop it for a while. Payments that arrive while it is off send nothing, also later.
- **Someone left:** remove them under **Who can get alerts**. They then get no more messages from any alert of that business.

A message isn't proof of payment, and anyone can write one that looks the same. For large amounts, check your M-PESA or till balance.

## Ask for more than a password

Press your name at the top. There you can add one of these, or both:

- **Two-step sign-in** asks for a code from an app on your phone, such as Google Authenticator. You also get 10 recovery codes. Keep them away from that phone.
- **A passkey** signs you in with your fingerprint, face or screen lock, without a password or a code. It needs your server's own web address, like `https://pay.example.co.ke`, and does not work on an IP address.

To require one of them from every owner and manager, open **Settings**, then **Staff**, and press **Turn on** under **Safer sign-in**. People who have neither set it up the next time they open PesaCast.

If someone loses their phone and their codes, open **Staff**, press their name, and press **Reset**. First make sure that it is really them asking.

## See who did what

**Settings**, then **Activity log**, shows sign-ins, wrong passwords and codes, changes to how people sign in, changes to staff, numbers, keys, webhooks and settings, exports, and downloads of backups. It has no customer names or amounts. If you see a sign-in that was not you, change your password under your name: that signs out every other device.

Nobody can edit or delete entries in PesaCast. Someone who controls the server itself still can.

## Change the address

Change `PESACAST_DOMAIN` in `.env` with `nano .env`, and run `docker compose up -d --wait`. Every phone needs the new address. Passkeys stop working, so people sign in with their password and add a new one.

## Remove it

```bash
docker compose down
```

This keeps your payments. `docker compose up -d` brings them back.

**`docker compose down -v` deletes every payment, the backups and the key.** Copy them first.
