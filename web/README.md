# Dashboard

The administrator's dashboard. It is built to static files that the Go binary embeds and serves, so it has no `server/` folder (see `docs/adr/0001-go-service-instead-of-javascript-library.md`) and uses only the HTTP API.

Install [bun](https://bun.sh) and Node 24, then run these in `web/`:

| Command | What it does |
| --- | --- |
| `bun install` | Installs dependencies. |
| `bun run dev` | Starts the dashboard for development. It sends `/api` to `http://127.0.0.1:8080`, or to the service in `MAIL_POLLER_URL`. |
| `bun run build` | Builds into `internal/dashboard/dist/`. After it, `go build .` at the repository root gives the full binary. |
| `bun run check` | Runs `lint`, `typecheck` and `test`. |
| `bun run test:e2e` | Builds the dashboard and the binary, then runs the browser tests against it. Needs Go, and once `bunx playwright install chromium`. |

Each browser test starts its own service with an empty data file (`tests/e2e/fixtures.ts`). Tests written with `testWithImapServer` also get their own mail server, whose certificate the service trusts, and `imapServer.deliver` puts a Message in it.
