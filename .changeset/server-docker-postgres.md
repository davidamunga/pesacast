---
"pesacast-server": minor
---

Docker is now the only way to install the server, with Postgres or SQLite. You can also use a Postgres of your own, and change later. `PESACAST_VERSION=0.3` gets every fix of 0.3 with `docker compose pull`. A server that uses SQLite keeps it. **If you installed with apt, dnf or the script, you get no more updates until you [move to Docker](https://pesacast.com/docs/server-other#move-from-the-package).**
