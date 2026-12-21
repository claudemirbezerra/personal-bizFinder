# Contract: Public entry, write addresses

The visitor door is Kong on `http://localhost:8000` on Compose, and the ingress on `http://127.0.0.1` on the local minikube lab. This file extends [specs/005-api-gateway/contracts/gateway-routes.md](../../005-api-gateway/contracts/gateway-routes.md) and supersedes its "Out of this contract" lines about sign-in on business writes. Business and review JSON, quotas, CORS origins and token issuance are as that contract and the realm define them.

Spec rules: [spec.md](../spec.md) FR-001 to FR-010. Capability side: [capability-identity.md](./capability-identity.md). Inventory: [data-model.md](../data-model.md).

## Address table

`{id}` is one path segment.

| Method and path | Capability | Sign-in |
|-----------------|-----------|---------|
| `GET /api/businesses` | business | public |
| `GET /api/businesses/search` | business | public |
| `GET /api/businesses/{id}` | business | public |
| `GET /api/businesses/{id}/reviews` | review | public |
| `GET /api/reviews/{id}` | review | public |
| `POST /api/businesses` | business | **required** (was open) |
| `POST /api/businesses/{id}/reviews` | review | required (unchanged) |
| `PUT`, `PATCH`, `DELETE` on `/api/businesses/...` | business | required; no such capability route exists yet |
| `POST`, `PUT`, `PATCH`, `DELETE` on `/api/reviews/...` | review | required; no such capability route exists yet |
| `OPTIONS` on the read paths | answered by the entry (CORS) | none |

Not entry routes (unchanged): `/health`, `/ready`, `/metrics`, `/swagger`, Keycloak, and its admin console. Sign-in, registration and token requests go to `http://localhost:8080` and are not subject to this rule.

The last two write rows are the default-deny rule: every non-safe method under `/api/businesses` and `/api/reviews` carries the token check at the edge, whether or not a capability route exists yet. An anonymous call to a not-yet-built write address is `401`, not `404`.

## Sign-in on writes

Every write address includes:

```http
Authorization: Bearer <access token>
```

| Token | Entry result | Effect |
|-------|--------------|--------|
| Absent | `401` | Capability not called; nothing stored |
| Expired, altered, or other issuer | `401` | Same |
| Current, this issuer (any realm user, no role needed) | proxied | Capability sees `X-User-Id` = token `sub` |

A current token with a `sub` that is not a UUID is proxied without `X-User-Id`; the capability then answers `401` (see capability contract). Audience is not enforced by the entry (as in spec 005).

A public `GET` with an expired, altered or garbage token still succeeds. A `401` at the entry does not consume a quota bucket; a `429` is as spec 005 defines.

## Author header

On every proxied request the entry removes any client-supplied `X-User-Id` first. On a write that passed the token check it sets:

```http
X-User-Id: <sub>
```

Consequences:

- Business create with a valid token and a forged `X-User-Id` header: the capability sees the token's `sub`. A forged value never wins.
- Business create has no owner field. Extra fields in the body (for example `user_id`) are ignored; nothing about the caller is stored on the business.
- Review create stores the header value as the review author; `user_id` in the body is ignored (story 04).
- A write without a token never gets an `X-User-Id` from the entry, even if the client sent one, and is `401` at the edge.

## Status codes this feature adds or changes

| Code | When |
|------|------|
| `401` | Any write address without a current token for this issuer. New for `POST /api/businesses` and for the default-deny write rows. |

All other statuses (create `201`, validation `400`, review `409`, not found, quota `429`, read codes) are unchanged once a request is proxied.

## Out of this contract

- Per-owner authorization (only an author may change their review) and roles.
- Update or delete product behavior for business or review. Only the guard is added.
- Audience enforcement, key rotation, realm or quota changes.
