#!/usr/bin/env python3
"""Checks a published site against the build. Standard library only.

    python3 site/live.py                          # https://pesacast.com
    python3 site/live.py http://localhost:8787    # `pnpm --filter pesacast-site host`
    python3 site/live.py --wait                   # try again for a minute, or ten for a new certificate

A host can change pages on their way out: hide email addresses, add scripts, rewrite robots.txt.
So every file has to arrive exactly as it was built, with the headers and redirects we asked for.
"""
import http.client
import re
import sys
import time
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path
from urllib.parse import urljoin, urlsplit

SITE = Path(__file__).resolve().parent
DIST = SITE / "dist"
LIVE = "https://pesacast.com"
args = [a for a in sys.argv[1:] if a != "--wait"]
wait = "--wait" in sys.argv
home = (args[0] if args else LIVE).rstrip("/")
if not DIST.is_dir():
    sys.exit("site/dist not found: run `pnpm --filter pesacast-site build` first")


def get(url):
    """One request, without following redirects."""
    u = urlsplit(url)
    kind = http.client.HTTPSConnection if u.scheme == "https" else http.client.HTTPConnection
    c = kind(u.netloc, timeout=15)
    try:
        c.request("GET", (u.path or "/") + (f"?{u.query}" if u.query else ""), headers={"User-Agent": "pesacast-site-check"})
        r = c.getresponse()
        return r.status, r.headers, r.read()
    finally:
        c.close()


def rules():
    """The blocks of _headers: a path pattern, and the headers it gets."""
    found = []
    for line in (DIST / "_headers").read_text(encoding="utf-8").splitlines():
        if not line.strip() or line.startswith("#"):
            continue
        if line[0] != " ":
            found.append((re.compile(re.escape(line.strip()).replace(r"\*", ".*") + "$"), {}))
        else:
            name, value = line.strip().split(": ", 1)
            found[-1][1][name] = value
    return found


def address(file):
    """docs/index.html is served at /docs/, docs/webhook.html at /docs/webhook."""
    path = "/" + file.relative_to(DIST).as_posix()
    return re.sub(r"(index)?\.html$", "", path) if path.endswith(".html") else path


HEADERS = rules()


# Cloudflare counts visits with this. It is the only thing that it may add: ADR-0029.
COUNTER = re.compile(rb'<script type="module" src="https://static\.cloudflareinsights\.com/beacon\.min\.js/\w+"[^<>]*></script>\n?(?=</body>)')


def as_built(file, body):
    return COUNTER.sub(b"", body, count=1) if file.suffix == ".html" else body


def changed(path, built, served):
    """What the host did to a page, and the setting that stops it, if we know it."""
    if b"/cdn-cgi/" in served and b"/cdn-cgi/" not in built:
        return f"{path}: Cloudflare rewrites it, for Email Address Obfuscation or Bot Fight Mode. Turn those off: site/README.md, Set up once"
    return f"{path}: is not what was built. Does the host change pages?"


def check_file(file):
    path = address(file)
    status, headers, body = get(home + path)
    if file.name == "404.html":
        path, (status, headers, body) = "/no-such-page", get(home + "/no-such-page")
        if status != 404:
            return [f"{path}: answered {status}, not 404"]
    elif status != 200:
        return [f"{path}: answered {status}"]
    problems = [] if as_built(file, body) == file.read_bytes() else [changed(path, file.read_bytes(), body)]
    for pattern, wanted in HEADERS:
        for name, value in wanted.items():
            # If two blocks fit, the host sends both values: in one line, or in two.
            sent = ", ".join(headers.get_all(name) or [])
            if pattern.match(path) and sent != ", ".join(w[name] for p, w in HEADERS if p.match(path) and name in w):
                problems.append(f"{path}: {name} is {headers.get(name)!r}")
            if name == "X-Robots-Tag" and not pattern.match(path) and headers.get(name):
                problems.append(f"{path}: search engines are told to stay away")
    return problems


def check_redirect(source, target):
    status, headers, _ = get(source)
    went = urljoin(source, headers.get("Location", ""))
    if status in (301, 308) and went == target:
        return []
    if status == 200 and source.startswith("http://") and target.startswith("https://"):
        return [f"{source}: does not lead to https. Turn on Always Use HTTPS: site/README.md, Set up once"]
    return [f"{source}: answered {status} to {went}, not 301 to {target}"]


unreachable = []


def safely(check, *a):
    try:
        return check(*a)
    except (OSError, http.client.HTTPException) as e:
        unreachable.append(a[0])
        return [f"{a[0]}: {type(e).__name__}: {e}"]


def check_all():
    unreachable.clear()
    jobs = [(check_file, f) for f in DIST.rglob("*") if f.is_file() and f.name not in ("_headers", "_redirects")]
    for line in (DIST / "_redirects").read_text(encoding="utf-8").splitlines():
        if line.strip() and not line.startswith("#"):
            old, new, _ = line.split()
            jobs.append((check_redirect, home + old, home + new))
    if home == LIVE:  # set in Cloudflare's dashboard, see README.md
        jobs.append((check_redirect, "http://pesacast.com/docs/webhook", LIVE + "/docs/webhook"))
        jobs.append((check_redirect, "https://www.pesacast.com/docs/webhook", LIVE + "/docs/webhook"))
    with ThreadPoolExecutor(8) as pool:
        results = pool.map(lambda job: safely(*job), jobs)
        return len(jobs), sorted(p for problems in results for p in problems)


start = time.monotonic()
count, problems = check_all()
# A new certificate can take minutes, and new files some seconds. Nothing else gets better by waiting.
while problems and wait and time.monotonic() - start < (600 if unreachable else 60):
    print(f"{len(problems)} not right yet, trying again in 20 seconds", flush=True)
    time.sleep(20)
    count, problems = check_all()
print("\n".join(problems) or f"live ok: {count} files and redirects at {home}")
sys.exit(1 if problems else 0)
