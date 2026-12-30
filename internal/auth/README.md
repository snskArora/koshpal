# auth

Works out who a request belongs to and puts the user in the request context. No user means anonymous.

`OIDC` is the real login: authorization code flow with PKCE, `state` and `nonce`, and server-side sessions. The browser holds only a random session ID; the database holds its hash, and the refresh and ID tokens encrypted with `KOSHPAL_SECRET_KEY`.

- A session lasts at most 24 hours. At least every 5 minutes it is refreshed at the provider, which also updates the username, groups and site admin flag.
- One refresh runs per session at a time, because providers rotate refresh tokens. This lock is in memory, so it relies on a single replica.
- A clear refusal from the provider ends the session. An outage does not, but an overdue session counts as anonymous until the provider answers.
- `/login?fresh=1` makes the provider ask for credentials again; `User.Fresh` says whether that happened in the last 10 minutes, which sensitive actions require.
- `POST /logout` ends the koshpal session and the provider's.

`ParsePublicKey` checks uploaded SSH keys and `NewToken` makes access tokens. Using them to push and clone is not built yet.

`Fixed` treats every request as one user, for local development (`KOSHPAL_DEV_USER`). Never expose a server running with it.

The tests run the whole flow against a fake provider and need a database, see [store](../store/README.md).
