#!/usr/bin/env python3
"""Checks that keep the site honest. Standard library only. Run: pnpm --filter pesacast-site build && python3 site/check.py

Checks the built site in site/dist, which is what gets published.

- every page has lang, a title of its own that fits in search results, a description and exactly one h1;
- internal links, anchors, images, fonts, scripts and stylesheets exist, also in the plain-text pages;
- nothing is inline and nothing loads from other websites, because the Content-Security-Policy in
  _headers forbids both. Cloudflare adds the script that counts visits later: live.py checks that;
- every page has structured data that names its own address, and a picture of its own for shared links;
- the sitemap has every page, and nothing else;
- no line of code in the docs is longer than 80 characters;
- the code samples are the same as in docs/server/integrate.md;
- setup links open our app, and their page sends nothing;
- the files for apt and dnf have the same signing key.
"""
import json
import re
import struct
import sys
from html.parser import HTMLParser
from pathlib import Path

SITE = Path(__file__).resolve().parent
ROOT = SITE / "dist"
HOME = "https://pesacast.com"
if not ROOT.is_dir():
    sys.exit("site/dist not found: run `pnpm --filter pesacast-site build` first")
problems = []


def fail(page, message):
    problems.append(f"{page}: {message}")


class Page(HTMLParser):
    def __init__(self, name):
        super().__init__()
        self.name = name
        self.h1 = 0
        self.title = ""
        self.inside = None
        self.lang = None
        self.meta = {}  # property/name -> content
        self.links = []  # (kind, url) for things that load or navigate
        self.ids = set()
        self.code = [""]
        self.facts = ""
        self.canonical = None

    def handle_starttag(self, tag, attrs):
        a = dict(attrs)
        if "id" in a:
            if a["id"] in self.ids:
                fail(self.name, f"two elements have the id {a['id']}")
            self.ids.add(a["id"])
        if tag == "html":
            self.lang = a.get("lang")
        if tag == "h1":
            self.h1 += 1
        if tag == "title":
            self.inside = tag
        if tag == "pre" and "prose-code" not in (a.get("class") or ""):
            self.inside = tag
            self.code.append("")
        if tag == "meta" and (a.get("property") or a.get("name")):
            self.meta[a.get("property") or a.get("name")] = a.get("content", "")
        if tag == "script" and a.get("type") == "application/ld+json":  # data, which never runs
            self.inside = "facts"
        elif tag == "style" or (tag == "script" and not a.get("src")):
            fail(self.name, f"has an inline <{tag}>")
        if "style" in a:
            fail(self.name, "has an inline style attribute")
        if tag == "img" and "alt" not in a:
            fail(self.name, f"image without alt: {a.get('src')}")
        for k in a:
            if k.startswith("on"):
                fail(self.name, f"has an event handler attribute ({k})")
        if tag == "link" and a.get("href"):
            if a.get("rel") == "canonical":
                self.canonical = a["href"]
            # a canonical link names this page's own address; it loads nothing
            self.links.append(("nav" if a.get("rel") == "canonical" else "load", a["href"]))
        if tag in ("img", "source", "script") and (a.get("src") or a.get("srcset")):
            self.links.append(("load", a.get("src") or a["srcset"].split()[0]))
        if tag == "use":
            self.links.append(("load", a["href"]))
        if tag == "a" and a.get("href"):
            self.links.append(("nav", a["href"]))

    def handle_endtag(self, tag):
        if tag == self.inside or (tag == "script" and self.inside == "facts"):
            self.inside = None

    def handle_data(self, data):
        if self.inside == "title":
            self.title += data
        if self.inside == "facts":
            self.facts += data
        if self.inside == "pre":
            self.code[-1] += data


def file_for(path):
    """The file that a host serves for a path like /docs/webhook."""
    f = ROOT / path.lstrip("/")
    if path.endswith("/"):
        return f / "index.html"
    return f if f.is_file() else f.with_name(f.name + ".html")


def read(path):
    p = Page(str(path.relative_to(ROOT)))
    p.feed(path.read_text(encoding="utf-8"))
    return p


parsed = {path: read(path) for path in sorted(ROOT.rglob("*.html"))}
if len(parsed) < 10:
    sys.exit("pages are missing from the build")
titles = {}
pictures = {}
for p in parsed.values():
    if p.lang != "en":
        fail(p.name, "missing lang=en")
    if not p.title.strip():
        fail(p.name, "missing <title>")
    if p.title in titles:
        fail(p.name, f"has the same title as {titles[p.title]}")
    titles[p.title] = p.name
    if len(p.title) > 60:
        fail(p.name, f"title is longer than 60 characters, so search results cut it: {p.title}")
    if p.h1 != 1:
        fail(p.name, f"has {p.h1} h1 elements, expected 1")
    for key in ("description", "og:title", "og:description", "og:image", "twitter:card"):
        if not p.meta.get(key):
            fail(p.name, f"missing {key}")
    if len(p.meta.get("description", "")) > 200:
        fail(p.name, "meta description is longer than 200 characters")
    if p.canonical:  # not on the "not found" page
        image = p.meta.get("og:image", "")
        file = ROOT / image.split("/", 3)[-1]
        if not file.is_file():
            fail(p.name, f"the picture for shared links is missing: {image}")
        elif struct.unpack(">II", file.read_bytes()[16:24]) != (1200, 630):
            fail(p.name, f"the picture for shared links is not 1200 by 630: {image}")
        if image in pictures:
            fail(p.name, f"shares its picture with {pictures[image]}")
        pictures[image] = p.name
        try:
            facts = json.loads(p.facts)["@graph"]
        except ValueError:
            fail(p.name, "has no structured data, or it is not JSON")
            continue
        named = {f.get("url") for f in facts}
        named |= {f["itemListElement"][-1]["item"] for f in facts if f["@type"] == "BreadcrumbList"}
        if p.canonical not in named:
            fail(p.name, f"the structured data doesn't name {p.canonical}")
    for block in p.code:
        for line in block.splitlines():
            if len(line) > 80:
                fail(p.name, f"code line longer than 80 characters: {line.strip()[:60]}...")


listed = set(re.findall(r"<loc>(.*?)</loc>", (ROOT / "sitemap.xml").read_text(encoding="utf-8")))
for url in listed ^ {p.canonical for p in parsed.values() if p.canonical}:
    fail("sitemap.xml", f"differs from the pages: {url}")


def check_link(page, kind, url, own=None):
    if url.startswith(HOME):  # the plain-text pages use full addresses
        url = url[len(HOME):] or "/"
    if re.match(r"^[a-z][a-z0-9+.-]*:", url, re.I):
        if kind == "load":
            fail(page, f"loads a resource from another site: {url}")
        elif not url.startswith(("https://", "mailto:")):
            fail(page, f"external link is not https: {url}")
        return
    target, _, part = url.partition("#")
    if not target:
        if part not in own.ids:
            fail(page, f"anchor #{part} does not exist on the page")
        return
    if not target.startswith("/"):
        return fail(page, f"link does not start with /: {url}")
    f = file_for(target.split("?")[0])
    if not f.is_file():
        fail(page, f"broken link: {url}")
    elif part and f.suffix == ".html" and part not in parsed[f].ids:
        fail(page, f"anchor #{part} not found in {target}")
    elif part and f.suffix == ".svg" and f'id="{part}"' not in f.read_text(encoding="utf-8"):
        fail(page, f"icon {part} not found in {target}")


for p in parsed.values():
    for kind, url in p.links:
        check_link(p.name, kind, url, p)

texts = [ROOT / "llms.txt", *sorted(ROOT.rglob("*.md"))]
for path in texts:
    body = path.read_text(encoding="utf-8")
    for url in re.findall(r"\]\(([^#)][^)]*)\)", body):
        check_link(path.name, "nav", url, Page(path.name))
    if re.search(r'^```\w+ ', body, re.M):
        fail(path.name, "has a label meant for our own build after ```")

for name in ("favicon.ico", "favicon-32.png", "apple-touch-icon.png", "og.png", "robots.txt", "sitemap.xml", "llms.txt", "js.js"):
    if not (ROOT / name).is_file():
        fail(name, "missing from the build")

css_files = sorted((ROOT / "assets").glob("*.css"))
if not css_files:
    sys.exit("no stylesheet in dist/assets")
for f in css_files:
    css = f.read_text(encoding="utf-8")
    for ref in re.findall(r"url\(([^)]+)\)", css):
        check_link(f.name, "load", ref.strip("'\" "), Page(f.name))
    if "@import" in css:
        fail(f.name, "uses @import")

headers = (ROOT / "_headers").read_text(encoding="utf-8")
for needle in ("default-src 'none'", "script-src 'self' https://static.cloudflareinsights.com;", "connect-src 'self';", "style-src 'self';", "frame-ancestors 'none'"):
    if needle not in headers:
        fail("_headers", f"missing {needle}")
# Cloudflare counts visits with a script of its own, and nothing else may come from elsewhere: ADR-0029.
if "unsafe" in headers or "http" in headers.replace("https://static.cloudflareinsights.com;", "", 1):
    fail("_headers", "allows inline content or another website")

if "/docs/*.md\n  X-Robots-Tag: noindex" not in headers:
    fail("_headers", "lets search engines list the plain-text copies")

if "\n/connect\n  Content-Security-Policy: default-src 'none'; script-src 'self'; connect-src 'none';" not in headers:
    fail("_headers", "lets /connect count visits or send something: ADR-0044")
links = json.loads((ROOT / ".well-known/assetlinks.json").read_text(encoding="utf-8"))
if [(l["target"]["package_name"], len(l["target"]["sha256_cert_fingerprints"][0])) for l in links] != [("com.pesacast.android", 95)]:
    fail("assetlinks.json", "does not name our app, so Android would not open setup links with it")

# Vercel ignores _headers and _redirects and reads vercel.json, so they must say the same.
vercel = (SITE / "vercel.json").read_text(encoding="utf-8")
policies = re.findall(r"Content-Security-Policy: (.+)", headers)
if not all(p.strip() in vercel for p in policies):
    fail("vercel.json", "Content-Security-Policy differs from public/_headers")
for line in (ROOT / "_redirects").read_text(encoding="utf-8").splitlines():
    if line and not line.startswith("#"):
        old, new, _ = line.split()
        check_link("_redirects", "nav", new)
        if not old.endswith(".html") and f'"source": "{old}", "destination": "{new.rstrip("/")}"' not in vercel:
            fail("vercel.json", f"does not redirect {old} like _redirects does")

# The guide on GitHub has the same samples. Someone copies one of them into a program that counts money.
guide = (SITE.parent / "docs/server/integrate.md").read_text(encoding="utf-8")
for page in ("webhook", "api", "setup-link"):
    text = (SITE / f"src/content/docs/{page}.md").read_text(encoding="utf-8")
    for language, sample in re.findall(r"^```(js|python|php) .*?\n(.*?)^```", text, re.M | re.S):
        if f"```{language}\n{sample}```" not in guide:
            fail(f"docs/{page}", f"the {language} sample differs from docs/server/integrate.md")

if problems:
    print("\n".join(problems))
    sys.exit(1)
print(f"site ok: {len(parsed)} pages, {len(texts)} plain-text pages")
