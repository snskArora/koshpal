# auth

Carries the current user in the request context. `Fixed` is a stand-in middleware that treats every request as one configured user until OIDC login is built. A server running with it must not be reachable from the internet.
