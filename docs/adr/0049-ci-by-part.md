# ADR-0049: Run only the checks a change needs, and end in one result

- **Status:** Accepted. The browser projects changed by [ADR-0051](0051-five-browser-projects.md)
- **Date:** 2026-12-31

## Context

Every pull request ran every check, which took about 10 minutes. The measured causes:

- The browser tests of the server's pages ran in two jobs of 8 to 10 minutes, on two workers each. Both built the same server.
- Browsers were installed with apt every time. On 31 December 2026, a slow mirror made that take 8 minutes 40 seconds.
- The caches were 10.2 GB, over GitHub's limit of 10 GB, so useful ones were removed. A quarter belonged to pull requests, which others cannot use.
- Go's cache was keyed by `go.sum` only, so it was never updated when our code changed. The lint and race tests, which build differently, shared it.
- A push to `main` cancelled the run before it, and with that the caches it would have saved.

No check was required to merge, and there was no single one to require.

## Decision

- `ci.yml` finds out what changed and calls one workflow for each part: `ci-android.yml`, `ci-desktop.yml`, `ci-server.yml`, `ci-site.yml` and `ci-tools.yml`. On `main`, all of them always run.
- The job **CI passed** looks at all results. It is the one to require for `main`.
- The server and the website are built once. Each browser project of the server's pages, and each browser for the website, has its own job, in Playwright's container.
- Only runs on `main` save the caches of Go, Rust and Gradle. Pull requests read them.
- The steps to set up Node and Go are in `.github/actions/`. The Node version is in `.node-version`.
- CI's actions are pinned to a commit. Dependabot proposes updates once a month.

This replaces "one CI workflow" in [ADR-0009](0009-conventional-commits-and-lint-gates.md). No check was removed.

## Alternatives considered

- **Path filters on each workflow (`on.pull_request.paths`)** — a required check that does not start stays pending, and blocks the merge.
- **Nx or Turborepo** — they know JavaScript packages. Most of our time goes into Go, Rust, Gradle and browsers.
- **Cache the browsers** — the slow part was apt, which a cache does not avoid.
- **More Playwright workers on one machine** — not tried. Several tests wait for a time limit, so a busy machine could make them fail by chance. It can still be added.

## Consequences

- A check that starts to read a file outside its own folder needs that file in the list in `ci.yml`. If it is forgotten, `main` still finds the problem, but only after the merge.
- Gradle's build cache repeats results, so files that Android tests read must be declared in `android/app/build.gradle.kts`.
- The version in the image of the Playwright container must change together with `@playwright/test`. The tests fail if it does not.
- More jobs run at the same time. GitHub's limit is 20, and 5 on a Mac.
- `release.yml` and `release-server.yml` are as they were.
