# koshpal wiki

## What it is

A small self-hosted git forge with its own web UI. koshpal is the source of truth for a kosh (a repo); GitHub can mirror it. The name comes from koshapala, keeper of the treasury.

## Vocabulary

| Term | Meaning |
|---|---|
| koshpal | The server |
| kosh, koshes | A repo, repos |
| kosh (CLI) | The command line client, planned for M4 |
| `.raaz` | A file listing gitignored secret files that koshpal keeps under version control for a kosh's maintainers and admins only (M4) |

## Architecture

One Go binary that serves the web UI, git over HTTPS and git over SSH. It shells out to the `git` binary for both transport and reads. Metadata lives in Postgres; bare repos live on a volume at `<data dir>/koshes/<uuid>.git`.

## Configuration

All configuration is by environment variable.

| Variable | Default | Meaning |
|---|---|---|
| `KOSHPAL_LISTEN` | `:8080` | HTTP listen address |
| `KOSHPAL_DATA_DIR` | `./data` | Where bare repos are stored |
| `KOSHPAL_DATABASE_URL` | none | Postgres connection string |
| `KOSHPAL_LOG_LEVEL` | `info` | `debug`, `info`, `warn` or `error` |
| `KOSHPAL_DEV_USER` | `dev` | Username every request is treated as while login is not built |

## Access model

- URLs are `/<username>/<kosh>`.
- Public koshes are readable by anyone. Private koshes are visible to every member, whatever their role.
- Planned roles on a kosh, stored in koshpal: reader; maintainer (push, `.raaz`); admin (everything, including settings, members, delete and transfer). A role is a set of individual permissions.
- The OIDC provider decides only who may log in and who is a site admin, through groups.
- Login is not built yet. Until it is, every request acts as `KOSHPAL_DEV_USER`, so the server must not be exposed to the internet.

## Roadmap

| Milestone | Scope |
|---|---|
| M0 | Skeleton, image, Helm chart, migrations, users |
| M1 | Create koshes, SSH keys and tokens, push and clone over SSH and HTTPS, public and private |
| M2 | Browsing: file tree, file view, README, commit log, diff |
| M3 | GitHub mirror, import of existing repos, backup. This is v1 |
| M4 | `kosh` CLI: login, create/list/clone, keys and tokens, mirror status, `.raaz` |
| Later | Branches, tags and compare, search, releases, issues, pull requests, webhooks and CI, LFS (v2), web editing, organisations |

Login through an OIDC provider (Ory Hydra in the reference deployment) is scheduled separately and is required before public exposure.

## Endpoints

| Path | Purpose |
|---|---|
| `/healthz` | 204 while the process is up |
| `/readyz` | 204 when Postgres answers, 503 otherwise |
| `/api/v1/user` | The current user as JSON |

## Database

Postgres. The schema is a set of numbered SQL migrations embedded in the binary and applied at startup, so deploying a new version upgrades the database. Owners (users, and later organisations) share one name space, case-insensitive, which is what the `/<owner>/<kosh>` URLs resolve against. A user row shares its ID with its owner row.

## Development

`make dev-db` starts a throwaway Postgres 18 container, `make run` starts the server against it, `make test` runs formatting, vet and tests, `make gen` regenerates the query code with the sqlc binary in `.tools/` (sqlc 1.30.0, downloaded from downloads.sqlc.dev), `make build` writes `dist/koshpal`.

## Deployment

The Helm chart is in `deploy/chart`. CI (`.github/workflows/ci.yml`) tests, builds the binary, and on `main` pushes a signed image to `ghcr.io/snskarora/koshpal` tagged `<UTC yyyymmddHHMMSS>-<short sha>`, keeping the newest five. The image is Alpine with git, runs as a non-root user and works with a read-only root filesystem; it writes only to the data volume and `/tmp`.
