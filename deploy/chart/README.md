# koshpal chart

One Deployment (a single replica, `Recreate` strategy, because the repo volume is single-writer), a Service and a PersistentVolumeClaim that is kept on uninstall. Routing (Ingress or HTTPRoute) is left to the cluster.

Required values, with a full example in [ci-values.yaml](ci-values.yaml):

| Value | Meaning |
|---|---|
| `image.tag` | Image to run |
| `publicURL` | `https://` address people use |
| `database.existingSecret` | Secret whose `url` key is the Postgres connection string |
| `secretKey.existingSecret` | Secret whose `key` is 32 random bytes, base64 encoded (`openssl rand -base64 32`). Losing it signs everyone out |
| `oidc.issuer`, `oidc.existingSecret` | Provider, and a Secret with `client-id` and `client-secret` |
| `oidc.loginGroups` | Groups that may sign in; `["*"]` lets everyone in |

`oidc.adminGroups` lists the groups whose members are site admins. `lookup.url` and `lookup.existingSecret` turn on the [account lookup](../../internal/directory/README.md). The dev user mode is deliberately not available through the chart.
