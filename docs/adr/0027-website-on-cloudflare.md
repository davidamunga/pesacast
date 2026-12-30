# ADR-0027: Host the website on Cloudflare and publish it by hand

- **Status:** Accepted. [ADR-0029](0029-website-visit-counts.md) replaces the part about analytics and scripts from others
- **Date:** 2026-12-29

## Context

The website is a folder of files (ADR-0026) and needs a home at pesacast.com. The domain's DNS is already at Cloudflare. The site promises that it loads nothing from others and sets no cookies, so the host must not change the pages.

The earlier address on Vercel no longer answers.

## Decision

1. **Cloudflare Workers, with files only.** None of our code runs there. `site/wrangler.jsonc` is the whole setup.
2. **Publishing is a workflow that someone starts**, from `main` only, like the app and server releases. It builds, checks, publishes and then checks the live site.
3. **`site/live.py` compares every published file with the build**, also its headers and redirects. A host setting that rewrites pages is found at once.
4. **One address.** `www` and `http` are redirected, and Cloudflare's own `workers.dev` address is off.

## Alternatives considered

- **Vercel.** It works too, but it would be a second company next to the one that has the domain, and needs its own copy of the headers and redirects.
- **GitHub Pages.** It can't send our security headers.
- **Publishing on every merge.** The docs would then describe features of apps and servers that are not released yet.

## Consequences

- The repository holds a Cloudflare token as a secret. It can change every Worker in that account, not only this one, unless it is limited.
- `www`, HTTPS and the settings that rewrite pages are in Cloudflare's dashboard, not in the repository. `live.py` checks what they do.
- `site/vercel.json` can be removed after the launch.
