# ADR-0026: Build the website and docs with Astro and allow our own scripts

- **Status:** Accepted. [ADR-0029](0029-website-visit-counts.md) replaces the part about analytics and scripts from others
- **Date:** 2026-12-29

## Context

The website was seven hand-written HTML pages without scripts. It now has to hold the docs too: 14 pages to start with, with a shared menu, code samples in three languages, and a version that AI assistants can read. Writing the same menu into every page by hand does not scale. People copy long commands and code from docs, and a copy button needs a script.

The site tells people to trust an app with their payment messages, so it should itself load nothing that they have to trust.

## Decision

1. **Astro builds the site** to plain HTML files. The docs are Markdown.
2. **Scripts are allowed, but only our own files.** The Content-Security-Policy has `script-src 'self'` and `style-src 'self'`, with nothing inline and nothing from other websites. Structured data for search engines is the one inline block: it is data, never runs, and the policy does not apply to it. There are still no cookies and no analytics.
3. **Every page works without scripts.** They add only the demo, tabs, copying and finding a page. Buttons that need them are hidden without them.
4. **Every docs page is also published as Markdown**, and `llms.txt` lists them.

## Alternatives considered

- **Starlight**, Astro's docs theme. We have our own header, menu, contents, search and code boxes, so nearly all of it would be replaced. It also relies on inline scripts and styles, which the policy forbids.
- **Stay with Vite and plain HTML.** Fewest dependencies, but the menu and page frame would be repeated in every file, or we would write our own generator.
- **A hosted docs service.** Another company's scripts, and a bill.
- **No scripts at all.** No copy buttons, and all three code samples below each other.

## Consequences

- Astro is one more dependency to keep up to date. It runs only when building.
- Astro needs Node 22 or newer, so the site's CI job uses a newer Node than the others.
- Finding a page looks only at titles. Searching the text would need an index, and is worth it once there are many more pages.
- Until the site is live, some guides exist both here and in `docs/`. `site/check.py` compares the code samples. After that, the guides in `docs/` should point to the site.
