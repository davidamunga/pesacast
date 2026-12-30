# Move from version 0.2

For servers that were set up with version 0.2. A new one needs only the [setup guide](https://pesacast.com/docs/server).

- [You used `apt`, `dnf` or the script](#move-from-the-package)
- [You used Docker](#update-from-version-02-in-docker)

## Move from the package

Version 0.2 could also be installed with `apt`, `dnf` or a script. Newer versions need Docker. What you have keeps working, but gets no updates.

Phones keep their payments while you do this. On the server:

1. Stop PesaCast, make a backup, and copy the key:

   ```bash
   mkdir -p ~/pesacast && cd ~/pesacast
   systemctl disable --now pesacast
   pesacast backup - > old.db
   pesacast key > secret.key
   ls -l old.db secret.key
   ```

   Go on only if both files are there and not empty. If not, `systemctl enable --now pesacast` starts it again as it was.

2. Get the new one, with the same address as before:

   ```bash
   curl -fsSLO https://pesacast.com/compose.yaml
   echo "PESACAST_DOMAIN=pay.example.co.ke" > .env
   ```

   **If nginx or another web server passes your address on,** also run this. Its settings stay as they are:

   ```bash
   curl -fsSL https://pesacast.com/compose.proxy.yaml -o compose.override.yaml
   ```

   It uses port 8080. If `grep PORT /etc/pesacast/install.conf` shows another one, like 8081, change `127.0.0.1:8080` to `127.0.0.1:8081` in `compose.override.yaml`.

3. Put the payments in, and start it:

   ```bash
   docker compose run --rm --user 0 -v "$PWD:/from:ro" server \
     restore /from/old.db --key /from/secret.key &&
     docker compose up -d --wait
   ```

Sign in, and look at your payments. Webhooks are paused until you start them, and API keys have to be made again.

**To go back,** run `docker compose down`, then `systemctl enable --now pesacast`. The old data stays in `/var/lib/pesacast`, but payments that came in the meantime are only in the new one.

**Leave the old package installed for now.** It does nothing any more, but `apt remove` also takes PesaCast's site out of nginx. To remove it and keep the site, first run `rm /etc/pesacast/install.conf`.

## Update from version 0.2 in Docker

Your files from 0.2 also work with newer versions: change `PESACAST_VERSION` in `.env`, and run `docker compose up -d --wait`.

The new file is simpler, and gets fixes without changing a version number. It has no Postgres in it, so if you use the one that came with 0.2, first change the version as above, then [move to SQLite](https://pesacast.com/docs/server-database#move-the-payments). In the folder with your `compose.yaml`, which is `/opt/pesacast` if you used the script:

```bash
cp compose.yaml compose.old.yaml
curl -fsSLO https://pesacast.com/compose.yaml
sed -i '/^PESACAST_VERSION=/d' .env
```

- **You use a tunnel:** also run `curl -fsSL https://pesacast.com/compose.tunnel.yaml -o compose.override.yaml`
- **You use nginx or another web server:** the same, with `compose.proxy.yaml`

Then start it. Your payments stay where they are:

```bash
docker compose pull
docker compose up -d --wait --remove-orphans
```
