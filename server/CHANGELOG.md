# pesacast-server

## 0.1.1

### Patch Changes

- 8e0b287: The server finishes or stops a backup before it closes its database, and starts one only once it is really running.

## 0.1.0

### Minor Changes

- 2d46b1c: The first version of the PesaCast server, which you run yourself. It receives payments from your phones, stores each one once and shows them live in a browser. It backs itself up every night. Webhooks send each payment to your own software, signed and tried again if it is off, and a read-only API lets a script look payments up. It comes as a Docker image, and works on a rented server or, through Cloudflare Tunnel, on a computer in the shop.
