# ADR-0032: Set the server up with Docker only, with Postgres beside it

- **Status:** Accepted
- **Date:** 2026-12-30

## Context

The server could be installed as a `.deb` or `.rpm` package, with a script, by hand, and with Docker. That was a script of 1,300 lines, a package repository at Cloudsmith, and tests on three Linux systems, for a server that few people run yet. The owner of the project tried the package on a real server and got stuck twice.

The database was SQLite unless someone set up Postgres. With Postgres the server made no backups ([ADR-0022](0022-server-backups.md)). The owner wants Postgres as the normal database, and people to be able to use one that they already have.

## Decision

1. **Docker is the only way to install.** The packages, the script, the service file and the repository settings on our website are removed.
2. **The guide offers Postgres and SQLite, Postgres first.** Postgres runs beside the server. Someone with a Postgres of their own sets `PESACAST_DATABASE_URL` instead.
3. **SQLite stays a full choice,** for a small server. It is what the server uses without a Postgres, so a server that is set up already does not change by itself.
4. **Postgres is backed up like SQLite,** every night and before an update. The backup is an SQLite file with the same tables, whatever the database is.
5. **A backup can be restored into either database.** That is also how a server moves from SQLite to Postgres. In Postgres, what was there moves to a schema named `before_restore_…`.
6. **The server does not start on an empty database if its data folder shows an earlier one:** an SQLite file for Postgres, or backups for SQLite. It says how to move.
7. **pesacast.com serves `compose.yaml`,** a copy of `server/deploy/compose.yaml` from when the website was published.
8. **The guide names a version like 0.3,** an image that gets every fix of 0.3. Pulling again is then the whole update. A bigger version is still a choice.
9. **The guide's commands can be pasted twice.** They keep a `.env` that is there, because a new password would lock the server out of its database.

## Alternatives considered

- **Keep the packages too.** Every change would have to work in four ways, and the guide would have to explain which to choose.
- **`pg_dump` for the backups.** It must be at least as new as the database, so it would have to be in the image and keep up with other people's Postgres. Its files cannot be put into SQLite, and need other steps to restore.
- **Only Postgres.** A server that runs on SQLite would have to move before it could update, and trying PesaCast would need two containers.
- **Move from SQLite by itself at start.** Money data should not move without someone asking for it and seeing that it worked.

## Consequences

- One way to install to explain and test. `test:docker` runs the guide's own commands.
- **Servers installed with a package or the script get no more updates** until they move to Docker. The guide has the steps. Their `pesacast update` stops without changing anything.
- Someone has to install Docker first, and the server uses more memory with Postgres.
- A new column or table must exist in both databases with types that fit, or the backup of Postgres fails. A test moves everything between them in all four directions.
- Backing up a large Postgres copies every row, which is slower than `pg_dump`. If that takes too long for someone, look at this again.
- The user of someone's own Postgres must be allowed to make schemas for a restore.
- The packages of 0.2 stay at Cloudsmith. **Do not give up that account or its name while servers may still use it:** someone else could offer their own package there.
- `compose.yaml` on the website must fit the version in the guide, so publish the website after the server's release.
