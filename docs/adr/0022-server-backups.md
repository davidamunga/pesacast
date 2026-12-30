# ADR-0022: Back up the server to its own disk every night, without the key

- **Status:** Accepted. [ADR-0032](0032-docker-and-postgres-first.md) replaces point 7: Postgres is backed up too
- **Date:** 2026-12-29

## Context

A phone deletes a payment once the server has stored it, so the server can hold the only copy. Its database is a file that changes all the time, and copying that file by hand while it is in use can give a broken copy. The people who run it are shop owners and developers, and the server cannot send email. [ADR-0019](0019-server-storage.md) encrypts the phones' signing secrets with a key file outside the database.

## Decision

1. **The server backs up SQLite by itself**, at 3 AM in Kenya, with SQLite's own `VACUUM INTO`, while payments keep arriving. It checks each copy before it counts. If 3 AM was missed, it is made as soon as the server runs again.
2. **One backup for each day, the last 7**, in `backups` in the data folder. No backup is made when it could fill the disk, because then payments could not be stored.
3. **The key is never in a backup, and the admin does not serve it.** Settings says how to copy it, and why.
4. **Downloading needs an owner and their password** from the last 10 minutes. The password is sent first and the file is asked for after it, so no secret is in an address.
5. **Restore is a command, with the server stopped.** It prepares and checks everything in a folder of its own, then swaps. What was there is moved aside and never deleted. Sessions and one-time links in the backup are dropped.
6. **A lost key does not mean lost payments.** `--new-key` makes a new key and disconnects every phone.
7. **Postgres is left to its own tools.** The server says so instead of looking backed up.

## Alternatives considered

- **Restore in the web admin.** It would replace the database under a running server, and give a stolen session the power to replace all data.
- **Put the key in the backup.** One file to keep, but whoever finds it can also read the phones' secrets and make false payments.
- **Upload to S3 or another service.** The best protection against a broken disk, but it needs accounts and secrets that most shops do not have. It can be added later without changing the above.
- **Copy the files, or stream changes with Litestream.** The first is unsafe while the server runs. The second is another program to run and watch.
- **Run `pg_dump` ourselves.** Its version must match the database, and it is not in our image.

## Consequences

- A backup on the same disk helps against mistakes, not against a broken disk or a stolen computer. The page and the guide say so, but someone has to copy it.
- The data folder can grow to about eight times the size of the database.
- Backups hold customers' names, readable by anyone who has the file. They are readable only by the user who runs the server.
- Payments that arrived after the backup are not in the restored server, and phones do not send them again. They stay in the folder that was moved aside.
- Restoring goes back in time for access too: a phone that was replaced since then is connected again. The command says so.
- Whether the last backup failed is only remembered while the server runs. It tries again when it starts.
