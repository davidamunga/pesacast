# ADR-0029: Count visits to the website with Cloudflare

- **Status:** Accepted
- **Date:** 2026-12-30

## Context

The website said that it tracks nothing and loads nothing from others (ADR-0026, ADR-0027). We want to know which pages people read, where they come from and how fast the pages load. Cloudflare hosts the site and had its Web Analytics on. It added a script to every page, and our own security policy blocked it, so nothing was counted.

## Decision

1. **Cloudflare Web Analytics counts visits**, on the website only. The apps and the server still count nothing.
2. **Cloudflare adds the script itself.** It is not in our code, so other copies of the site don't report to us.
3. **The security policy allows this one host for scripts**, and reports only to pesacast.com itself (`connect-src 'self'`). Nothing may be inline.
4. **The site says so**, on the Security page, which the footer of every page links to.

## Alternatives considered

- **No analytics.** The simplest promise, but we would not know which guides people use.
- **Cloudflare's traffic charts.** They need no script, but they also count bots, and don't show how fast pages load.
- **Our own copy of the script.** The policy could stay closed, but the copy would grow old, and Cloudflare changes it.
- **Plausible, Umami and others.** Another company or another server to run.

## Consequences

- Visitors have to trust a script of Cloudflare. It already serves every page, so it could change them anyway.
- `site/live.py` accepts exactly this one script tag from the host. Any other change to a page still fails.
- Browsers that block the script are not counted.
