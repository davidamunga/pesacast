# Build plan: the PesaCast server

- **Status:** In progress. Releases 1, 2 and 5 are built, and most of 7. 5 came before 3 and 4, because developers were asking for it.
- **Date:** 2026-12-29
- **Read first:** [server.md](server.md), which says what it is and why. This says how it is built, in what order, and how we know each part works.
- **Screens:** [the mockup](https://claude.ai/artifact/YSQw2i8aEqphDhgG6Rht91) (private to its owner)

## The path in one page

Each release is usable on its own. Stop after any of them and what exists still works.

| | You can now | Pull requests |
|---|---|---|
| **0. Try the risky parts** | Trust the plan | None: throwaway code, answers written down here |
| **1. Receive and store** | Point today's phone at your own server and keep every payment | 3 |
| **2. Admin** | See payments arrive in a browser | 4 |
| **3. Phones** | Give staff phones live payment alerts, set up by QR code | 4 |
| **4. Accounts** | Invite people, use passkeys and two-step sign-in, get back in | 3 |
| **5. Systems** | Send payments to your own software | 2 |
| **6. Computers** | Get payments on the desktop app from anywhere | 1 |
| **7. Ready for others** | Let someone else install it from the guide | 3 |

**First version worth telling people about: the end of release 3.** One owner, many businesses, staff phones that alert. Releases 5 and 6 depend on 3 but not on 4, so they can move ahead of it.

## What reading the code changed

These were wrong or missing in the first draft, and shape the build.

1. **Today's phone never says "I'm still here".** It only contacts the server when a payment arrives. A quiet till and a dead phone look the same, so "Offline since 1:24 PM" cannot be shown for an unchanged phone. Until release 3 the admin says *Last payment 1:23 PM* and never "offline" or "connected". From release 3, a phone set up by QR code keeps a connection open, and only those phones get an online state.
2. **A balance cannot simply be hidden.** `balance` is required in the payload schema and in the desktop's Rust model. Sending `0` would be a lie. It becomes optional: left out when hidden. This changes the wire format, so it needs `docs/protocol.md`, the schema, the desktop model and an ADR. Phones still always send it.
3. **`<ref>@<time>` loses payments for a business with two numbers.** When one of your numbers pays another, both sides share that key. Our reference receiver, the desktop's memory and its database all key on it, and would keep only one side. The server's own webhooks use `<ref>@<time>@<direction>`, and the other three are changed to match in releases 5 and 6.
4. **A power cut can lose a payment the phone already deleted.** SQLite's usual fast setting can drop the last writes. The phone deletes its copy as soon as we answer `200`, so we run SQLite with `synchronous=FULL` and answer only after the commit.
5. **The phone shows the first line of an error answer** (up to 100 characters). So a `401` says what to do: *This phone's clock is wrong. Turn on automatic date and time.*
6. **A phone and a desktop may both send for one number**, and only the phone signs. "Must keep signing" therefore belongs to each sender's credentials, not to the number.

7. **Go's own router can lose payments.** It answers a doubled slash with a redirect and a trailing slash with `404`, and the phone drops the payment for either. The app tests an address before switching it on, so this can only happen to one that worked before, for example after a change to the server or its proxy. `/in` is matched before the router. Found in release 0.

## How a payment moves

```
phone ── POST /in/{number} ──> check sender ──> one transaction ──> 200
                                                 ├ keep raw message
                                                 ├ save payment, or note it is a repeat
                                                 └ add one delivery per subscriber
                                                          │ after commit
                              ┌───────────────────────────┼─────────────────────┐
                        admin pages                 phones, computers        webhooks
                     (server-sent events)             (WebSocket)          (signed POST)
```

- The answer never waits for a delivery.
- **The deliveries table is the queue.** Nothing important lives only in memory, so a restart picks up where it stopped.
- **Catching up needs no special code.** A phone that reconnects is sent its unfinished deliveries, oldest first, and confirms each one.
- A paused number still stores and shows its payments. Their deliveries are held, then sent on resume.

## Parts of the server

```
server/
  package.json              pesacast-server: version, UI dependencies, scripts
  go.mod
  cmd/pesacast-server/      serve, setup-link, reset-owner, backup, restore, version
  internal/
    config/                 settings from environment, checked at start
    store/                  all SQL; the only package that touches the database
      migrations/{sqlite,postgres}/
    payment/                payload parsing, cents, time, identity
    ingest/                 /in/ and its status rules
    deliver/                queue, retries, webhook sender
    live/                   WebSocket for phones and computers, events for the admin
    pair/                   one-time codes
    auth/                   passwords, sessions, passkeys, two-step, permissions
    api/                    admin and public HTTP handlers
    secret/                 encryption of signing and two-step secrets
  ui/                       React app; its build is embedded in the binary
  deploy/                   Dockerfile, and one Compose file: Caddy or Cloudflare Tunnel, SQLite or Postgres
```

`payment` imports nothing else of ours, and `store` only `payment` and `secret`. `ingest` never imports `deliver`: it commits, then sends a wake-up.

### One set of SQL, not two

`server.md` first planned two store implementations. Both databases understand the same `ON CONFLICT`, `RETURNING` and joins we need, so there is **one implementation** with a small helper for placeholders. Only migrations are written twice. Search text is lower-cased in Go and stored, because the two databases compare accented letters differently.

**One writer.** Everything waiting to be written goes into one commit, and each sender is answered only after it. On a very slow disk this cut the wait from tens of seconds to under one. See [the results](#sqlite).

**One process only.** Two copies would both send every webhook. The server takes a lock at start (a file for SQLite, an advisory lock for Postgres) and a second copy refuses to start.

### Tables

All ids are random text with a prefix (`num_…`, `pay_…`). Money is whole cents, time is UTC milliseconds. "Today" means Nairobi time, with the zone data built in.

| Table | Holds | Rules that matter |
|---|---|---|
| `businesses` | Name, `last_seq` | |
| `numbers` | Business, name, M-PESA number, paused, removed | Removed ones stay, so past payments keep their label |
| `senders` | Number, token hash, encrypted secret, `must_sign`, device, last heard, revoked | One per phone or desktop feeding a number. Replacing a phone adds one and revokes the old |
| `raw_events` | Body, sender, result | Deleted after 30 days |
| `payments` | Business, number, `ref`, time, direction, cents, party, balance, cost, `search`, `seq` | **Unique** on business, ref, time, direction |
| `payment_sources` | Which sender reported it, when | |
| `subscribers` | Business, kind, name, token hash or URL and encrypted secret, shows money out, shows balance, state | Kind: phone, computer, webhook, key |
| `subscriber_numbers` | What each one gets | Or "all, including new ones" |
| `deliveries` | Payment, subscriber, state, attempts, next try, last result | **Unique** on payment and subscriber. States: waiting, held, delivered, failed |
| `pairing_codes` | Hash, purpose, ends at, used | Purpose: sender or subscriber |
| `people`, `person_businesses`, `person_numbers` | Name, email, password hash, role, and which businesses and numbers they see | At least one owner, checked inside the transaction |
| `sessions`, `invites`, `reset_links` | Token hashes, end times | |
| `passkeys`, `two_step`, `recovery_codes` | Credentials; last code used | |
| `activity` | Who, what, when | Names as they were, no customers, amounts or secrets (ADR-0038) |
| `settings` | Public address, retention, sign-in rule | |

`seq` is a counter per business, raised in the same transaction as the payment. An ordinary database sequence would not do: on Postgres two payments can commit out of order, and a script reading "everything after 41" would miss one for good.

### Addresses

| Path | For | Signs in with |
|---|---|---|
| `POST /in/{number}` | Phones and desktops sending payments | Sender's token, and signature if it has ever signed |
| `POST /pair/check`, `POST /pair/claim` | A device showing, then using, a code | The code |
| `GET /connect` (WebSocket) | Phones and computers | Device token |
| `/api/…` | The admin UI. Private: it ships with its UI and may change | Session cookie |
| `/v1/payments`, `/v1/payments/{id}`, `/v1/numbers` | Scripts. Public: additive changes only | API key |
| `/healthz` | Docker, and uptime checks | Nothing; says only up or not |
| Everything else | The UI | |

One OpenAPI file, `docs/openapi/pesacast-server.yaml`, describes `/pair`, `/api` and `/v1`. The UI's TypeScript types are generated from it, and Go tests check real answers against it, as the repository already does for the webhook schema.

### The connection to phones and computers

Added to `docs/protocol.md`. JSON messages, one object each. Unknown types are ignored, so either side can be updated first.

| From | Message | Meaning |
|---|---|---|
| Device | `hello` | Protocol version, app version |
| Server | `welcome` | Business name, numbers, what this device may see |
| Server | `payment` | Delivery id and the payment. The app saves it, **then** confirms |
| Device | `ack` | Delivery ids now saved |
| Server | `number` | A till's phone went offline or came back |
| Server | `removed` | Delete everything and stop |

- The token travels in the `Authorization` header, never in the address.
- A phone set up to *catch* payments uses the same connection only to show it is alive. Payments still go by `POST`, because that path already has a tested queue.
- The server sends the keep-alive. A sleeping phone delays its own timers, but arriving data can wake it. Release 0 measures the interval. After a drop the app tries again after 1 second, then backs off to 5 minutes.
- A number shows offline after 10 minutes without a connection, so a tunnel or a restart does not raise an alarm.
- A removed device that connects later gets an explicit `removed` answer. A plain `401` never deletes anything, or a mistake on the server would wipe every phone.

### QR codes

For a phone that sends payments, built as [setup links](../adr/0044-setup-links.md) instead: the code is longer, and the page is on pesacast.com, so that the app can open it. The rest of this section is still the plan for computers.

The code holds `https://pay.example.co.ke/pair#K7QF2M9D`. Eight characters, no look-alikes, works once, ends after 10 minutes, wrong tries slowed per address. Opened in an ordinary camera app, that page explains how to use it. The part after `#` never reaches a log.

### Settings

| Variable | Default | |
|---|---|---|
| `PESACAST_PUBLIC_URL` | none; asked in Settings from PR 2.4 | `https://`, needed for QR codes and passkeys |
| `PESACAST_DATABASE_URL` | SQLite in the data folder | `postgres://…` to switch |
| `PESACAST_DATA_DIR` | `data` in the current folder; `/data` in Docker | |
| `PESACAST_SECRET_KEY_FILE` | `secret.key` in the data folder, made at first start | Back it up **apart from** the database |
| `PESACAST_LISTEN` | `127.0.0.1:8080`; `:8080` in the Docker image | This computer only, unless told otherwise |
| `PESACAST_TRUSTED_PROXIES` | none; this computer is always trusted | Whose word we take for a visitor's address |

If the database holds encrypted secrets and the key is missing or wrong, the server refuses to start and says so. It never makes a new key quietly.

---

## Release 0: try the risky parts

Four short experiments. Code is thrown away; results are written at the end of this file. **A bad result changes the plan before anything is built on it.**

| Question | How | If it fails |
|---|---|---|
| Does a locked phone get a payment within 5 seconds, all night, on a cheap Android? | A tiny app and server, 12 hours, on at least one Tecno or Infinix and one Samsung. Try keep-alives of 1, 4 and 9 minutes. Record battery used | Add Firebase as an optional wake-up, with no payment details in it. Changes ADR-0021 |
| Does the real phone app work against a Go server behind Caddy and behind Cloudflare Tunnel? | Test button, a payment, server off for an hour, wrong clock | Fix the rules in `ingest` |
| Do ui-sdk's parts do what the screens need? | Build Add a phone and Sign in: field, dialog, tabs, code input, switch | Base UI, which the desktop app already uses |
| Is SQLite fast enough with `synchronous=FULL`? | 20 payments a second, 5 subscribers each, on a small server with slow storage | Group commits, or suggest Postgres sooner. **It did, and now we group** |

**Needs from you:** the phones, and a domain name.

## Release 1: receive and store

**PR 1.1, the skeleton.** `server/` with Go 1.26 or newer, config, `serve` and `version`, `/healthz`, log rules and their test. `pesacast-server` in the pnpm workspace, `server` commit scope, CI job (`go vet`, `staticcheck`, `go test -race`, `govulncheck`). `CONTEXT.md` words, `AGENTS.md` commands. ADR-0018.

**PR 1.2, the store.** Migrations, tables needed so far, encryption key, single-process lock. One suite runs on SQLite and on a real Postgres in CI. ADR-0019.
- A test lists every store method and fails if one that takes business data has no "another business gets nothing" case. New methods cannot skip it.

**PR 1.3, ingest.** `/in/`, signature check, status rules, `pesacast-server number add` to create a number from the command line, Dockerfile and Compose files. ADR-0020.
- The database belongs to one process, so `number add` makes a short visit while the server runs: it may add rows, but not store payments or change tables.
- Delete raw messages after 30 days.
- One test per row of the status table in `server.md`, plus: any other path starting `/in`, including `/in/x/` and `//in/x`, gives `401` and never `404` or a redirect; the signature example from the Android tests; phone and desktop copies become one payment; a transfer between two of your numbers becomes two; a payment with a missing `ref` is kept raw and flagged, not dropped.
- Kill the process between commit and answer, send again: one payment.

**Done when** today's phone app, unchanged, passes its test and a real payment is stored once on each database.

## Release 2: admin

**PR 2.1, sign-in.** Setup link, first owner, password sign-in (Argon2id), sessions, slowed guessing, `setup-link`, `reset-owner`. Limits on requests to `/in` too, answered with `429`. Cross-site requests are refused with Go's own `http.CrossOriginProtection`. `api` and its OpenAPI file, which tests check every answer against. ADR-0021.

**PR 2.2, the look.** React app embedded in the binary. Colours, type, light and dark, logo rings, the wrapped ui-sdk parts, page frame with top menu, sign-in and setup screens. TypeScript types generated from the OpenAPI file, with a CI check that they are current. The sign-in page says so when it is opened without HTTPS, where the cookie cannot work. A strict content security policy from day one, with a new nonce for each page, which ui-sdk needs.
- The logo's moving rings wait for PR 2.3, the first page that has a use for them.
- Pages are tested in Chromium, Firefox and WebKit, the engine of Safari. On 29 December 2026 they were also tried in Safari on a simulated iPhone: signing in, live payments, a payment that came while it was locked, and both downloads. **Before release 2:** try them with a screen reader.

**PR 2.3, Payments.** The page, one payment, search, filters, CSV, live updates. The live event carries only "something changed"; the page then asks again, so permissions are checked in one place.
- States: loading, empty, first payment, nothing found, connection lost.
- CSV cells that start with `=`, `+`, `-` or `@` are made harmless, since names come from strangers.
- A day is a day in Kenya, wherever the page is opened.
- Search is a `POST`, and what is searched for stays out of the page's address: it is often a customer's name, and proxies log addresses.
- Only money that came in can answer a code search with *M-PESA message received*.
- Who got a payment waits for release 3.

**PR 2.4, Businesses, Numbers, Settings, Your account.** The top menu. Adding a number shows the address, token and secret to copy by hand, until release 3 replaces that with a QR code. Rename, replace, remove. 7 and 30 day periods.
- Built. **Settings** has the backups, the key, the public address and the version. How long to keep payments stays in PR 7.1, and the activity log came before the stronger accounts release ([ADR-0038](../adr/0038-server-activity-log.md)).
- **Backup and restore moved here from PR 7.1**, because a server that holds real payments should not wait for them. See ADR-0022.
- **Pause moves to release 3.** It only holds deliveries, and there are none before that, so the button would do nothing.
- A new phone replaces the old one at its first contact, not before. A replacement that is never finished loses nothing.
- The token and secret are in the page's memory only. Whoever closes it too early starts *Connect phone* again and gets new ones.
- Numbers say when the phone last made contact, and never that it is offline. It makes contact only when a payment arrives.
- A week or a month ends with today, and is compared with the time before up to the same moment.

**Done when** a new person goes from `docker compose up` to a payment on screen, by following only the README.
- Tried on 29 December 2026 from a fresh clone, with Docker and an Android 16 emulator: it works. A simulated M-PESA message was on the page about 2 seconds after it was sent. Payments sent while the server was down arrived after it started, once each. A replaced phone keeps what it could not send and says why.
- Still to try: a real phone, a real M-PESA message, and a real domain with its certificate.

## Release 3: phones

**PR 3.1, server side.** Codes, `/pair`, `/connect`, deliveries for phones, online state. Subscribers screens. `balance` becomes optional in the desktop model. ADR-0024.
- Tests: connection cut between save and confirm (sent again, shown once); offline for an hour; removed while offline; two connections with one token (newest wins); a code used twice at the same moment (one succeeds).

**PR 3.2, Android: choose and pair.** The first-launch question, scan or type a code, check and join. *Send to your server* fills the existing server settings through the same test-before-enabling step as today, so that safety rule stays in one place.
- Scanning uses ZXing, which works without Google Play services. Camera permission is asked for only on tapping Scan, and typing the code always works.

**PR 3.3, Android: get shared payments.** The connection inside the existing service, a list separate from the phone's own payments, alerts, Settings, *not connected*, *removed*.
- Kept apart on purpose: a payment received from the server must never be sent back to it.
- Uses the WebSocket library already in the app. A test proves it refuses a certificate for the wrong name.
- The phone needs neither SMS nor Bluetooth permission for this.

**PR 3.4, Android: show the catching phone is alive.** It opens the same connection. The admin can now say *Offline since…*, and staff phones *Payments may be missing since…*. The admin part is done without a connection: see [ADR-0045](../adr/0045-phone-check-ins.md).

**Before release:** redraw the 13 phone screens in the current look.
**Done when** a locked second phone alerts within 5 seconds, catches up after an hour in flight mode, and does both on the phones from release 0.

## Release 4: accounts

**PR 4.1, stronger sign-in.** Built, with the owner's rule ([ADR-0042](../adr/0042-server-more-than-a-password.md)): passkeys, two-step codes, recovery codes, *Confirm it's you*. Passkeys were tested in Chrome with a made-up fingerprint reader, not yet on real devices.
**PR 4.2, people.** Built: the roles and what each can see ([ADR-0039](../adr/0039-server-roles.md)), invites, reset links, signing someone out and the last-owner rule ([ADR-0040](../adr/0040-server-invites.md)), and the pages, with shared devices and the reminder about phones ([ADR-0041](../adr/0041-server-shared-devices.md)).
**PR 4.3, what is left.** The changed-sign-in notice, and an offer of a passkey right after setup. The activity log page is built (ADR-0038).
- Recovery codes: *Done* stays off until they are copied, downloaded or ticked as saved.

**Done when** every row of "Getting back in" has a test, a manager cannot take over an owner by any route, and passkeys work on a real iPhone, Android phone, Mac and Windows PC.

## Release 5: systems

**Built.** What differs from the plan below is in [ADR-0023](../adr/0023-server-webhooks-and-api.md).

**PR 5.1, webhooks.** Same envelope, headers and signature as the phone, plus optional `business` and `number`. `source` and `device_id` stay those of the phone, because strict receivers accept only the values they know today.

| Your system answers | What happens |
|---|---|
| `2xx` | Delivered |
| `408`, `429`, `5xx`, no answer | Tried again: 5 s, doubling to 15 min, for 24 hours. Then it stops and warns |
| `401`, `403` | Pauses, keeps the queue |
| Other | That payment is marked failed, the rest go on |

- In order for each system; one slow system never delays another or any phone.
- The address is checked **when connecting**, not only when saved, so a name that later points inside your network is refused.
- Update the reference receiver to the three-part key. Attempts page and *secret replaced* need drawing.

**PR 5.2, API.** Keys, `/v1`, limits per key, and pages by `seq`: *give me everything after 41*.

**Done when** the reference receiver, off for an hour, ends with every payment exactly once.

## Release 6: computers

**PR 6.1.** The desktop app connects by address and code. Payments go through `ingest.rs` like every other source. Its memory and database key gain `direction` (the local database is migrated, keeping its rows), and `balance` becomes optional.

**Done when** the desktop shows a payment from another network, and a payment arriving by both Bluetooth and server appears once.

## Release 7: ready for others

**PR 7.1, looking after data.** Payment limits by age. Backup and restore were built in PR 2.4.
**PR 7.2, releasing.** Images for amd64 and arm64 on GHCR, binaries for Linux and macOS, signed checksums, *a new version is out* (no usage data sent).
**PR 7.3, guides.** Built: [setup](../server/setup.md) and [integration](../server/integrate.md). Docker, Cloudflare Tunnel, updating, moving house. Website pages. The guides warn against putting `/in/` behind a login page or a redirect, because **the phone deletes a payment that is redirected**.

Then a security review by someone who did not build it, and fixes.
**Done when** someone else installs it from the guide while we watch and say nothing.

---

## How it is tested

| Kind | What | When |
|---|---|---|
| Store | One suite, both databases | Every PR |
| Contracts | Webhook schema, OpenAPI, signature examples shared with Android and the receiver | Every PR |
| Hostile | Wrong business, wrong role, replayed, oversized, broken input. Fuzzing on the payload parser | Every PR |
| Whole path | Real binary, fake phone in, fake webhook and fake subscriber out, with restarts between | Every PR |
| Screens | Playwright at 1280 and 390, light and dark, with an accessibility check, in Chromium, Firefox and the engine of Safari | Every PR from release 2 |
| Upgrade | Start from the previous release's database | Every release |
| Real phones | A written list, with who tried it and on what | Releases 1, 3 and 6 |

## Rules for every pull request

- Under about 800 changed lines of our own code, or split it.
- Phone and desktop apps from before the change keep working. The server must accept every released app; apps ignore what they do not know.
- Changeset, docs and ADR in the same PR as the change.
- A database change only adds. Removing a column waits one release, so going back one version works.
- A screen that is not drawn yet is drawn before it is built.

## Decisions I made that you may want to change

| Decision | Instead |
|---|---|
| Viewers see money in for 8 days, **not** money out, balances or totals (ADR-0039) | Show everything to every signed-in person |
| A phone or computer that stays away keeps waiting payments for 7 days | Longer; costs only storage |
| New subscribers start with the next payment, not past ones | Send today's payments on joining |
| Both sides of a transfer between your own numbers are kept, and the received side counts in the day's total | Detect and leave out of totals |
| Android and desktop share one version number, the server has its own | One number for everything |

## Release 0 results

Run on 2026-12-29 on an Apple silicon Mac and an Android 16 emulator. The test code is in `experiments/`, not committed.

| Question | Answer |
|---|---|
| Locked phone, all night | **Open: needs real phones.** Good signs on the emulator, below |
| Today's app against a Go server | **Yes, through Cloudflare Tunnel.** Caddy tried with requests made by hand, not with the app |
| ui-sdk | **Yes**, for the parts tried |
| SQLite with `synchronous=FULL` | **Yes, if commits are shared.** Changed the design |

### SQLite

20 payments a second with 5 subscribers each. Slow disks were made by limiting writes per second in Docker. Time for the server to answer, 99th percentile:

| Disk | One commit per payment and per confirmation | Confirmations grouped | Everything grouped |
|---|---|---|---|
| This Mac | 0.009 s | 0.008 s | not run |
| 400 writes/s | 0.007 s | 0.011 s | not run |
| 100 writes/s | 2.6 s | 2.5 s | **0.7 s** |
| 40 writes/s | 10.4 s | 31 s | **0.7 s** |

- The phone gives up on a request after 10 seconds, so without grouping a very slow disk would cause repeats, which make it slower still.
- **Decision:** one writer. It puts everything waiting into one commit, and answers each sender only after that commit.
- Every payment was stored in every run. The one-hour power-cut case is not tested: only that the setting is on.
- Runs lasted 10 to 12 seconds, with up to 100,000 older payments on the Mac and 5,000 to 30,000 on the slow disks.

### Today's phone app

The current debug build, unchanged, on an emulator, with simulated M-PESA messages.

| Case | What happened |
|---|---|
| Test button, then a payment | Worked, signature accepted |
| `503`, then well again | Kept, delivered 6 seconds later |
| Server stopped, then started | Kept, delivered |
| Clock 20 minutes wrong | Our `401`, kept, delivered once the clock was right |
| `401` | Paused and kept |
| Redirect | **Payment dropped**, shown as "Not sent" |
| Server off for one hour | Three payments waited on the phone. All arrived 13 minutes after the server came back, once each |

**A trap found:** Go's own router answers `//in/x` with a redirect and `/in/x/` with `404`. The phone drops the payment for either. `/in` must be handled before the router sees it.

Caddy and Cloudflare Tunnel both answer `502` when the server is down, which the phone retries. WebSockets work through both.

### Staying connected

On the emulator, screen off and sleep forced on:

- Android lists the app as allowed on the network while asleep, because of its foreground service. No Firebase was needed.
- Payments usually arrived within 0.3 seconds. After the server cut the connection, the sleeping phone was back in about 6 seconds, 5 of them my app's own first wait. That wait is now 1 second.
- A server with a certificate for another name was refused.

**Quick run on a real Nokia G21 (Android 12)**, on Wi-Fi, plugged in by USB, screen off, sleep forced, a payment every 5 seconds for about two and a half minutes: every payment due arrived, the slowest in 1.0 second. The line was cut twice and the phone was back within about 2 seconds. The keep-alive intervals were not tested, because payments came more often than they do.

**What neither of these can show:** a phone maker's battery saver closing the app, a processor that is really asleep, mobile data, and battery use. Release 3 stays blocked on the overnight run.

### ui-sdk

Sign in and Add a phone, built with field, input, code input, dialog, switch, tabs and button. At 1280 light and 390 dark in Chromium: arrow keys, Escape, focus staying in the dialog and returning, pasting `123 456`, and a double press adding only one phone all worked. The accessibility checker found nothing.

- It adds its own styles, so our strict security policy blocks them unless each page gets a one-time nonce. ui-sdk supports this and it passed. The server must write a new nonce into the page each time.
- The test page is about 145 KB compressed.
- Not tried: Safari, Firefox, screen readers, menus.
