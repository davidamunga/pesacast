---
title: Look after your server
search: Back up and update a PesaCast server
description: The commands to back up, update, move, reset and remove your own PesaCast server.
intro: Copy the backups, and update now and then. These are the commands for that.
---

## Back it up

Every night at 3 AM the server backs up its database. **Settings** shows the backups. They are on the same disk, so they don't help when that disk breaks. Copy them often: a payment that came after your last copy is lost with the disk.

Run these on **your own computer**. The first makes a backup and copies it, and the second copies the key that belongs to it:

```bash
SERVER=root@pay.example.co.ke
ssh $SERVER pesacast backup - > pesacast.db
ssh $SERVER pesacast key > secret.key
```

If you sign in under another name than `root`, use that name and put `sudo` before `pesacast`.

**Copy the key once, and keep it apart from the backups.** Without it you keep your payments, but every phone and webhook has to be connected again.

To put a backup back, copy the two files to the server and run:

```bash
sudo pesacast restore ./pesacast.db --key ./secret.key
```

What was there before is moved aside, not deleted. [What else changes](https://github.com/davidamunga/pesacast/blob/main/server/README.md#back-up-and-restore) when you restore.

## Update it

The server doesn't look for updates itself. [What changed](https://github.com/davidamunga/pesacast/blob/main/server/CHANGELOG.md) says if a version needs anything special.

```bash
sudo pesacast update
```

It makes a backup, checks the download against the release's checksums, and goes back if the new version doesn't start. `sudo apt upgrade` or `sudo dnf upgrade` also updates PesaCast, with the rest of the server. That way it doesn't go back by itself: if the new version doesn't start, `sudo pesacast status` shows the command that goes back.

To check GitHub's proof for each update, [check the package yourself](/docs/server-other#check-the-package-yourself) and install it over the old one.

Phones keep their payments during the few seconds that it is off, and send them after it.

## All commands

| Command | What it does |
|---|---|
| `sudo pesacast status` | Shows what runs, and what needs attention |
| `sudo pesacast logs` | Shows what the server says |
| `sudo pesacast update` | Makes a backup and updates. Goes back by itself if the new version doesn't start |
| `sudo pesacast backup` | Makes a backup now |
| `sudo pesacast restore <file>` | Puts a backup back |
| `sudo pesacast setup-link` | Prints a new link to make the first account |
| `sudo pesacast reset-owner` | Prints a link that sets a new password for the owner |
| `sudo pesacast address <name>` | Moves to another address |
| `sudo pesacast reset` | Starts again with no data |
| `sudo pesacast uninstall` | Removes PesaCast |

## Reset or remove it

- **Start again:** `sudo pesacast reset` gives you an empty PesaCast. The old data goes to a folder that it names, and you delete that yourself.
- **Remove it, and keep the payments:** `sudo pesacast uninstall`. Install it again later, and they are back. Removing the package with `apt` or `dnf` does the same.
- **Remove everything:** `sudo pesacast uninstall --delete-data` also deletes every payment, backup and key on the server. It asks you to type the address first.

Removing it also takes its site and certificate out of nginx or Caddy, and closes the ports that it opened in the firewall. Certbot stays if it was installed.
