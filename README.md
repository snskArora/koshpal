# koshpal

Keeper of the treasury: a featherweight self-hosted git forge. A repo is a **kosh**, the server is **koshpal**, the CLI is **kosh**.

Status: M1 in progress. Sign-in, koshes, members, SSH keys and access tokens work; push and clone do not yet.

## Run

Needs Go, podman and make.

```sh
make dev-db   # throwaway Postgres on 127.0.0.1:54329
make run
curl localhost:8080/api/v1/user
```

`make run` uses dev mode: every request acts as one user, so keep it off the internet. For real sign-in through an OIDC provider, see the [configuration](wiki.md#configuration).

## Docs

- [wiki.md](wiki.md): full documentation, configuration, roadmap
- [store](internal/store/README.md): database, migrations, generated queries
- [auth](internal/auth/README.md): sign-in, sessions and the current user
- [web](internal/web/README.md): router, pages and API
- [access](internal/access/README.md): roles and permissions
- [git](internal/git/README.md): repositories on disk
- [directory](internal/directory/README.md): account lookup
- [chart](deploy/chart/README.md): Helm chart

## Licence

Apache-2.0, see [LICENSE](LICENSE).
