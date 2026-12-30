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
| `KOSHPAL_DEV_USER` | none | Development only: every request acts as this user. Set either this or `KOSHPAL_OIDC_ISSUER`, never both |
| `KOSHPAL_OIDC_ISSUER` | none | OIDC provider. The variables below are required with it, except the admin groups |
| `KOSHPAL_OIDC_CLIENT_ID`, `KOSHPAL_OIDC_CLIENT_SECRET` | none | The client registered at the provider, with redirect address `<public URL>/oauth2/callback`, sign-out address `<public URL>/`, and scopes `openid offline_access profile` |
| `KOSHPAL_OIDC_LOGIN_GROUPS` | none | Comma-separated groups that may sign in; `*` lets everyone in |
| `KOSHPAL_OIDC_ADMIN_GROUPS` | none | Groups whose members are site admins |
| `KOSHPAL_LOOKUP_URL`, `KOSHPAL_LOOKUP_KEY` | none | Optional [account lookup](internal/directory/README.md). Without it, only people who signed in once can become members |
| `KOSHPAL_PUBLIC_URL` | none | The address people use, such as `https://koshpal.example.org` |
| `KOSHPAL_SECRET_KEY` | none | 32 random bytes, base64 encoded, encrypting stored tokens. Losing it signs everyone out |

## Access model

- URLs are `/<username>/<kosh>`.
- Public koshes are readable by anyone. Private koshes are visible to every member, whatever their role.
- Roles on a kosh, stored in koshpal: reader; writer (push); maintainer (push and `.raaz`); admin (everything, including settings, members, delete and transfer). A role is a set of individual permissions; the owner counts as admin.
- The OIDC provider decides only who may log in and who is a site admin, through groups. Site admins can list and delete any kosh but not read it, and their rights will never apply to SSH keys or access tokens.
- People are identified by the provider's issuer and `sub`. The username comes from `preferred_username` and follows changes there; an old name keeps leading to its owner and nobody else can take it. Usernames that clash with koshpal's own routes, such as `api`, cannot sign in.
- Sessions last at most 24 hours and are re-checked at the provider at least every 5 minutes. Signing out ends the whole single sign-on session.
- A kosh someone may not read answers exactly like one that does not exist.
- Deleting or transferring a kosh, adding an SSH key and creating an access token need a sign-in from the last 10 minutes.
- Old links to a renamed or transferred kosh redirect until its former owner uses the old name again. A transfer happens only when the recipient accepts, and the previous owner stays on as a writer.
- SSH keys: Ed25519 (hardware-backed ones too) or RSA from 3072 bits, optionally read-only.
- Access tokens cover a chosen list of koshes, are read-only unless asked otherwise and expire after at most 90 days. A key or token never does more than its user's current role allows.
- Sign-ins and sign-outs, and changes to koshes, members, keys and tokens, are written to an audit table and kept 3 months.

## Roadmap

| Milestone | Scope |
|---|---|
| M0 | Skeleton, image, Helm chart, migrations, users |
| M1 | Create koshes, SSH keys and tokens, push and clone over SSH and HTTPS, public and private |
| M2 | Browsing: file tree, file view, README, commit log, diff |
| M3 | GitHub mirror, import of existing repos, backup. This is v1 |
| M4 | `kosh` CLI: login, create/list/clone, keys and tokens, mirror status, `.raaz` |
| Later | Branches, tags and compare, search, releases, issues, pull requests, webhooks and CI, LFS (v2), web editing, organisations |

Within M1, sign-in, koshes, members, SSH keys and access tokens are built. Bot users, push and clone follow.

## Endpoints

| Path | Purpose |
|---|---|
| `/healthz` | 204 while the process is up |
| `/readyz` | 204 when Postgres answers, 503 otherwise |
| `/login`, `/oauth2/callback`, `POST /logout` | Sign-in and sign-out |
| `/new`, `/<owner>`, `/<owner>/<kosh>`, `/<owner>/<kosh>/settings` | Create a kosh, list an owner's koshes, view one, change it and its members |
| `/settings` | Your SSH keys and access tokens |
| `/admin` | All koshes, for site admins |
| `/api/v1/user` | The current user as JSON, 401 when signed out |

## Database

Postgres. The schema is a set of numbered SQL migrations embedded in the binary and applied at startup, so deploying a new version upgrades the database. Owners (users, and later organisations) share one name space, case-insensitive, which is what the `/<owner>/<kosh>` URLs resolve against. A user row shares its ID with its owner row.

## Administration

`koshpal admin relink-user <username> <new sub>` moves a user, with their koshes and memberships, to a new identity at the provider. Use it when an account was deleted there and created again: it has a new `sub`, and koshpal refuses it because the username belongs to the old one. The command needs the server's environment (run it inside the pod), checks the new identity through the account lookup when that is configured, ends the user's sessions and deletes their SSH keys and access tokens.

## Development

`make dev-db` starts a throwaway Postgres 18 container, `make run` starts the server against it, `make test` runs formatting, vet and tests, `make gen` regenerates the query code and page templates with the sqlc 1.30.0 and templ 0.3.1118 binaries in `.tools/` (from downloads.sqlc.dev and the templ GitHub releases), `make build` writes `dist/koshpal`.

## Deployment

The Helm chart is in `deploy/chart`. CI (`.github/workflows/ci.yml`) tests, builds the binary, and on `main` pushes a signed image to `ghcr.io/snskarora/koshpal` tagged `<UTC yyyymmddHHMMSS>-<short sha>`, keeping the newest five. The image is Alpine with git, runs as a non-root user and works with a read-only root filesystem; it writes only to the data volume and `/tmp`.
