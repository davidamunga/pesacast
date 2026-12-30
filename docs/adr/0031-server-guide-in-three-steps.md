# ADR-0031: Set the server up in three steps, with the package settings on our website

- **Status:** Accepted. [ADR-0032](0032-docker-and-postgres-first.md) replaces point 2, about the packages. The three steps stay
- **Date:** 2026-12-30

## Context

The server guide was one long page, twice: in `docs/` and on the website. To add the package repository, people compared a fingerprint and pasted a settings file ([ADR-0030](0030-apt-and-dnf-first.md)). The owner of the project found it far too complicated.

## Decision

1. **The guide's page has only the three steps:** point a name at the server, install, open the link. Backups and updates, and the other ways to install, have pages of their own.
2. **pesacast.com serves the repository's settings,** as `pesacast.sources` for apt and `pesacast.repo` for dnf. The signing key is ours to hand out: inside the first, and in `pesacast.asc` for the second. Nobody has to compare a fingerprint.
3. **There is one guide.** `docs/server/setup.md` only points to it.

## Alternatives considered

- **Keep the fingerprint in the steps.** It was on the same website as the commands, so it did not protect against a changed website. It protected against a changed key at Cloudsmith, and the files do that too.
- **Cloudsmith's setup script.** One line, but it runs their script as root, and takes whatever key they serve.
- **One command that does everything, `curl … | sudo sh`.** Still no, for the reason in [ADR-0028](0028-server-installer.md): our website would run code as root.

## Consequences

- Whoever takes over the website can point new servers to other packages. That was already so, because they could change the commands in the guide. Servers that are set up do not read the apt file again. dnf asks before it accepts another key.
- If Cloudsmith changes its key, updates stop until we publish the new one and people download the file again.
- The files need apt 2.3.10 or newer, which Debian 12 and Ubuntu 22.04 have.
