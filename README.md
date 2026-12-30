# koshpal

Keeper of the treasury: a featherweight self-hosted git forge. A repo is a **kosh**, the server is **koshpal**, the CLI is **kosh**.

Status: M0 skeleton. No koshes yet.

## Run

Needs Go, podman and make.

```sh
make dev-db   # throwaway Postgres on 127.0.0.1:54329
make run
curl localhost:8080/api/v1/user
```

Login is not built yet: every request acts as one dev user, so keep it off the internet.

## Docs

- [wiki.md](wiki.md): full documentation, configuration, roadmap
- [store](internal/store/README.md): database, migrations, generated queries
- [auth](internal/auth/README.md): current user and the login stand-in
- [web](internal/web/README.md): router and API
- [chart](deploy/chart/README.md): Helm chart

## Licence

Apache-2.0, see [LICENSE](LICENSE).
