# ADR-0046: Publish the server's image on Docker Hub too

- **Status:** Accepted
- **Date:** 2026-12-31

## Context

The server's image was only in GitHub's registry, `ghcr.io/davidamunga/pesacast-server`. [ADR-0032](0032-docker-only.md) turned Docker Hub down as a replacement, because it limits downloads for each address. But people look for images on Docker Hub, and many tools, like the search in Docker Desktop, Portainer and home servers, look there first.

## Decision

1. **Each release goes to both:** `ghcr.io/davidamunga/pesacast-server` and `damunga/pesacast` on Docker Hub, with the same tags.
2. **It is one image.** The **Release server** workflow builds once, pushes that to both, and stops if their digests differ. Nobody pushes to Docker Hub by hand.
3. **Both have the proof of where they were built.**
4. **Our Compose files and guides go on using GitHub's registry,** which does not limit downloads of public images.

## Alternatives considered

- **Move to Docker Hub.** Servers that run today would need a new address, and a shop behind a shared address could reach the limit in the middle of an update.
- **Let Docker Hub build it from the code.** That is a second build, which our tests never saw, and it needs a paid plan.
- **Copy the image after the release.** A failed copy would leave a release that is on one of them only.

## Consequences

- A release needs both registries to work. The release and its tag are made last, so after a failure the workflow can run again for the same version.
- The workflow has a Docker Hub token that can change the image. It must be allowed only to read and write, not to delete. Whoever gets it can publish a false image there, and the proof is how to notice.
- **Do not give up the name `damunga` on Docker Hub:** someone else could offer their own image there.
- Versions before this one are only in GitHub's registry.
