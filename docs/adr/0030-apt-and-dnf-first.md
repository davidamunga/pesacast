# ADR-0030: Put apt and dnf first in the server guide

- **Status:** Accepted. [ADR-0031](0031-server-guide-in-three-steps.md) replaces the part about comparing the fingerprint
- **Date:** 2026-12-30

## Context

[ADR-0028](0028-server-installer.md) put the package that people check with GitHub's proof first in the guide. The package repository at Cloudsmith did not exist then. Since server 0.2.0 it does, and it works on Debian, Ubuntu, AlmaLinux and Fedora.

The checked package has the strongest proof, but it needs GitHub's tool, a GitHub account and a copy to the server. Someone who finds that too much goes to the script, which has the weakest check.

## Decision

1. **apt and dnf come first in the guide.** It shows the fingerprint of the signing key, and says to go on only if it matches.
2. **The checked package comes second,** for people who want proof of where it was built.
3. **The script is for Docker, and for systems without `.deb` or `.rpm` packages.** The guide no longer offers it as the way with the fewest steps.

## Alternatives considered

- **Keep the checked package first.** The strongest default, but only for those who finish it.
- **Put the script first.** The fewest steps, but its checksums find only a damaged download.
- **Remove the script.** It is the only single command for Docker, and it is also the `pesacast` command in the packages, so we would still maintain it.

## Consequences

- Most new servers trust Cloudsmith, and our account there. Whoever takes that account over can give them a package of their own. The account must have two-factor sign-in, and we must never give up its name.
- The fingerprint is on our website and in this repository, not only at Cloudsmith. It protects people who compare it when they add the repository. It does not help if Cloudsmith's own key is misused.
- `apt upgrade` and `dnf upgrade` cannot go back by themselves. The guide names `sudo pesacast update` first, which does.
- If Cloudsmith changes the key, the guide and every server that uses the repository have to change too.
