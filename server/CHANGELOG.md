# pesacast-server

## 0.9.1

### Patch Changes

- eb9d5dc: Shorter, plainer wording in the desktop app, the Android app and the server's pages. The steps for connecting a phone by Bluetooth or Wi-Fi now match the screens. Desktop notifications no longer show your balance, so that customers can't read it.

## 0.9.0

### Minor Changes

- b7798e5: Get an SMS or email when a payment arrives. Open **Alerts**, choose when, such as a large payment, one after closing time or money that went out, and who gets a message. Before you save, you see what the alert would have sent in the last 30 days. Each alert has its own daily limit of SMS. A long SMS now counts as the 2 or more that your provider charges for, also towards the daily limit of all SMS.

### Patch Changes

- 0a4e01b: Webhooks with a long queue, such as after your system was away for a while, catch up with less work for the server.

## 0.8.0

### Minor Changes

- 83a8cc3: Connect your own email and SMS provider in Settings. With email set up, PesaCast can email the link when you invite someone. SMS sends only tests for now, with a limit for each day. Details are saved only after a test works, and passwords and keys are never shown again.

## 0.7.0

### Minor Changes

- a7a9d2b: See when a phone goes offline, can't read M-PESA messages or has a low battery. Payments and Numbers say so, since when payments may be missing, and what to do. This needs the PesaCast app that comes with this version, or a newer one.

### Patch Changes

- fcc8d6e: The image is also on Docker Hub, as `damunga/pesacast`. It is the same one as in GitHub's registry, so there is nothing to change on a server that runs.

## 0.6.0

### Minor Changes

- 3ae5108: Connect a phone by scanning a QR code. The code works once, for 10 minutes. You can still enter the address, token and secret by hand. The phone needs the PesaCast app that comes with this version, or a newer one.

## 0.5.0

### Minor Changes

- 3fcbf17: Settings has an activity log. It shows who signed in, wrong passwords, who changed a number, key, webhook or setting and what a key or webhook can see, and who exported payments or downloaded a backup. It starts with this version, and has no customer names or amounts. The server makes a backup before this update, because it adds a table.
- f68289d: Invite the people you work with. In Settings, Staff makes a link that works once, for an owner, a manager, finance or a viewer, and only for the businesses and numbers you choose. A viewer sees the payments that came in over the last 7 days, without totals. You can change what someone sees, make them a new password link, sign them out or remove them, and it counts at once. After you remove someone, the Staff page shows which phones they connected, until you connect each one again. On a shared device, a sign-in can now end after 12 hours, or another time that an owner chooses. Owners also choose how long everyone else stays signed in, from 1 to 90 days.
- 7d15635: Sign in with more than a password. Under your name you can turn on two-step sign-in, which asks for a code from an authenticator app and gives you 10 recovery codes, or add a passkey and sign in with your fingerprint, face or screen lock. Passkeys need your server's own web address, so they do not work on an IP address. An owner can require one of the two from owners and managers in Settings, Staff, and can reset it for someone who lost their phone. `reset-owner` also turns it off for the owner. The server makes a backup before this update, because it adds tables.

## 0.4.0

### Minor Changes

- 2bdbd21: Payments to a till are kept apart from those to your own M-PESA, each with its own total. A webhook or API key can be for one of the two. You can list only what moved, like deposits and settlements, and choose one account for the list and the charts together. The export uses the same words as the pages. The API and webhooks have a new field, `account`. Update the server before the phone app.

## 0.3.0

### Minor Changes

- 022b6e2: Settings has an Appearance part. Choose light, dark or automatic, and give each business its own logo and color.
- 022b6e2: Docker is now the only way to install the server, and it takes five short lines. Payments are in SQLite, or in [your own Postgres](https://pesacast.com/docs/server-database). Files from 0.2 in Docker keep working, and [the new one is simpler](https://github.com/davidamunga/pesacast/blob/main/docs/server/from-0.2.md#update-from-version-02-in-docker). **If you installed with apt, dnf or the script, you get no more updates until you [move to Docker](https://github.com/davidamunga/pesacast/blob/main/docs/server/from-0.2.md#move-from-the-package).**
- 022b6e2: Postgres is backed up every night too. A backup can be restored into Postgres or SQLite, so you can [move from one to the other](https://pesacast.com/docs/server-database#change-the-database).
- 022b6e2: **Settings** says when a newer version is out. The server asks GitHub every 6 hours, and you can check at once or turn it off.

## 0.2.1

### Patch Changes

- 3556800: The `pesacast` command and the installer say `sudo` in their hints only to people who use it. A small Debian does not have it.

## 0.2.0

### Minor Changes

- e5a1d1e: Install the server from a `.deb` or `.rpm` package that you can check first, or with one script. It runs as a Linux service with its own HTTPS certificate, or with Docker, and fits in beside nginx or Caddy. The new `pesacast` command shows the status, updates and goes back if the new version does not start, backs up, restores, resets and removes it.

  The page for adding a number now links to the Android app.

## 0.1.1

### Patch Changes

- 8e0b287: The server finishes or stops a backup before it closes its database, and starts one only once it is really running.

## 0.1.0

### Minor Changes

- 2d46b1c: The first version of the PesaCast server, which you run yourself. It receives payments from your phones, stores each one once and shows them live in a browser. It backs itself up every night. Webhooks send each payment to your own software, signed and tried again if it is off, and a read-only API lets a script look payments up. It comes as a Docker image, and works on a rented server or, through Cloudflare Tunnel, on a computer in the shop.
