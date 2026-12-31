# Plan: the self-hosted PesaCast server

- **Status:** In progress, see [server-build.md](server-build.md).
- **Mockups:** [PesaCast server](https://claude.ai/artifact/YSQw2i8aEqphDhgG6Rht91) (private to its owner)
- **Date:** 2026-12-29
- **How it gets built:** [server-build.md](server-build.md)
- **Branch:** `feat/server-skeleton`

## What it is

**The name:** it is just PesaCast, the way Metabase is just Metabase on your own server. Where the parts must be told apart, use a plain description, not a brand: *PesaCast for Android*, *PesaCast for desktop*, *your PesaCast server* (small "s"). The admin, sign-in page and browser tab say only "PesaCast". The phone that gets M-PESA messages offers *Send to your server*; staff phones offer *Get shared payments*. It is not a gateway: it never touches money.

One program you run on your own server. It can hold many businesses, each with many M-PESA numbers. The phone that gets a number's messages sends its payments in. The server stores each one once, shows it in a web admin, and passes it on to everything that subscribes: other phones running PesaCast, computers, your own systems and scripts.

```
 Business: Mama Njeri Stores
 phone with till A ──┐                         ┌─> Phones with PesaCast that subscribe
 phone with till B ──┼─ HTTPS ─> server  ──────┼─> Computers with the PesaCast desktop app
 phone with till C ──┘      (Go + database)    ├─> Your systems (signed webhooks)
 Business: Kijani Pharmacy ... kept apart      └─> Scripts (API keys)
```

## Decided

- One server holds **many businesses**, and a business has many numbers. Businesses cannot see each other.
- Staff see payments on **real phones running the PesaCast app that subscribe to the server**. There is no staff web app and no browser push.
- It does **not** accept Safaricom's Daraja callbacks.

It fills two roles that exist today only as documentation: the receiver in `examples/webhook-receiver`, and the "Staff phones: planned" row in the Android app.

**It is for** a shop owner who can follow a Docker guide, and a developer who wants payments in their system without writing a receiver.

**It is not** a hosted service, a payment processor, or proof of payment. An SMS can be spoofed or late. The admin UI and the API docs must say so, as `docs/webhooks.md` does.

## Words

To add to `CONTEXT.md` when building starts.

| Term | Meaning |
|---|---|
| **Server** | The self-hosted part of PesaCast, in `server/`. |
| **Business** | The owner of numbers, payments, subscribers and people. Every record belongs to exactly one. |
| **Number** | One M-PESA number or till, fed by one phone. That phone has its own token and signing secret. |
| **Subscriber** | Something that gets a business's payments: a phone, a computer, a webhook or an API key. It gets only the numbers it was given. |
| **Person** | Someone who signs in to the admin: owner, manager or viewer. |
| **Delivery** | One payment going to one subscriber, with its attempts and result. |

## What the current apps dictate

The first release must work with the phone and desktop apps **unchanged**. I read their code for these.

1. **A wrong status code loses payments.** The phone deletes a payment on any `3xx`, and on any `4xx` except `401`, `403`, `408` and `429`. So on the ingest path the server answers:

   | Situation | Answer | What the phone does |
   |---|---|---|
   | Stored, or already stored | `200` | Done |
   | Test ping | `204`, not stored as a payment | Test passes |
   | Bad, revoked or unknown credentials, or clock off by over 5 minutes | `401` | Pauses, keeps its queue |
   | Setup unfinished, database down or disk full | `503` | Retries |
   | Too many requests | `429` | Retries |
   | Unknown `schema_version` | `200`, raw event kept and flagged in the UI | Done, nothing lost |
   | Not JSON, or can never be read | `400` | Drops it |

   A `404` for a mistyped path would also delete payments, so every unknown `POST` under `/in/` answers `401`. It never redirects.

2. **`(ref, time)` is not unique across several phones.** M-PESA gives both sides of a payment the same code, and the time comes from the SMS to the minute. If one of your phones pays another, both report the same `ref` and `time`. The server's key is therefore **`(business, ref, time, direction)`**. Phone and desktop copies of one payment still collapse into one. Fuliza repayments carry no time in the SMS, so two phones reporting the same one would be stored twice; accepted.

3. **The desktop only sends a bearer token**, does not sign, does not retry, and can send a batch. The server accepts a valid signature or the token. The phone and the desktop each have their own token, and one that has ever signed must keep signing, so a leaked phone token alone is not enough.

4. **An M-PESA message does not say which number it was sent to.** So one phone stands for one number. A phone with two SIMs would mix them; telling them apart needs Android work and is out of scope.

5. **The phone needs HTTPS with a trusted certificate**, and has one server slot. Someone already using a webhook points the phone at the server and adds their old URL as a subscriber.

6. **The phone only makes contact when a payment arrives**, so the server cannot tell a quiet till from a dead phone. An online state needs the Android change in release 3. Before that the admin shows only when the last payment came.

## Screens

| Screen | What it does |
|---|---|
| **First run** | Opens from a one-time setup link. Then one question per page: your account, then your business |
| **Businesses** | All of them, with today's total and anything that needs attention |
| **Payments** | Live list, search, filters, today by hour and by number, CSV. A payment shows who got it and "Send again" |
| **Numbers** | Each number, its phone and when it was last heard from. Add by QR code, rename, pause, replace the phone, remove |
| **Subscribers** | Phones, computers, webhooks, API keys: what each gets and whether it is getting it |
| **People** | Invite by link, change role, make a reset link, sign out everywhere, remove |
| **Your account** | Name, email, passkeys, password, two-step sign-in, recovery codes, where you are signed in |
| **Settings** | Public address, how long to keep payments, backup, activity log, version |

**In the Android app:** first launch asks what the phone should do, *Catch payments* or *Get shared payments*. A subscribed phone scans a code, checks what it is joining, then shows a live list and an alert for each payment. It also shows clearly when it is not connected or was removed. A phone that only subscribes needs no SMS permission.

**Roles** ([ADR-0039](../adr/0039-server-roles.md)): the *owner* runs the whole server; a *manager* looks after the businesses or numbers they are given; *finance* sees and exports the same figures; a *viewer* sees money that came in lately. Staff who only need to see payments need no account, just a subscribed phone. Balances and money going out are hidden from a subscriber unless switched on. A hidden balance is left out, never sent as zero.

## Accounts and sign-in

The server sends no email or SMS, so nothing here depends on either. Codes by SMS are also a poor fit: the phones involved are the ones reading messages.

**Ways to sign in**

| Way | What happens |
|---|---|
| **Passkey** (offered first) | Fingerprint, face or screen lock. It proves both the device and the person, so no code is asked for |
| **Email and password** | Always kept as the way back in. Asks for a code as well when two-step sign-in is on |
| **Two-step sign-in** | A 6-digit code from any authenticator app. Turning it on gives 10 recovery codes, each usable once |

Setup offers a passkey straight after the account is made, and it can be skipped. An owner can require a passkey or two-step sign-in for owners and managers. Someone who has neither must set one up at their next sign-in, not be locked out.

**Getting back in**

| Lost | Way back |
|---|---|
| Password | Sign in with a passkey, then set a new one. Or an owner makes a reset link |
| Phone with the authenticator | A recovery code. Or an owner turns two-step off for that person |
| Passkey | Password, then add a new passkey |
| Everything, and another owner exists | That owner makes a reset link and, if needed, turns two-step off |
| Everything, and you are the only owner | `pesacast-server reset-owner` on the server. Whoever controls the server controls PesaCast, so this adds no new risk |

The admin tells a lone owner without recovery codes that the server is their only way back.

**Rules**

- **Reset links** work once, end after 24 hours, and are passed on by hand. They set a new password and end every session. They do **not** turn two-step off, so a leaked link alone is not enough. A new link cancels the old one.
- **Only owners** make reset links or turn off someone's two-step. A manager who could would be able to take over an owner's account.
- **There is always one owner.** The last one cannot be removed, or made a manager.
- **Confirm it's you:** a passkey, or password and code, within the last 10 minutes is needed to download a backup, change the public address, see or replace a secret, make an API key, change a role, or change how you sign in.
- **Sessions** end after 30 days unused, or 90 days in all, or sooner if an owner chose that ([ADR-0043](../adr/0043-owners-decide-how-long-sign-ins-last.md)). People see where they are signed in and can end any of them. A new password ends all the others. Removing a person ends theirs at once.
- **Guessing** is slowed per account and per address, never by locking the account, which would let a stranger shut an owner out. Wrong email and wrong password give the same answer.
- **The activity log** records sign-ins, failures, and every change to how someone signs in. The next sign-in shows a notice about such a change, since there is no email to send.

**Passkeys belong to the web address.** Browsers tie each one to the domain it was made on, and do not allow them on a bare IP address. So:

- Changing the server's domain ends every passkey. The Change address page says how many people that affects.
- Restoring a backup on another domain has the same effect. Passwords still work.
- On an IP address, passkeys are hidden and the reason is given.

## Technical choices

| Part | Choice | Why |
|---|---|---|
| Language | Go 1.26 or newer | The current SQLite and migration libraries require it. This machine has 1.24.3; Go can fetch the newer toolchain itself |
| Shape | One binary with the UI inside, one Docker image | "Download, run, open the page" |
| HTTP | Standard library `net/http` | Its router now does methods and path values; no framework needed |
| SQLite (default) | `modernc.org/sqlite` | No C compiler, so builds for amd64 and arm64 stay simple |
| Postgres | `jackc/pgx/v5` through `database/sql` | Same code path as SQLite |
| Migrations | `pressly/goose/v3`, one embedded folder per database | Run at start; both folders tested |
| Live admin pages | Server-sent events | One-way, works through proxies, no extra library |
| Passwords | Argon2id (`golang.org/x/crypto`) | |
| Passkeys | `go-webauthn/webauthn` v0.18.2 | Maintained; needs Go 1.26, which we already require |
| Two-step codes | Our own, from RFC 6238, tested with its published examples | About 30 lines of standard library. A code cannot be used twice |
| Subscribed phones | One WebSocket the app keeps open from its foreground service (`coder/websocket`) | Payments arrive at once with no Firebase account and nothing passing through Google. The app already runs such a service |
| UI | React 19, Vite, TanStack Router and Query, Tailwind 4, `@ui-sdk/react` | As you asked; Query handles loading and refresh |

### Storage

One set of queries that works on both, with separate migrations. **One shared test suite runs against both** in CI; a feature is not done until it passes on each. Money is stored as whole cents and time as UTC. No feature may depend on only one database, except built-in backup, which is for SQLite; Postgres has its own tools.

Main tables: `businesses`, `numbers`, `senders`, `raw_events`, `payments` (unique on `business, ref, time, direction`), `payment_sources`, `subscribers`, `subscriber_numbers`, `deliveries`, `people`, `business_people`, `sessions`, `passkeys`, `two_step`, `recovery_codes`, `invites`, `reset_links`, `pairing_codes`, `activity`, `settings`.

Every table that holds business data has a `business_id`, and every `Store` method that reads or writes it takes one. The shared tests check, for each method, that one business cannot reach another's records.

A subscribed phone acknowledges each payment. After a break it is sent everything it has not acknowledged, for up to 7 days.

A payment and its deliveries are written in one transaction, so a crash cannot store a payment and forget to send it. Outgoing webhooks reuse the phone's envelope, headers and `v1=` signature, so receivers written for the phone keep working. One difference: the `Idempotency-Key` also includes the direction, or a transfer between two of your own numbers would be stored once instead of twice. Retries back off for 24 hours, then stop and show a warning.

The first release runs as a single process. Several copies sharing one Postgres is out of scope.

### UI

- **ui-sdk is beta** (`0.1.0-beta.26`, several releases a month). Pin exact versions, and wrap each part we use in `server/ui/src/components/ui/` so a breaking change touches one file.
- **BoardUI is inspiration, not a dependency.** Its free parts are MIT but built on React Aria, a second behaviour layer beside ui-sdk. Its dashboard, team and settings templates are paid, and their licence forbids publishing the source in a public repository, which this is. We take its look and write our own: white cards with 16 px corners and a soft shadow on a light grey page, medium-weight type, small coloured labels for status, and a small chart beside the main number. Surfaces are neutral greys. The logo's green, a little darker so that white text is readable on it, marks what you can act on: the main button, links, the current tab. Surfaces never take a green tint.
- **One narrow, centred column.** Every page is a single 600 px column centred on the window, with the menu above it as one soft tab bar. The business name switches business; your name opens your account. A viewer has one page, so sees no menu. It is the same on a phone. No page gets a wider exception. Lists are two-line rows in a card, not tables, and nothing scrolls sideways. Revisit the top menu if a business ever has seven or more sections.
- **Colour carries meaning.** Green is for actions, money received and things that work. Amber and red are for problems, always with words. M-PESA numbers and people have no colour of their own, so nothing competes with status. Amounts are plain: `+` for money in, a grey `−` for money out.
- **The Payments page leads with the newest payment**: the amount, who sent it, and which phones, computers and systems have it. Today's total sits beside it and says when a number is offline and not counted. Then come problems as one-line rows, earlier payments, and last a chart by hour against the same day last week, with what each number received. Search replaces all of it.
- The plain wording of the Android app. Light and dark. Works at phone width.

- **The original logo is on every web screen**: beside the business name, and above the sign-in and setup forms. A one-colour version of its rings shows status: it pulses while the server waits for something, and ripples once when something arrives.
- **Copy is short.** One idea per line, the button says what happens, and the page never explains what the reader can already see. Warnings about losing payments or access always stay.
- **Four moments get care:** a new payment (the row grows in, the total rolls over), a number coming back with what it missed, the first payment ever, and an exact code search that answers "Payment received". Everything else is plain. All motion stops with reduced motion on, and nothing makes the user wait.

## Security

It holds financial data and faces the internet, so these belong in the first release.

- **First run:** creating the owner needs a one-time setup link, printed when the server starts, so a stranger who finds the address first cannot claim it. The code sits after the `#`, so it stays out of proxy logs. Opened without the link, the page asks for the code; `pesacast-server setup-link` prints a new one.
- **Secrets:** API keys, sessions, reset links, recovery codes and connection tokens are stored as hashes. Signing secrets and two-step secrets must be readable, so they are encrypted with a key kept outside the database. **Losing that key means reconnecting every phone and setting up two-step sign-in again**, so backup instructions cover both.
- **Sign-in:** `HttpOnly`, `Secure`, `SameSite=Lax` cookies, CSRF protection, slow-down after failures. See [Accounts and sign-in](#accounts-and-sign-in).
- **Outgoing webhooks** go where an admin points them. No redirects; link-local and cloud metadata addresses are always refused; private addresses need a setting.
- **Logs** hold sizes and ids, never names, amounts, tokens or bodies, with a test like Android's.
- **Businesses are kept apart** in the store, not only in the UI, with tests for every method.
- **Pairing codes** work once and end after 10 minutes. The phone swaps the code for its own token, so a photo of an old code is useless. The phone shows the server address and business before it joins.
- **Removing a subscribed phone** cuts it off at once and tells the app to delete the payments it holds. A phone that is offline deletes them only when it next connects.
- **Alerts** show on the lock screen. The phone's owner can hide the name and amount.
- **Retention:** raw events 30 days, payments kept until the owner sets a limit.

## Running it

- **Docker Compose** with two examples: SQLite, and Postgres. Both include Caddy for HTTPS.
- **No domain or public address?** A guide for Cloudflare Tunnel, which suits a computer in a shop.
- **Single binary** for Linux and macOS.
- Commands: `serve`, `number add`, `setup-link`, `reset-owner`, `backup`, `restore`, `version`.

## Repository

Everything lives in `server/`. The folders are listed in [server-build.md](server-build.md#parts-of-the-server).

Also: a `pesacast-server` package so Changesets versions it apart from the apps, a `server` commit scope, CI jobs for Go, UI and both databases, and an image on GHCR.

## Order of work

Seven releases, each usable on its own, after a short round of experiments: receive and store, admin, phones, accounts, systems, computers, ready for others. [server-build.md](server-build.md) has the pull requests, tests and "done when" for each.

## Decisions to record as ADRs

- **0018** Add a self-hosted server: scope, single binary, no hosted service.
- **0019** Two databases behind one store, and the `(business, ref, time, direction)` key.
- **0020** Server trust boundary: businesses kept apart, credentials, first-run code, encryption key.
- **0021** Sign in without email: setup link, passwords, sessions, slowed guessing.
- **0022** Backups: nightly on the same disk, the key kept apart, restore from the command line.
- **0023** Webhooks and the public API.
- **0024** Pairing by QR code, and phones that subscribe over a WebSocket without Firebase.
- **0042** Stronger accounts: passkeys, two-step sign-in, and who can let whom back in.
- **0028** Assistants that read payments, planned in [server-assistant.md](server-assistant.md).

## Risks

- **Battery savers can close the connection** on some Android phones, and alerts would then come late. The app already guides people through this for SMS. If it is not enough, Firebase can be added as an optional extra. Tested before anything is built on it, in release 0.
- **iPhones cannot subscribe**, because PesaCast is an Android app. Those staff would need the admin's Payments page.
- **Passkeys end when the domain changes.** Choose the final address before inviting people; the install guide says so.
- **ui-sdk** could change under us. Wrappers limit that; the desktop app already uses Base UI, which is the fallback.
- **SQLite** allows one writer at a time. That is ample for shops, but should be measured in release 0, not assumed.
- **The Android app is still untested on a real phone over Bluetooth.** The server does not depend on Bluetooth, but release 1 needs a real phone anyway.

## Still open

1. Can one phone subscribe to several businesses? Planned: one at first, with storage that allows more later.
2. Can one phone both catch payments and subscribe? Planned: yes, the first-launch choice can be changed later.

## Sources

[Passkeys and domains](https://web.dev/articles/webauthn-rp-id) · [where passkeys work](https://chromium.googlesource.com/chromium/src/+/main/content/browser/webauth/origins.md) · [go-webauthn](https://github.com/go-webauthn/webauthn) · [ui-sdk](https://ui-sdk.dev/docs/react/llms.txt) · [BoardUI](https://www.boardui.com/llms.txt) and its [licence](https://www.boardui.com/license) · [TanStack Router](https://tanstack.com/router/latest/docs/installation/with-vite) · [goose](https://github.com/pressly/goose) · library versions from the Go and npm registries on 2026-12-29
