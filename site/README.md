# The PesaCast website and docs

Built with [Astro](https://astro.build) as plain HTML files. No cookies, and nothing loaded from other websites, except the script with which Cloudflare counts visits ([ADR-0029](../docs/adr/0029-website-visit-counts.md)). The other few scripts are our own small files, and every page can be read without them. Why it is built this way: [ADR-0026](../docs/adr/0026-website-with-astro.md). How it should look and sound: [.impeccable.md](../.impeccable.md).

| Where | What |
|---|---|
| `src/content/docs/` | The docs, one Markdown file per page. `src/docs.ts` has the order of the menu |
| `src/content/pages/` | Phones, Security, and M-PESA on a computer |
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

1. Add `src/content/docs/<name>.md` with `title`, `search`, `description` and `intro`. The page's address is `/docs/<name>`.
2. Add the name to the menu in `src/docs.ts`. The build fails if you forget it.

Code can have a name, and blocks that follow each other can be tabs: ` ```js title="server.mjs" tab="Node" `. With `prose`, the text wraps. A quote (`>`) becomes a warning. Keep lines of code within 80 characters.

The webhook and API samples are also in [docs/server/integrate.md](../docs/server/integrate.md). Change both; `check.py` compares them.

Each docs page is also built as plain Markdown (`/docs/<name>.md`) and listed in `/llms.txt`, for AI assistants.

## Search engines and shared links

- **`search`** is the page's title in search results and on the browser tab. Use the words people type, like "M-PESA webhook", in at most 49 characters. `title` stays short, for the menu and the top of the page.
- **Pictures for shared links** are drawn during the build, from each page's title and intro (`src/picture.ts`). Only the homepage has a picture made by hand: `public/og.png`, 1200 by 630. Its source is `design/og.html`: open it in a browser of that size and save a picture.
- **Structured data** is in `src/facts.ts`. It says only what the pages say, so no ratings.
- **The plain-text copies** of the docs carry `X-Robots-Tag: noindex`, so that they don't appear next to the pages. Don't block them in `robots.txt`: a search engine then never sees the header.

## Put it online

The site is hosted at Cloudflare as plain files, set up in `wrangler.jsonc`. Why: [ADR-0027](../docs/adr/0027-website-on-cloudflare.md).

**To publish:** on GitHub, open **Actions**, **Publish website**, and choose **Run workflow** on `main`. It builds, checks, publishes, and then compares every live file with the build.

**To go back:** in Cloudflare, open the `pesacast-site` Worker, **Deployments**, and roll back to an earlier one.

To see it on this computer as Cloudflare serves it, build it and run:

```bash
pnpm --filter pesacast-site host              # http://localhost:8787
python3 site/live.py http://localhost:8787    # in a second terminal
```

### Set up once

In Cloudflare, for `pesacast.com`:

1. **DNS, Records.** Delete the `A`, `AAAA` and `CNAME` records of `pesacast.com` and `www`. They are left over from the parking page. **Keep the `MX` and `TXT` records**: they forward email and prove to Google who owns the domain.
2. **DNS, Records.** Add an `AAAA` record: name `www`, address `100::`, proxied. It leads nowhere, and only lets the next rule work.
3. **Rules, Templates, Redirect from WWW to root.** Keep it as it is, and deploy it.
4. **SSL/TLS, Edge Certificates.** Turn on **Always Use HTTPS**.
5. **Security, Settings.** Turn off **Email Address Obfuscation** and **Bot Fight Mode**. The first rewrites pages. The second can block the assistants that the docs are also written for.
6. **Observability, Analytics, [Web analytics](https://dash.cloudflare.com/?to=/:account/web-analytics), Manage site** at `pesacast.com`. Choose **Enable**. Cloudflare then adds its script to every page.
7. **AI Crawl Control.** Allow Search, Agent and Training, unless you don't want the docs used for training. A block there also changes `robots.txt`.

For the workflow:

8. **Manage Account, Account API tokens, Create Token.** Choose **Edit Cloudflare Workers**, limited to this account and to the zone `pesacast.com`.
9. On GitHub, **Settings, Secrets and variables, Actions**: add the token as `CLOUDFLARE_API_TOKEN`, and the account's ID as `CLOUDFLARE_ACCOUNT_ID`.

### After the first time

- Send yourself a link in WhatsApp, and look at its picture.
- Test the homepage and one docs page in Google's [Rich Results Test](https://search.google.com/test/rich-results).
- In Search Console, add `https://pesacast.com/sitemap.xml`.
- Replace the token. The first one can change every Worker in the account, because a new Worker can't be made with less. Now a token with **Workers Editor** for **Specified Workers**, `pesacast-site` only, should be enough. If publishing then fails at the domain, add **Workers Routes, Write** for the zone `pesacast.com`.
- Set the repository's website on GitHub to `https://pesacast.com`.

### Elsewhere

Any host for static files works: publish `site/dist`. The host has to serve `/docs/webhook` from `docs/webhook.html`. Netlify also reads `public/_headers` and `public/_redirects`. Vercel reads `vercel.json`, which must say the same.

Addresses in the pages start with `https://pesacast.com`. For another address, set `SITE_URL` when you build.
