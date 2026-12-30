# directory

Client for the optional account lookup of the sign-in service, so that people who never signed in to koshpal can be added as members. koshpal calls `GET <KOSHPAL_LOOKUP_URL>?username=<name>` or `?sub=<id>` with `Authorization: Bearer <KOSHPAL_LOOKUP_KEY>` and expects:

| Answer | Meaning |
|---|---|
| `200` `{"sub","username","active","allowed"}` | `allowed`: active, and may use koshpal |
| `404` | No such person |
| Anything else | Unknown, never treated as yes or no |

The reference implementation is [sso-ui](https://github.com/snskArora/tools/tree/main/sso-ui).
