# pesacast-server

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
