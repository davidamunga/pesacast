# ADR-0028: Install the server from a package or with one script, as a Linux service with HTTPS of its own

- **Status:** Accepted. [ADR-0030](0030-apt-and-dnf-first.md) replaces the part about which way comes first in the guide
- **Date:** 2026-12-30

## Context

Setting up the server took about ten steps, Docker, and a Caddy container. People who already run nginx or Caddy had to work out the rest themselves. Updating, moving back to an older version and removing it were lists of commands.

The server is one program that needs nothing beside it, except something that adds HTTPS ([ADR-0018](0018-self-hosted-server.md)).

## Decision

1. **A `.deb` or `.rpm` package comes first in the guide.** People download it on their own computer, check with `gh attestation verify` that GitHub built it from this repository, and then install it with apt or dnf. We keep no signing key: the proof is GitHub's, made for each build.
2. **One script does the work in every case, as the command `pesacast`.** It is in the package, and it can also be downloaded and run by itself, for fewer steps, for Docker, and for other kinds of Linux. It sets up, updates, backs up, restores, resets and removes.
3. **It installs a systemd service by default, and Docker with `--docker`, which only the script by itself has.** The service has a user of its own and may write only its own data.
4. **The server can get its own certificate** (`PESACAST_HTTPS`), with Go's `autocert`. It is off unless the installer or the owner turns it on. This amends ADR-0018, which left HTTPS to a proxy in every case.
5. **It uses the web server that is there.** If nginx or Caddy has ports 80 and 443, it adds one site to it, checks the result, and takes it out if the web server refuses. For anything else it stops before it changes something.
6. **Payments are never deleted by surprise.** Uninstalling keeps them, also with apt or dnf, even `apt purge`. Resetting moves them aside, and deleting them needs the address typed in a terminal.
7. **People download the script from a release and then run it,** not from our website into a shell. The script and `pesacast update` check every other file against the release's `SHA256SUMS`.
8. **The same packages also go to Cloudsmith,** so that apt and dnf can find and update them. It is free for open source, signs its lists of packages, and serves both kinds. Our release proves who it is with a short-lived token from GitHub, so there is no key to steal. It is off until the account exists, and the guide names it only after that: whoever registers a name that our guide already uses could give people their own package. The checked download stays first in the guide.
9. **Nobody has to run our script.** The guide has the steps by hand, and the tests run them from the guide.

## Alternatives considered

- **Only Docker.** Works everywhere, but it is the largest thing to install, and a proxy on the server needs extra settings to reach it. It stays for those who prefer it, and for tunnels.
- **Install Caddy beside the server.** A second service and package source, for what the server can do in a few lines.
- **`curl https://pesacast.com/install.sh | sudo sh`.** Shorter. But whoever takes over the website, or its Cloudflare token, would have root on every new server.
- **Our own apt and dnf repository, on pesacast.com.** We would guard its signing key for good, and whoever takes that key has root on every server that uses it.
- **The openSUSE Build Service.** Free too, but it builds the packages itself, so they would not be the ones that GitHub vouches for.
- **The collections of Debian and Fedora.** The most trusted, with rules and reviews that suit a project that changes less.
- **Sign the packages with our own GPG key.** The same key to guard, and apt does not check a signature on a package that is installed from a file.
- **Check the proof on the server too.** `gh` wants a GitHub sign-in, which does not belong on a server.
- **Set up Apache, Traefik and others too.** Each has many ways to be set up, and a wrong guess breaks somebody's website. The guide says what they need.
- **Update by itself.** An update that fails at night stops payments from arriving. The owner chooses when.

## Consequences

- A script of ours runs as root on other people's servers. `server/test-install.sh` runs it on Debian, Ubuntu and AlmaLinux with a real certificate exchange, for every pull request.
- The checksums prove that a download is whole, not that GitHub or our account was not taken over. GitHub's build proof is stronger, but the script and `pesacast update` do not check it. Someone who wants it for each update installs the new package by hand.
- With HTTPS of its own, Go's TLS code faces the internet directly. Security fixes in Go need a release of ours.
- Let's Encrypt allows few failures an hour. The installer checks the DNS first, and the server waits longer after each failure.
- Port 80 sends browsers to `https`, and refuses everything else, because the phone deletes a payment that is redirected.
- Whoever installs from Cloudsmith trusts it, and our account there, in place of GitHub's proof. Its address is theirs, because our own domain needs a paid plan.
- `apt upgrade` also updates PesaCast, and cannot go back by itself, because apt does not allow that while it runs. The package then says that the server does not start, and gives the one command that goes back.
- The packages, the script, Docker and the steps by hand must all keep working, and the names of the release files are now a contract with every installed `pesacast` command.
- Going back after an update keeps the new database, so migrations must only add ([ADR-0019](0019-server-storage.md)).
