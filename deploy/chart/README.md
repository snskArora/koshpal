# koshpal chart

One Deployment (a single replica, `Recreate` strategy, because the repo volume is single-writer), a Service and a PersistentVolumeClaim that is kept on uninstall.

Required values: `image.tag` and `database.existingSecret` (a Secret whose `url` key holds the Postgres connection string). Routing (Ingress or HTTPRoute) is left to the cluster.

```sh
helm template koshpal deploy/chart --set image.tag=<tag> --set database.existingSecret=<secret>
```
