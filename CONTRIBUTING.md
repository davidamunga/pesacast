# Contributing

## Setup

See [README.md](README.md#prerequisites) for prerequisites, then:

```bash
pnpm install
```

Run the checks listed in [AGENTS.md](AGENTS.md#commands) for every part you changed. The same rules apply to humans and agents.

## Workflow

1. Branch from `main` (`feat/…`, `fix/…`, `docs/…`).
2. Make small, focused commits using Conventional Commits. A Husky `commit-msg` hook runs commitlint (installed by `pnpm install`); see `commitlint.config.mjs` for allowed scopes. CI checks every commit and the PR title.
3. If the change is user-visible, run `pnpm changeset` and commit the generated file.
4. If you made or reversed a design decision, add an ADR (below).
5. Open a PR. A template (`.github/pull_request_template.md`) is filled in for you: describe what changed, what you verified, and what you did not. When opening one with `gh pr create`, use `--body-file` with the template filled in rather than a free-form body.

## Architecture decision records

ADRs record *why* the code is the way it is. Copy [docs/adr/0000-template.md](docs/adr/0000-template.md) to the next free number and fill it in. Keep it to one page. Statuses: `Proposed`, `Accepted`, `Superseded by ADR-NNNN`, `Rejected`. Never rewrite an accepted ADR's decision; supersede it.

## Wire-format changes

The Android and desktop apps must stay compatible with each other across releases, because users update them separately. Update [docs/protocol.md](docs/protocol.md) and prefer additive changes (new optional fields).

## Releasing the server

The server has its own version, apart from the apps.

1. Merge the "version packages" pull request. It sets the version from the changesets, also in the Compose files in `server/deploy/`.
2. Run the **Release server** workflow on `main`. It publishes one image for amd64 and arm64 to `ghcr.io/davidamunga/pesacast-server` and to `damunga/pesacast` on Docker Hub ([ADR-0046](docs/adr/0046-docker-hub-too.md)), and a GitHub release. That release is never marked as the latest, because the desktop app and the phone setup script look for the apps there.
3. The first time only: make the package public in its settings on GitHub, or nobody can download it.

The workflow needs the secret `DOCKERHUB_TOKEN`: an access token of the Docker Hub account `damunga` with **Read & Write**. The text of the page on Docker Hub is `server/deploy/docker-hub.md`. Paste it there after a change.

## Linting

```bash
pnpm lint                              # ESLint + tsc (desktop), rustfmt + clippy (Rust)
cd android && ./gradlew :app:lintDebug # Android lint
pnpm --filter pesacast-server lint     # Go: gofmt, vet, staticcheck, known vulnerabilities
```

CI runs these checks and the tests for the parts that a PR changes, and everything on `main`. The check **CI passed** sums them up. Because PRs are usually squash-merged, the **PR title** must also be a valid conventional commit.
