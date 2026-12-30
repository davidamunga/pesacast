# pesacast-server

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
