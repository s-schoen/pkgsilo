# AGENTS.md

pkgsilo is a Go service with a REST API under `/api/v1` and an MCP endpoint at `/mcp`, both served by the same features with the same authorization, and a web UI at `/`.

## Layout

- `feature/<feature>/`: one vertical slice per feature, with the layer packages `api` → `service` → `repository`, and `tools` (MCP) next to `api`.
  `feature/identity/` is the reference slice.
  Only features go here.
- `core/`: shared infrastructure; each package's doc comment describes it.
- `test/<name>test`: shared test helpers, one package each.
- `app/`: assembles the features (`app/app.go`); `migrations/`: the SQL migrations (goose), which the binary embeds and `core/migration` applies.
- `packaging/deb/`: the files and install scripts of the Debian package, which `.goreleaser.yaml` assembles; a variable added to `.env.example` goes into its `pkgsilo.env` too.
- `ui/`: the web UI, a Vite + React + TypeScript app (pnpm) that the binary embeds; `core/spa` serves it.
  Cut by feature as well: `ui/src/features/<feature>/` holds the slices, `ui/src/app/` the router and its routes.

## Rules for every change

- Each layer calls only the layer below, owns its types and errors, and translates those of the layer below, even when they're identical today.
- All logic lives in the service.
  The actor is a parameter of every service method, passed in by the handler or tool.
- Authorization denies everything that no policy permits.
  An object the actor can't read answers like a missing one.
- Repository tests run on a real PostgreSQL database from `databasetest.New(t)`.
- Mocks come from mockery: register each new interface in `.mockery.yml`, then run `task generate`.

## Read before you work on

- **A new feature**: run the `new-feature` skill.
- **Layer code** (types, errors, repositories, services, handlers and their tests): `docs/agents/layers.md`.
- **Authorization** (`actions.go`, `authz` tags, read/write checks, lists, references): `docs/agents/authorization.md`.
- **MCP tools** (`feature/*/tools`): `docs/agents/mcp-tools.md`.
- **API routes, request or response types** (`feature/*/api`, its `docs.go`): `docs/agents/openapi.md`.
- **End-to-end tests** (`e2e_test.go`): `docs/agents/e2e-tests.md`.
- **Telemetry** (metrics, spans, or logging errors): `docs/agents/telemetry.md`.
- **Making a release** or a candidate: `.claude/skills/release/SKILL.md`, which the maintainer starts with `/release`.
- **The release workflow** (a failed release run, deleting a candidate, `release.yml`, `packaging/release`): `.claude/skills/release/workflow.md`.
- **The web UI** (`ui/`): `ui/AGENTS.md`.
- **Embedding or serving the web UI** (`ui/embed*.go`, `core/spa`): `docs/agents/ui.md`.

## Commands

`task generate` (mocks), `task lint`, `task test` (needs Docker for PostgreSQL), `task test:short` (without), `task db:migrate:new -- <name>`, `task build:prod` (the binary with the web UI), `task release:snapshot` (the files of a release, unpublished); the web UI's tasks are in `ui/AGENTS.md`.
Run changed workflows locally with `task ci:push` and `task ci:pr` (act) before pushing them.

## Git

- Create git commits and branches only when explicitly told to.
- Every commit passes the prek hooks (`prek.toml`): when one fails, fix what it reports or stage the files it rewrote, then commit again.
- Leave trailers like Co-Authored-By out of commit messages, even where a tool adds one by default.
