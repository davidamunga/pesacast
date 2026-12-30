# ADR-0019: Store server data in SQLite or Postgres through one writer

- **Status:** Accepted. [ADR-0032](0032-docker-and-postgres-first.md) makes Postgres the default in the setup guide
- **Date:** 2026-12-29

## Context

A phone deletes its copy of a payment as soon as the server answers `200`. Whatever the server has answered for must survive a crash or a power cut, and must not be stored twice when the phone sends it again.

Most owners want nothing to install beside the server. Some already run Postgres and back it up. On slow disks, one safe commit for each payment made answers take over 10 seconds, which is when a phone gives up and sends again.

The same M-PESA code appears on both sides of a payment, so `(ref, time)`, which the apps use, is not unique for a business with two numbers.

## Decision

1. **SQLite by default, Postgres by setting an address.** Both run the same queries, in one package, `server/internal/store`. Only the migrations are written twice. Every store test runs on both.
2. **A payment is identified by `(business, ref, time, direction)`**, enforced by the database.
3. **All changes go through one writer.** It puts everything that is waiting into one commit and answers each sender only after that commit. One failed change is undone alone, with a savepoint.
4. **Commits reach the disk.** SQLite runs with `synchronous=FULL`; on Postgres the writer turns `synchronous_commit` back on if the host turned it off.
5. **One server for each database.** SQLite uses a lock on a file. Postgres uses an advisory lock held by the writer's own connection, so a server that loses its connection cannot write until it has the lock again.
6. **Each payment gets a `seq`**, a counter for its business raised in the same transaction. Reading "everything after 41" never skips one.
7. **Secrets that must be read back are encrypted** with AES-256-GCM. The key is a file outside the database. The server makes one only for a new database, and otherwise refuses to start when it is missing or wrong. Tokens are stored only as hashes.
8. **Businesses are kept apart in the store.** Each method takes the business, a test fails when a method has no check for this, and the tables' keys refuse a row that mixes two businesses.

## Alternatives considered

- **Only SQLite.** Simplest, but shuts out hosts without a lasting disk and people whose backups are built on Postgres.
- **Two implementations behind an interface.** Twice the SQL to keep the same. The two databases agree on all we need.
- **An ORM or generated queries.** More to learn and update than a few dozen queries need.
- **SQLite's faster `synchronous=NORMAL`.** Can lose the last commits in a power cut, after the phone deleted them.
- **An ordinary database sequence for `seq`.** On Postgres, payments can commit out of order, and a reader would miss one for good.
- **Keep the key in the database, or make a new one when it is missing.** The first protects nothing. The second would quietly disconnect every phone.

## Consequences

- Only one copy of the server can run. That is enough for shops; several copies would need another design.
- The advisory lock needs a real connection to Postgres. A pooler in transaction mode, such as PgBouncer, does not work.
- The file lock needs Linux or macOS, and a local disk rather than a network share.
- An error can mean "stored, but we could not tell". Senders must be able to send again, and they can, because of the identity above.
- Losing the key file means connecting every phone again, so the backup guide must cover it.
- The server makes its key and database files readable only by the user who runs it. It does not change the rights of a folder that already exists.
- Text is cleaned of characters that Postgres refuses. Otherwise one such payment would fail forever, with every later one waiting behind it on the phone. The raw message is kept as it came.
