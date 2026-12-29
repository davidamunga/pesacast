# The PesaCast website and docs

Built with [Astro](https://astro.build) as plain HTML files. No cookies, no tracking, and nothing loaded from other websites. The few scripts are our own small files, and every page can be read without them. Why it is built this way: [ADR-0026](../docs/adr/0026-website-with-astro.md). How it should look and sound: [.impeccable.md](../.impeccable.md).

| Where | What |
|---|---|
| `src/content/docs/` | The docs, one Markdown file per page. `src/docs.ts` has the order of the menu |
| `src/content/pages/` | Phones, and Security |
| `src/pages/index.astro` | The homepage. `src/payments.ts` has the invented payments of its demo |
| `src/scripts/` | The demo, tabs, copy buttons and the page finder |
| `src/markdown.mjs` | Turns code, notes and tables in Markdown into our own boxes |
| `public/` | Icons, security headers, redirects of old addresses |
| `tests/` | Browser tests, and the small server they use |

## Run it

```bash
pnpm install                          # once, from the repo root
pnpm --filter pesacast-site dev       # http://localhost:4321, reloads on edit
```

Astro needs Node 22 or newer.

## Build and check

```bash
pnpm --filter pesacast-site build     # writes site/dist
python3 site/check.py                 # links, anchors, headers, code samples
pnpm --filter pesacast-site test      # in real browsers
```

The browser tests need `pnpm --filter pesacast-site exec playwright install chromium firefox webkit` once. They send the headers of `public/_headers`, so anything that the policy blocks fails them. For one browser only, add `--project wide`, `phone`, `firefox`, `safari` or `iphone`.

## Write a docs page

1. Add `src/content/docs/<name>.md` with `title`, `description` and `intro`. The page's address is `/docs/<name>`.
2. Add the name to the menu in `src/docs.ts`. The build fails if you forget it.

Code can have a name, and blocks that follow each other can be tabs: ` ```js title="server.mjs" tab="Node" `. With `prose`, the text wraps. A quote (`>`) becomes a warning. Keep lines of code within 80 characters.

The webhook and API samples are also in [docs/server/integrate.md](../docs/server/integrate.md). Change both; `check.py` compares them.

Each docs page is also built as plain Markdown (`/docs/<name>.md`) and listed in `/llms.txt`, for AI assistants.

## Search engines and shared links

- **Pictures for shared links** are drawn during the build, from each page's title and intro (`src/picture.ts`). Only the homepage has a picture made by hand: `public/og.png`, 1200 by 630. Its source is `design/og.html`: open it in a browser of that size and save a picture.
- **Structured data** is in `src/facts.ts`. It says only what the pages say, so no ratings.
- **The plain-text copies** of the docs carry `X-Robots-Tag: noindex`, so that they don't appear next to the pages. Don't block them in `robots.txt`: a search engine then never sees the header.

## Put it online

Any host for static files works: build with `pnpm --filter pesacast-site build` and publish `site/dist`. The host has to serve `/docs/webhook` from `docs/webhook.html`. Cloudflare and Netlify read `public/_headers` and `public/_redirects`. Vercel reads `vercel.json`, which must say the same.

Addresses in the pages start with `https://pesacast.com`. For another address, set `SITE_URL` when you build.
