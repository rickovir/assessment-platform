# Assessment Platform

Modular monolith: one Go binary (`apps/api`) and one Next.js app (`apps/web`), with the OpenAPI contract in `packages/api-contract` and the generated TypeScript client in `packages/api-client`.

## Prerequisites

- Docker
- Go 1.26+ (see `apps/api/go.mod`)
- Node 24 (`.nvmrc`) with pnpm via `corepack enable`
- GNU make (on Windows: Git Bash or WSL)

## Start

```sh
cp .env.example .env   # optional; every value has a dev default
make dev
```

`make dev` installs Node packages, starts Postgres and Mailpit, runs migrations, then runs the API, the worker and the web app.

| What | URL |
|---|---|
| API health | http://localhost:8080/healthz |
| Web app | http://localhost:3000 (set `WEB_PORT` to change) |
| Mailpit | http://localhost:8025 |

## Everyday commands

| Command | Does |
|---|---|
| `make gen` | Regenerate sqlc Go code and the TypeScript client |
| `make test` | Go tests (integration tests start Postgres via testcontainers) and type checks |
| `make lint` | golangci-lint, ESLint, OpenAPI lint, migration name check |
| `make migration MODULE=3 NAME=modules` | Create a migration pair for a module |
| `make migrate` / `make migrate-down N=1` | Apply or roll back migrations |
| `make seed COMPANY="Acme" EMAIL=ann@acme.test` | Create a company and its first recruiter (prints a generated password; or pass `PASSWORD=`) |
| `make reset-db` | Drop the local database volume and start fresh |

Run `make` with no target for the full list.

## Backend binary

```
app serve                 HTTP API
app worker                River background jobs
app migrate up            River schema, then module migrations
app migrate down [N|all]  roll back module migrations
app migrate version
app migrate force VERSION after fixing a failed migration
app seed company --name NAME --admin-email EMAIL [--admin-name NAME] [--slug SLUG]
```

## Conventions

- **Errors**: return `apperr.New(code, message)` from services; handlers call `middleware.Fail(c, err)`. Clients get `{"error":{"code","message"}}`.
- **Jobs**: enqueue with `jobs.InsertTx(ctx, tx, args, nil)` inside `db.InTx` so the job exists only if the data does. Register workers in `cmd/app/main.go`.
- **Contract first**: add the path to `packages/api-contract/openapi.yaml`, run `make gen`, commit the generated files. CI fails on stale generated code.
- **Migrations**: `<UTC timestamp>_m<N>_<name>.up.sql` plus a `.down.sql` (see `docs/adr/0001-migration-naming.md`).
- **Company scope (M1)**: recruiter routes go behind `identity.RequireRecruiter(svc)`; repositories read the company with `identity.CompanyFromContext(ctx)`, never from the request. Every module's integration tests call `identitytest.AssertCompanyIsolation`.
- **Module boundaries**: each module is one package under `apps/api/internal/`; it writes only its own tables and calls other modules through their interfaces.

## CI

`ci-api.yml` runs when `apps/api/**` changes; `ci-web.yml` runs when `apps/web/**`, `packages/**` or the workspace files change. If you make these checks required in branch protection, note that a path-filtered workflow that did not run leaves its check pending.
