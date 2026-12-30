# ADR-0032: Set the server up with Docker only, and back up either database

- **Status:** Accepted
- **Date:** 2026-12-30

## Context

The server could be installed as a `.deb` or `.rpm` package, with a script, by hand, and with Docker. That was a script of 1,300 lines, a package repository at Cloudsmith, and tests on three Linux systems, for a server that few people run yet. The owner of the project tried the package on a real server and got stuck twice.

The database was SQLite unless someone set up Postgres. With Postgres the server made no backups ([ADR-0022](0022-server-backups.md)). Some people want the payments in Postgres, for reports and other tools (ETL).

## Decision

1. **Docker is the only way to install.** The packages, the script, the service file and the repository settings on our website are removed.
2. **SQLite is the default.** Nothing has to be set up, and it took 20 payments a second in our tests.
3. **Postgres is one that people have already.** One line in `.env` has its address. PesaCast does not bring one.
4. **Postgres is backed up like SQLite,** every night and before an update. The backup is an SQLite file with the same tables, whatever the database is.
5. **A backup can be restored into either database.** That is also how a server moves from SQLite to Postgres. In Postgres, what was there moves to a schema named `before_restore_…`.
6. **The server does not start on an empty database if its data folder shows an earlier one:** an SQLite file for Postgres, or backups for SQLite. It says how to move.
7. **The settings are in the file, not in the guide.** People write only their address in `.env`. A tunnel or another web server is a small file on top. There are no Compose profiles.
8. **The guide is for someone technical** who sets PesaCast up for a shop. People without a server are sent to the desktop app.
9. **pesacast.com serves these files,** copied from `server/deploy/` when the website was published. They name a version like 0.3, an image that gets every fix of 0.3. A bigger version comes with a new file, which the update steps get.

## Alternatives considered

- **A Postgres beside the server,** as the default or a choice. Both were built first. It needs a password, which locked people out when they did the setup twice, or one that is the same for everyone on a network that nothing else can reach. Then the tools that people want Postgres for cannot reach it either. Its major version would also need moving every few years.
- **Ask for the database on the first page in the browser.** The server would have to run without one, and it cannot start a Postgres.
- **Docker Hub in place of GitHub's registry.** The commands would be the same, and it limits downloads for each address.
- **Keep the packages too.** Every change would have to work in four ways, and the guide would have to explain which to choose.
- **`pg_dump` for the backups.** It must be at least as new as the database, so it would have to be in the image and keep up with other people's Postgres. Its files cannot be put into SQLite, and need other steps to restore.
- **Only Postgres.** Everyone would need one, for a few who use it.
- **Move from SQLite by itself at start.** Money data should not move without someone asking for it and seeing that it worked.

## Consequences

- One way to install to explain and test. `test:docker` runs the guide's own commands.
- **Servers installed with a package or the script get no more updates** until they move to Docker. The guide has the steps. Their `pesacast update` stops without changing anything.
- Someone has to install Docker first.
- Servers of 0.2 that run the Postgres from our old Compose file keep that file. It works with newer images, and `server/testdata/` has it for the tests.
- Our tables are not made for other tools. A read-only view of payments that never changes its columns is planned for 0.4.
- A new column or table must exist in both databases with types that fit, or the backup of Postgres fails. A test moves everything between them in all four directions.
- Backing up a large Postgres copies every row, which is slower than `pg_dump`. If that takes too long for someone, look at this again.
- The user of someone's own Postgres must be allowed to make schemas for a restore.
- The packages of 0.2 stay at Cloudsmith. **Do not give up that account or its name while servers may still use it:** someone else could offer their own package there.
- The files on the website name a version, so publish the website after the server's release.
