# AGENTS.md

PesaCast mirrors M-PESA SMS transactions from an Android phone to a desktop app.
Read [CONTEXT.md](CONTEXT.md) for vocabulary and [docs/architecture.md](docs/architecture.md) for the data flow.

## Layout

| Path | What | Stack |
|---|---|---|
| `android/` | Intercepts SMS, parses, serves transactions to the desktop | Kotlin, BLE GATT server |
| `desktop/` | Receives, notifies, stores, re-broadcasts | Tauri 2 (Rust) + React/TypeScript |
| `server/` | Self-hosted server, in progress (see [ADR-0018](docs/adr/0018-self-hosted-server.md)) | Go, with React pages in `server/ui/` |
| `docs/adr/` | Architecture decision records | Markdown |
| `site/` | The public website and docs (see [ADR-0026](docs/adr/0026-website-with-astro.md)) | Astro, Markdown, CSS |
| `.changeset/` | Pending version bumps | Changesets |

## Commands

```bash
pnpm install                                   # repo root
cd desktop && pnpm exec tsc --noEmit           # type-check frontend
cd desktop && pnpm test                        # frontend unit tests (vitest)
cd desktop/src-tauri && cargo test             # Rust tests
cd desktop/src-tauri && cargo check            # fast compile check
cd android && ./gradlew :app:compileDebugKotlin   # compile Android
pnpm lint                                      # eslint + tsc + rustfmt + clippy
cd android && ./gradlew :app:lintDebug         # Android lint
cd android && ./gradlew :app:testDebugUnitTest # Android unit tests (parser, BLE framing, WiFi auth)
cd desktop && pnpm tauri dev                   # run desktop app
pnpm --filter pesacast-server test             # server tests (Go 1.26, fetched by Go itself)
pnpm --filter pesacast-server test:postgres    # the same on SQLite and a temporary Postgres (needs initdb)
pnpm --filter pesacast-server test:docker      # the setup guide in Docker, with SQLite, Postgres and Caddy (needs Docker)
pnpm --filter pesacast-server lint             # gofmt, vet, staticcheck, known vulnerabilities
pnpm --filter pesacast-server dev              # run the server on 127.0.0.1:8080
pnpm --filter pesacast-server lint:ui          # its pages: eslint, tsc, types match the OpenAPI file
pnpm --filter pesacast-server build:ui         # build the pages; the Go build puts them in the binary
pnpm --filter pesacast-server test:ui          # the pages in a real browser (run build:ui first)
pnpm --filter pesacast-server test:ui:quick    # the same in one browser, which is enough until CI runs them all
pnpm --filter pesacast-site build              # build the website (site/dist)
pnpm --filter pesacast-site dev                # run the website locally
python3 site/check.py                          # check the built site (run the build first)
python3 site/live.py http://localhost:8787     # compare a running copy with the build (`pnpm --filter pesacast-site host`)
pnpm --filter pesacast-site test               # the built site in real browsers
pnpm test:scripts                              # tests for scripts/setup-phone.sh (fake adb and curl, no phone)
```

Run the commands for every side you touched before saying work is done. Say plainly what you did not run.

To keep the computer usable while you work:

- While you change something, run only its tests: `go test ./internal/store -run TestX`, `test:ui:quick manage.spec.ts`, `./gradlew :app:testDebugUnitTest --tests '*Ble*'`. Run everything once, at the end.
- `test:postgres` also runs everything that `test` does. Run one of them, not both.
- Leave the other browsers to CI, unless you change something that depends on the browser.
- Do not run browser tests, Go tests and builds of several parts at the same time. They then take longer together, and tests with a time limit can fail by chance.

## Conventions

- Branch off `main`; never commit to `main` directly. One concern per commit.
- [Conventional Commits](https://www.conventionalcommits.org/), enforced by commitlint (local `commit-msg` hook and CI, which also checks the PR title): `feat(android): …`, `fix(desktop): …`, `docs: …`. Allowed scopes: `android`, `desktop`, `server`, `ble`, `wifi`, `docs`, `ci`, `deps`, `release`. Subject in lower case, header ≤ 100 chars.
- User-visible change → add a changeset (`pnpm changeset`). Versions are synced to Android and Cargo by `scripts/sync-android-version.mjs`; do not edit version numbers by hand.
- Parser changes: add the real SMS body (with names/numbers anonymised) to `MpesaParserTest` first.
- User-facing text on Android goes in `strings.xml`, colors in `colors.xml`. No hardcoded literals in Kotlin.
- A change that alters a decision, a trust boundary, or the wire format needs an ADR (see below) and an update to [docs/protocol.md](docs/protocol.md) when the format changes.

## Rules that are easy to break

- **All transports feed one pipeline.** Desktop transactions go through `desktop/src-tauri/src/ingest.rs` (parse → dedupe → notify → emit → broadcast). Do not add a second path that skips it.
- **The wire format is a contract between two codebases.** Change `MpesaTransaction` on both sides together (`android/.../model/`, `desktop/src-tauri/src/model.rs`, `desktop/src/domains/transactions/types.ts`).
- **Never log or display pairing tokens or SMS bodies** beyond what the user explicitly copies/shares.
- **Do not edit `desktop/src-tauri/vendor/`** without an ADR update; see [ADR-0007](docs/adr/0007-vendor-btleplug.md).
- **Android storage and permissions** ([ADR-0014](docs/adr/0014-android-hardening.md)): keep `allowBackup="false"`; store secrets only through `KeystoreSecretCipher`; log sizes, never SMS text, tokens, secrets or payloads (a test enforces it); declare only permissions that are used, and never make an optional permission (Bluetooth, notifications) block the service.
- **Server logs** go only through `server/internal/logs`: fixed messages, and only the fields listed there (a test enforces it). Never put a name, amount, token or path in one.
- **Server SQL** lives only in `server/internal/store` and must work on SQLite and Postgres ([ADR-0019](docs/adr/0019-server-storage.md)). A method that touches business data takes a `BusinessID` and needs a case in `apart` (a test enforces it). Migrations only add; never edit one that was released. A backup is an SQLite file with either database, so a table or column must exist in both. Backups never hold the key file, and a restore never deletes what was there ([ADR-0022](docs/adr/0022-server-backups.md)).
- **Server admin API**: every `/api` route and answer is described in `docs/openapi/pesacast-server.yaml` (a test enforces it). What each role may do is only in `server/internal/api/roles.go`, and a new route needs a line in `everyRole` that says who may use it (a test enforces it). Anything that shows payments or numbers goes through `ofView`, and hidden amounts are left out, never sent as zero ([ADR-0039](docs/adr/0039-server-roles.md)). A store method that changes people calls `mustBeOwner` in its transaction, and tells their open pages with `writeAbout` ([ADR-0040](docs/adr/0040-server-invites.md)). A form that needs your password again embeds `proof` and calls `confirm`, which also asks for a code or takes a passkey ([ADR-0042](docs/adr/0042-server-more-than-a-password.md)).
- **Server activity log** ([ADR-0038](docs/adr/0038-server-activity-log.md)): a store method that someone uses to change something calls `t.note` in the same transaction, and a route that changes something needs a case in `TestEveryChangeIsInTheActivityLog` (a test enforces it). Never put an email, a customer, an amount, a secret or a webhook's address in an entry.
- **Server `/v1` is a promise to other people's code**: add to it, never rename, remove or change a meaning ([ADR-0023](docs/adr/0023-server-webhooks-and-api.md)). The same goes for what webhooks send. Every request to an address that someone typed goes through `server/internal/deliver`, which refuses private ones when it connects. The one address of ours that it contacts by itself is GitHub, for the check for updates ([ADR-0033](docs/adr/0033-server-checks-for-updates.md)): never add anything to that request, or another such address, without an ADR. The same goes for the Android app, which only offers files from our own releases and never installs them itself ([ADR-0035](docs/adr/0035-android-app-checks-for-updates.md)).
- **The server installs with Docker only** ([ADR-0032](docs/adr/0032-docker-only.md)). `test:docker` runs the commands in `site/src/content/docs/` and `docs/server/from-0.2.md` as they are written, so change both. The Compose files in `server/deploy/` are served by the website. Files and `.env` from 0.2 must keep working with a new image (`server/testdata/compose-0.2.yaml`).
- **Server pages** run under a strict content security policy (`server/ui/ui.go`): no inline scripts or styles, nothing from other websites. After a change to the OpenAPI file, run `pnpm --filter pesacast-server types`.
- **Setup links** ([ADR-0044](docs/adr/0044-setup-links.md)): never put a token or secret in one. `ConnectActivity` sends and changes nothing before the tap, shows only the host from the link, and takes only an address on that host. The app (`ConnectLink.kt`) and the website (`site/src/scripts/setup-link.ts`) must read links the same way: add new cases to `docs/setup-link-cases.json`, which both tests use. The link and its request are a promise to other people's code, like `/v1`. `/connect` on the website counts nothing and sends nothing. A new signing key for the app goes into `site/public/.well-known/assetlinks.json` first.
- **Check-ins** ([ADR-0045](docs/adr/0045-phone-check-ins.md)): the phone sends them only to a server that asked with `X-PesaCast-Check-In: yes`. Adding something that a check-in says needs an ADR, and it must show on the phone's screen. They never change the queue of payments.
- **Email and SMS** go only through an adapter in `server/internal/message` ([ADR-0047](docs/adr/0047-email-and-sms-adapters.md)). An adapter tries once, connects only through `deliver`, and never returns what the provider wrote. `Again` is true only if the message was surely not sent. A provider gets an adapter of its own only if the generic ones cannot reach it. Settings are saved only after a test works, and a saved password or key never goes to another address than the one it was entered for ([ADR-0048](docs/adr/0048-server-email-and-sms-settings.md)). SMS go out only through `message.Service`, which counts them against the daily limit.
- **Alerts** ([ADR-0050](docs/adr/0050-payment-alerts.md)) are always called alerts, never rules. Storing a payment only leaves a note; `server/internal/alerts` matches and sends. A message is marked before it goes out and never sent twice, nothing goes out more than an hour after the payment, and a new recipient needs the owner's password. Never log or keep a text or address after it was sent.
- **The website** loads only our own files and the script with which Cloudflare counts visits ([ADR-0029](docs/adr/0029-website-visit-counts.md)), with nothing inline except structured data (`site/src/facts.ts`), and every page must work without scripts. The code samples in its docs are also in `docs/server/integrate.md`: change both (`site/check.py` compares them).
- **CI** ([ADR-0049](docs/adr/0049-ci-by-part.md)) runs only the parts that a pull request changes. If a check starts to read a file outside its own folder, add that file to its list in `.github/workflows/ci.yml`; for an Android test, also to the inputs in `android/app/build.gradle.kts`. A new job must reach **CI passed**. When `@playwright/test` changes, change the version of the container in `ci-server.yml` and `ci-site.yml` too.
- Security-sensitive defaults stay conservative: local broadcast server is off by default and refuses browser origins.

## Pull requests

Fill in every section of `.github/pull_request_template.md`; do not replace it with a free-form body. Tick only checks you actually ran, and list what you did not verify under Risks / follow-ups.

## ADRs

Decisions live in `docs/adr/NNNN-title.md` using [the template](docs/adr/0000-template.md). ADRs are immutable once accepted: to change one, add a new ADR that supersedes it and update the old one's status. Add an ADR when you pick between real alternatives, accept a trade-off a future reader would question, or reverse an earlier ADR.
