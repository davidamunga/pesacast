# PesaCast server

The self-hosted server: receives payments from phones, stores them and passes them on. Why it exists: [ADR-0018](../docs/adr/0018-self-hosted-server.md). What is planned: [docs/plans/server-build.md](../docs/plans/server-build.md).

**In progress.** It starts and reports its health. It cannot take payments yet, and tells phones to keep them.

```bash
pnpm --filter pesacast-server dev     # run it on 127.0.0.1:8080
pnpm --filter pesacast-server test
pnpm --filter pesacast-server lint
pnpm --filter pesacast-server build   # server/bin/pesacast-server
```

Needs Go 1.21 or newer, which downloads the exact version in `go.mod` by itself.

| Folder | What |
|---|---|
| `cmd/pesacast-server/` | Commands: `serve`, `version` |
| `internal/config/` | Settings from the environment |
| `internal/logs/` | The only way to write a log line |
| `internal/api/` | Everything that answers HTTP |
