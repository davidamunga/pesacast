# ADR-0018: Add a self-hosted server

- **Status:** Accepted (the part about HTTPS amended by [ADR-0028](0028-server-installer.md), and again by [ADR-0032](0032-docker-and-postgres-first.md))
- **Date:** 2026-12-29

## Context

A phone can post payments to a webhook ([ADR-0013](0013-phone-webhook-delivery.md)), but the owner has to write the receiver. Shops want staff phones to see payments, and an owner with several tills wants them in one place. Both need something that is always on and reachable from anywhere, which neither the phone nor the desktop app is.

PesaCast promises no account and no cloud. The data is sensitive: names, amounts and balances.

## Decision

Add a server in `server/` that people run themselves. It receives payments from phones, stores them, shows them in a web admin and passes them on. It is one Go program with the web admin inside it, uses SQLite unless told to use Postgres, and has its own version number.

- **It is called PesaCast**, or "your PesaCast server" where it must be told apart. It has no product name of its own.
- **We do not host it.** The project runs no service and receives no data from it.
- **It speaks plain HTTP and expects a proxy that adds HTTPS.** By default it accepts connections only from its own computer; the Docker image opens it to its container's network.
- **It works with released phone and desktop apps unchanged.** Apps and server are updated separately, so the server adapts to the apps.
- **Its logs hold ids, sizes and states only.** The logger hides any field that is not on a list, and a test checks every log call.

## Alternatives considered

- **Leave it to webhooks and the example receiver.** Serves developers, not shops, and gives staff phones nothing to connect to.
- **A service we host.** Easiest to start using, but we would hold other people's financial data. Could be decided later without changing this.
- **Put it in the desktop app.** The computer would have to stay on and be reachable from outside.
- **Node.js or Rust.** Node needs a runtime and packages on the host. Rust is already used in the desktop app, but Go's standard library covers most of this, and building for each platform needs no C compiler.
- **Built-in HTTPS certificates.** Fewer parts to install, but it needs open ports 80 and 443, which a shop behind a home router does not have. A proxy or tunnel covers both cases.

## Consequences

- Go joins Kotlin, Rust and TypeScript. It has its own CI job and lint command.
- We become responsible for software that faces the internet. The storage, trust boundary, device connections and accounts each get their own ADR before they are built.
- A third release to make, with its own version (`pesacast-server@x.y.z`) and changelog.
- Whoever installs it must keep it updated and backed up. The guides have to make that easy.
